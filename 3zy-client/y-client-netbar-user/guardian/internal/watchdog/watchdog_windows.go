//go:build windows

// Package watchdog guards the UI and patcher. If a target process isn't running it is relaunched
// automatically; too many restarts in a short window trigger a local lock and stop guarding that
// target (safety first, avoid infinite restart loops). When running as a Windows service (session 0),
// GUI targets are brought into the user's desktop session via WTS.
package watchdog

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"y-client-netbar-user-guardian/internal/winsvc"
)

// Target is one guarded process.
type Target struct {
	Name string // display name (y-client-netbar-user-ui / patcher)
	Exe  string // absolute path to the executable
	Dir  string // working dir (usually the exe's folder; relative paths and data dirs resolve from here)
	GUI  bool   // true for a graphical UI: launched in the user's desktop session in service mode
}

// Status is the watchdog state of a single target (for /api/watchdog debugging).
type Status struct {
	Name        string `json:"name"`
	Exe         string `json:"exe"`
	Running     bool   `json:"running"`
	Restarts    int    `json:"restarts"`
	Suspended   bool   `json:"suspended"`
	LastRestart string `json:"last_restart,omitempty"`
	LastError   string `json:"last_error,omitempty"`
}

type Watchdog struct {
	interval    time.Duration
	maxRestarts int
	window      time.Duration
	session     bool // service mode: GUI targets launch in the user session
	onGiveUp    func(t Target, reason string)

	mu        sync.Mutex
	targets   []Target
	restarts  map[string][]time.Time
	suspended map[string]bool
	lastErr   map[string]string
	lastStart map[string]time.Time
}

// New takes interval (check period) and maxRestarts/window (max restarts in the window).
// Exceeding the limit invokes the OnGiveUp callback (lock) and stops guarding that target.
func New(interval time.Duration, maxRestarts int, window time.Duration) *Watchdog {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if maxRestarts <= 0 {
		maxRestarts = 5
	}
	if window <= 0 {
		window = 10 * time.Minute
	}
	return &Watchdog{
		interval:    interval,
		maxRestarts: maxRestarts,
		window:      window,
		restarts:    map[string][]time.Time{},
		suspended:   map[string]bool{},
		lastErr:     map[string]string{},
		lastStart:   map[string]time.Time{},
	}
}

func (w *Watchdog) Add(t Target) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, old := range w.targets {
		if old.Name == t.Name {
			return // guard each name only once
		}
	}
	w.targets = append(w.targets, t)
}

// SetSessionLaunch sets service mode: GUI targets are launched in the user's desktop session.
func (w *Watchdog) SetSessionLaunch(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.session = on
}

func (w *Watchdog) OnGiveUp(fn func(t Target, reason string)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onGiveUp = fn
}

// Run is the main loop: check immediately, then poll at each interval until ctx is canceled.
func (w *Watchdog) Run(ctx context.Context) {
	w.mu.Lock()
	n := len(w.targets)
	w.mu.Unlock()
	if n == 0 {
		log.Printf("[watchdog] 未发现可守护的目标（y-client-netbar-user-ui/electron 与补丁通道均未找到），看门狗空转")
		return
	}
	log.Printf("[watchdog] 启动：守护 %d 个进程，间隔 %s，%s 内重启超过 %d 次触发锁机", n, w.interval, w.window, w.maxRestarts)
	w.checkAll()
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.checkAll()
		}
	}
}

func (w *Watchdog) checkAll() {
	w.mu.Lock()
	targets := append([]Target(nil), w.targets...)
	w.mu.Unlock()
	for _, t := range targets {
		w.check(t)
	}
}

func (w *Watchdog) check(t Target) {
	w.mu.Lock()
	susp := w.suspended[t.Name]
	w.mu.Unlock()
	if susp {
		return // already given up; wait for manual intervention
	}
	if processRunning(t.Exe) {
		w.setErr(t.Name, "")
		return
	}
	if err := w.start(t); err != nil {
		// Typical case: service starts at boot before the user logs in -> retry on the next tick.
		w.setErr(t.Name, err.Error())
		log.Printf("[watchdog] 拉起 %s 失败: %v", t.Name, err)
		return
	}
	w.setErr(t.Name, "")
	log.Printf("[watchdog] %s 不在运行，已重新拉起: %s", t.Name, t.Exe)
	w.recordRestart(t)
}

func (w *Watchdog) start(t Target) error {
	w.mu.Lock()
	inSession := w.session
	w.mu.Unlock()
	if t.GUI && inSession {
		return winsvc.LaunchInUserSession(t.Exe, nil, t.Dir)
	}
	cmd := exec.Command(t.Exe)
	cmd.Dir = t.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	// Console targets (e.g. the patcher) write output to a log file; stdout is lost in service mode.
	if !t.GUI {
		logDir := filepath.Join(t.Dir, "logs")
		if err := os.MkdirAll(logDir, 0o755); err == nil {
			f, err := os.OpenFile(filepath.Join(logDir, t.Name+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err == nil {
				cmd.Stdout = f
				cmd.Stderr = f
			}
		}
	}
	return cmd.Start()
}

// recordRestart logs a restart and checks the limit; if exceeded, it marks the target suspended and fires the lock callback.
func (w *Watchdog) recordRestart(t Target) {
	w.mu.Lock()
	now := time.Now()
	kept := w.restarts[t.Name][:0]
	for _, ts := range w.restarts[t.Name] {
		if now.Sub(ts) <= w.window {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	w.restarts[t.Name] = kept
	w.lastStart[t.Name] = now
	over := len(kept) > w.maxRestarts
	if over {
		w.suspended[t.Name] = true
	}
	onGiveUp := w.onGiveUp
	w.mu.Unlock()
	if over {
		reason := fmt.Sprintf("%s 内重启超过 %d 次，已停止守护该程序", w.window, w.maxRestarts)
		log.Printf("[watchdog] %s %s，触发本地锁机", t.Name, reason)
		if onGiveUp != nil {
			onGiveUp(t, reason)
		}
	}
}

func (w *Watchdog) setErr(name, msg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lastErr[name] = msg
}

// Status returns the current state of all targets (for the debug endpoint).
func (w *Watchdog) Status() []Status {
	w.mu.Lock()
	targets := append([]Target(nil), w.targets...)
	restarts := map[string]int{}
	suspended := map[string]bool{}
	lastStart := map[string]time.Time{}
	for name, list := range w.restarts {
		restarts[name] = len(list)
	}
	for name, v := range w.suspended {
		suspended[name] = v
	}
	for name, v := range w.lastStart {
		lastStart[name] = v
	}
	lastErr := map[string]string{}
	for name, v := range w.lastErr {
		lastErr[name] = v
	}
	w.mu.Unlock()

	out := make([]Status, 0, len(targets))
	for _, t := range targets {
		s := Status{Name: t.Name, Exe: t.Exe, Restarts: restarts[t.Name], Suspended: suspended[t.Name], LastError: lastErr[t.Name]}
		if ts, ok := lastStart[t.Name]; ok {
			s.LastRestart = ts.Format("2006-01-02 15:04:05")
		}
		s.Running = processRunning(t.Exe)
		out = append(out, s)
	}
	return out
}

// processRunning checks whether a process is running via tasklist, matching by image name.
// Output is GBK-encoded but process names are ASCII, so byte matching is unaffected by encoding.
func processRunning(exe string) bool {
	name := filepath.Base(exe)
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+name, "/FO", "CSV", "/NH").Output()
	if err != nil {
		return false
	}
	return bytes.Contains(out, []byte(`"`+name+`"`))
}
