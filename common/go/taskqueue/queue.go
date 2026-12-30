// Package taskqueue 提供 SQLite/MySQL 通用的持久化任务队列：登记任务类型处理器、
// 入队、按 run_at 到期执行、失败指数退避重试与死信标记，供各服务替代散落的异步后台逻辑。
package taskqueue

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS task_queue (
  id VARCHAR(64) PRIMARY KEY,
  kind VARCHAR(64) NOT NULL,
  payload TEXT NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'pending',
  run_at VARCHAR(32) NOT NULL,
  attempts INT NOT NULL DEFAULT 0,
  max_attempts INT NOT NULL DEFAULT 3,
  last_error TEXT NOT NULL DEFAULT '',
  created_at VARCHAR(32) NOT NULL,
  updated_at VARCHAR(32) NOT NULL
);`

// DB 是队列依赖的最小数据库接口，common/go/db.Store 与嵌入它的业务 store 均满足。
type DB interface {
	DB() *sql.DB
	Driver() string
}

// Handler 执行一个任务；返回 error 时按退避策略重试，超过 max_attempts 进入 dead 状态。
type Handler func(ctx context.Context, payload string) error

// Options 控制轮询间隔、并发 worker 数与默认最大重试次数。
type Options struct {
	Poll        time.Duration
	Workers     int
	MaxAttempts int
}

// Job 是一条任务记录。
type Job struct {
	ID          string
	Kind        string
	Payload     string
	Status      string
	RunAt       time.Time
	Attempts    int
	MaxAttempts int
	LastError   string
}

// Queue 是持久化任务队列；可安全并发调用 Enqueue / RunOnce / Stats。
type Queue struct {
	db       *sql.DB
	driver   string
	opts     Options
	mu       sync.Mutex
	handlers map[string]Handler
	nowFn    func() time.Time
}

// New 创建队列并确保 task_queue 表存在。
func New(db DB, opts Options) (*Queue, error) {
	if opts.Poll <= 0 {
		opts.Poll = 2 * time.Second
	}
	if opts.Workers <= 0 {
		opts.Workers = 1
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = 3
	}
	if _, err := db.DB().Exec(schema); err != nil {
		return nil, fmt.Errorf("初始化 task_queue 表失败: %w", err)
	}
	return &Queue{
		db:       db.DB(),
		driver:   db.Driver(),
		opts:     opts,
		handlers: map[string]Handler{},
		nowFn:    func() time.Time { return time.Now().UTC() },
	}, nil
}

// Register 登记某种任务类型的处理器；同类型重复登记会覆盖旧处理器。
func (q *Queue) Register(kind string, h Handler) {
	q.mu.Lock()
	q.handlers[kind] = h
	q.mu.Unlock()
}

// Enqueue 入队一条任务。payload 为 string/[]byte 时直接存储，其余按 JSON 序列化。
func (q *Queue) Enqueue(ctx context.Context, kind string, payload any, runAt time.Time, maxAttempts int) (Job, error) {
	var raw string
	switch v := payload.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return Job{}, err
		}
		raw = string(b)
	}
	if maxAttempts <= 0 {
		maxAttempts = q.opts.MaxAttempts
	}
	now := q.nowFn()
	if runAt.IsZero() {
		runAt = now
	}
	id := newJobID()
	ts := now.Format(time.RFC3339)
	if _, err := q.db.ExecContext(ctx,
		`INSERT INTO task_queue (id, kind, payload, status, run_at, attempts, max_attempts, last_error, created_at, updated_at)
		 VALUES (?, ?, ?, 'pending', ?, 0, ?, '', ?, ?)`,
		id, kind, raw, runAt.UTC().Format(time.RFC3339), maxAttempts, ts, ts); err != nil {
		return Job{}, err
	}
	return Job{ID: id, Kind: kind, Payload: raw, Status: "pending", RunAt: runAt.UTC(), MaxAttempts: maxAttempts}, nil
}

// RunOnce 认领并执行一批到期任务，返回本次执行的任务数量。
func (q *Queue) RunOnce(ctx context.Context) (int, error) {
	now := q.nowFn()
	due, err := q.claimDue(ctx, now)
	if err != nil || len(due) == 0 {
		return 0, err
	}
	processed := 0
	for _, job := range due {
		if ctx.Err() != nil {
			break
		}
		q.mu.Lock()
		h := q.handlers[job.Kind]
		q.mu.Unlock()
		var runErr error
		if h == nil {
			runErr = fmt.Errorf("未登记任务处理器: %s", job.Kind)
		} else {
			runErr = h(ctx, job.Payload)
		}
		processed++
		if runErr != nil {
			if err := q.fail(ctx, job, runErr); err != nil {
				return processed, err
			}
			continue
		}
		if _, err := q.db.ExecContext(ctx,
			`UPDATE task_queue SET status='done', attempts=attempts+1, last_error='', updated_at=? WHERE id=?`,
			q.nowFn().Format(time.RFC3339), job.ID); err != nil {
			return processed, err
		}
	}
	return processed, nil
}

// Start 启动后台 worker，按 Poll 间隔持续执行到期任务；ctx 取消后全部退出。
func (q *Queue) Start(ctx context.Context) {
	for i := 0; i < q.opts.Workers; i++ {
		go func() {
			t := time.NewTicker(q.opts.Poll)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					_, _ = q.RunOnce(ctx)
				}
			}
		}()
	}
}

// Stats 返回各状态的任务数量。
func (q *Queue) Stats() (map[string]int, error) {
	rows, err := q.db.Query(`SELECT status, COUNT(*) FROM task_queue GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{"pending": 0, "running": 0, "done": 0, "dead": 0}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// claimDue 选出到期任务并标记为 running；受 q.mu 保护，防止并发 worker 重复认领。
