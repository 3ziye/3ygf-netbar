// Package logx 提供各端统一的进程日志初始化与结构化 JSON 日志。
package logx

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Level 表示日志级别，按严重程度递增。
type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

var levelNames = [...]string{"debug", "info", "warn", "error"}

func (l Level) String() string {
	if l < Debug || int(l) >= len(levelNames) {
		return "info"
	}
	return levelNames[l]
}

// ParseLevel 解析级别名，无法识别时返回 Info。
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return Debug
	case "warn", "warning":
		return Warn
	case "error":
		return Error
	default:
		return Info
	}
}

// Logger 输出结构化 JSON 行，字段包含 ts/level/msg/module 及调用方附加字段。
type Logger struct {
	mu     sync.Mutex
	w      io.Writer
	rot    *RotateWriter
	module string
	level  Level
}

var (
	defaultMu sync.RWMutex
	defaultL  = &Logger{w: os.Stdout, level: Info}
)

// Default 返回全局默认结构化日志器（供 HTTP 中间件使用）。
func Default() *Logger {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultL
}

// SetDefault 替换全局默认结构化日志器；传 nil 恢复为标准输出。
func SetDefault(l *Logger) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if l == nil {
		defaultL = &Logger{w: os.Stdout, level: Info}
	} else {
		defaultL = l
	}
}

// New 基于已有 writer 创建结构化日志器。
func New(w io.Writer, module string, level Level) *Logger {
	if w == nil {
		w = os.Stdout
	}
	return &Logger{w: w, module: module, level: level}
}

// NewFile 创建带大小轮转的文件日志器；teeStdout=true 时同时输出到标准输出。
// maxMB<=0 表示不轮转，keep<=0 表示保留 3 个历史文件。
func NewFile(dir, name, module string, level Level, maxMB, keep int, teeStdout bool) (*Logger, io.Closer, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, name)
	var w io.Writer
	var rot *RotateWriter
	if maxMB > 0 {
		r, err := NewRotateWriter(path, int64(maxMB)*1024*1024, keep)
		if err != nil {
			return nil, nil, err
		}
		rot = r
	} else {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, nil, err
		}
		rot = &RotateWriter{f: f, path: path, keep: 1, maxBytes: 1 << 62}
	}
	if teeStdout {
		w = io.MultiWriter(os.Stdout, rot)
	} else {
		w = rot
	}
	return &Logger{w: w, rot: rot, module: module, level: level}, rot, nil
}

// SetLevel 修改最低输出级别。
func (l *Logger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

// Log 输出一条结构化日志；fields 中的键将平铺到 JSON 顶层。
func (l *Logger) Log(level Level, msg string, fields map[string]any) {
	if level < l.level {
		return
	}
	entry := map[string]any{
		"ts":    time.Now().UTC().Format(time.RFC3339Nano),
		"level": level.String(),
		"msg":   msg,
	}
	if l.module != "" {
		entry["module"] = l.module
	}
	for k, v := range fields {
		if k != "" {
			entry[k] = v
		}
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.w.Write(append(b, '\n'))
}

func (l *Logger) Debug(msg string, fields map[string]any) { l.Log(Debug, msg, fields) }
func (l *Logger) Info(msg string, fields map[string]any)  { l.Log(Info, msg, fields) }
func (l *Logger) Warn(msg string, fields map[string]any)  { l.Log(Warn, msg, fields) }
func (l *Logger) Error(msg string, fields map[string]any) { l.Log(Error, msg, fields) }

// Close 关闭底层轮转文件（非文件日志器为空操作）。
func (l *Logger) Close() error {
	if l.rot == nil {
		return nil
	}
	return l.rot.Close()
}

// RotateWriter 按文件大小轮转：达到 maxBytes 时切换为 path.1、path.2 …，最多保留 keep 个历史文件。
type RotateWriter struct {
	mu       sync.Mutex
	path     string
	f        *os.File
	size     int64
	maxBytes int64
	keep     int
}

// NewRotateWriter 打开或创建 path 并准备轮转。
func NewRotateWriter(path string, maxBytes int64, keep int) (*RotateWriter, error) {
	if keep < 1 {
		keep = 3
	}
	if maxBytes <= 0 {
		maxBytes = 1024 * 1024
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &RotateWriter{path: path, f: f, size: info.Size(), maxBytes: maxBytes, keep: keep}, nil
}

func (w *RotateWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotateWriter) rotateLocked() error {
	if err := w.f.Close(); err != nil {
		return err
	}
	_ = os.Remove(fmt.Sprintf("%s.%d", w.path, w.keep))
	for i := w.keep - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", w.path, i)
		dst := fmt.Sprintf("%s.%d", w.path, i+1)
		if _, err := os.Stat(src); err == nil {
			_ = os.Remove(dst)
			_ = os.Rename(src, dst)
		}
	}
	first := fmt.Sprintf("%s.%d", w.path, 1)
	_ = os.Remove(first)
	_ = os.Rename(w.path, first)
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w.f = f
	w.size = 0
	return nil
}

// Close 关闭当前日志文件。
func (w *RotateWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// InitFile 将标准库 log 输出重定向到 dir/name（追加写），teeStdout=true 时同时写标准输出。
// 返回日志文件句柄，调用方在进程退出前关闭；初始化失败时保持原有 log 输出不变。
func InitFile(dir, name string, teeStdout bool) (io.Closer, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if teeStdout {
		log.SetOutput(io.MultiWriter(os.Stdout, f))
	} else {
		log.SetOutput(f)
	}
	return f, nil
}

// InitJSON 初始化结构化 JSON 日志（带轮转）并设为全局默认日志器。
// 标准库 log 保持原有输出（不写入结构化文件，避免破坏 JSON 行格式）；
// NETBAR_LOG_LEVEL 覆盖传入级别。返回结构化日志器与关闭函数。
func InitJSON(dir, name, module string, level Level, maxMB, keep int, teeStdout bool) (*Logger, io.Closer, error) {
	if v := os.Getenv("NETBAR_LOG_LEVEL"); v != "" {
		level = ParseLevel(v)
	}
	l, closer, err := NewFile(dir, name, module, level, maxMB, keep, teeStdout)
	if err != nil {
		return nil, nil, err
	}
	SetDefault(l)
	return l, closer, nil
}

// Reset 恢复 log 输出与默认结构化日志器（主要用于测试）。
func Reset() {
	log.SetFlags(log.LstdFlags)
	log.SetOutput(os.Stderr)
	SetDefault(nil)
}
