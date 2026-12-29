// Package logx 提供各端统一的进程日志初始化。
package logx

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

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

// Reset 恢复 log 输出到标准输出（主要用于测试）。
func Reset() {
	log.SetFlags(log.LstdFlags)
	log.SetOutput(os.Stderr)
}