func (q *Queue) claimDue(ctx context.Context, now time.Time) ([]Job, error) {
	ts := now.Format(time.RFC3339)
	q.mu.Lock()
	defer q.mu.Unlock()
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, kind, payload, status, run_at, attempts, max_attempts, last_error
		 FROM task_queue WHERE status IN ('pending','running') AND run_at <= ?
		 ORDER BY run_at LIMIT 20`, ts)
	if err != nil {
		return nil, err
	}
	var out []Job
	for rows.Next() {
		var j Job
		var runAt string
		if err := rows.Scan(&j.ID, &j.Kind, &j.Payload, &j.Status, &runAt, &j.Attempts, &j.MaxAttempts, &j.LastError); err != nil {
			rows.Close()
			return nil, err
		}
		j.RunAt, _ = time.Parse(time.RFC3339, runAt)
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range out {
		if _, err := q.db.ExecContext(ctx,
			`UPDATE task_queue SET status='running', updated_at=? WHERE id=? AND status IN ('pending','running')`,
			now.Format(time.RFC3339), out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// fail 记录失败并安排重试或标记死信；退避时间随尝试次数指数增长，最长 5 分钟。
func (q *Queue) fail(ctx context.Context, job Job, runErr error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	attempts := job.Attempts + 1
	now := q.nowFn()
	msg := runErr.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	if attempts >= job.MaxAttempts {
		_, err := q.db.ExecContext(ctx,
			`UPDATE task_queue SET status='dead', attempts=?, last_error=?, updated_at=? WHERE id=?`,
			attempts, msg, now.Format(time.RFC3339), job.ID)
		return err
	}
	shift := attempts - 1
	if shift > 10 {
		shift = 10
	}
	backoff := 5 * time.Second * time.Duration(1<<uint(shift))
	if backoff > 5*time.Minute {
		backoff = 5 * time.Minute
	}
	_, err := q.db.ExecContext(ctx,
		`UPDATE task_queue SET status='pending', attempts=?, run_at=?, last_error=?, updated_at=? WHERE id=?`,
		attempts, now.Add(backoff).Format(time.RFC3339), msg, now.Format(time.RFC3339), job.ID)
	return err
}

func newJobID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("job-%d", time.Now().UnixNano())
	}
	return "job-" + hex.EncodeToString(b[:])
}
