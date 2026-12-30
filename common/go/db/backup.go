package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupSQLiteTo 将 SQLite 数据库的一致快照写入 dest。
// 使用 SQLite 的 VACUUM INTO：在 WAL 模式下也能得到包含已提交事务的完整快照，
// 且不阻塞其他连接读取；先写临时文件再原子重命名，避免留下半成品备份。
func BackupSQLiteTo(ctx context.Context, sqlDB *sql.DB, dest string) error {
	if sqlDB == nil {
		return fmt.Errorf("db: 备份数据库连接为空")
	}
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("db: 备份目标路径必填")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".tmp"
	_ = os.Remove(tmp)
	if _, err := sqlDB.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("db: VACUUM INTO 备份失败: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// BackupOptions 控制 SQLite 定时快照备份。
type BackupOptions struct {
	DBPath string        // SQLite 数据库文件路径
	OutDir string        // 备份输出目录
	Every  time.Duration // 定时间隔；0 表示仅手动执行
	Keep   int           // 保留最近 N 份，默认 7
	Prefix string        // 文件名前缀，默认取 DB 文件名去掉扩展名
}

// BackupScheduler 按固定间隔为 SQLite 库生成快照并按数量清理旧备份。
type BackupScheduler struct {
	opts  BackupOptions
	nowFn func() time.Time
}

// NewBackupScheduler 创建快照调度器；参数缺失时返回错误。
func NewBackupScheduler(opts BackupOptions) (*BackupScheduler, error) {
	if strings.TrimSpace(opts.DBPath) == "" || strings.TrimSpace(opts.OutDir) == "" {
		return nil, fmt.Errorf("db: 备份需要 DBPath 与 OutDir")
	}
	if opts.Keep <= 0 {
		opts.Keep = 7
	}
	if opts.Prefix == "" {
		base := filepath.Base(opts.DBPath)
		opts.Prefix = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return &BackupScheduler{opts: opts, nowFn: func() time.Time { return time.Now().UTC() }}, nil
}

// RunOnce 立即生成一份快照并清理超出保留数量的旧备份，返回生成的备份文件路径。
func (s *BackupScheduler) RunOnce(ctx context.Context) (string, error) {
	if _, err := os.Stat(s.opts.DBPath); err != nil {
		return "", fmt.Errorf("db: 备份源库不存在: %w", err)
	}
	st, _, err := Open(s.opts.DBPath, "")
	if err != nil {
		return "", err
	}
	defer st.Close()
	base := fmt.Sprintf("%s-%s", s.opts.Prefix, s.nowFn().Format("20060102-150405"))
	dest := filepath.Join(s.opts.OutDir, base+".db")
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			break
		}
		dest = filepath.Join(s.opts.OutDir, fmt.Sprintf("%s-%d.db", base, i))
	}
	if err := BackupSQLiteTo(ctx, st, dest); err != nil {
		return "", err
	}
	if err := s.prune(); err != nil {
		return dest, err
	}
	return dest, nil
}

// Start 立即执行一次快照，随后按 Every 间隔循环；ctx 取消后退出。
func (s *BackupScheduler) Start(ctx context.Context) {
	if _, err := s.RunOnce(ctx); err != nil {
		logBackupErr(err)
	}
	if s.opts.Every <= 0 {
		return
	}
	t := time.NewTicker(s.opts.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.RunOnce(ctx); err != nil {
				logBackupErr(err)
			}
		}
	}
}

// prune 只保留最近 Keep 份同前缀快照（按文件名中的时间戳排序）。
func (s *BackupScheduler) prune() error {
	entries, err := os.ReadDir(s.opts.OutDir)
	if err != nil {
		return err
	}
	prefix := s.opts.Prefix + "-"
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasPrefix(n, prefix) && strings.HasSuffix(n, ".db") && !strings.HasSuffix(n, ".tmp") {
			names = append(names, n)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i := s.opts.Keep; i < len(names); i++ {
		if err := os.Remove(filepath.Join(s.opts.OutDir, names[i])); err != nil {
			return err
		}
	}
	return nil
}

// logBackupErr 由调用方注入日志实现（避免 db 包依赖 logx）；默认写标准错误。
var logBackupErr = func(err error) {
	fmt.Fprintf(os.Stderr, "[db] 定时快照备份失败: %v\n", err)
}
