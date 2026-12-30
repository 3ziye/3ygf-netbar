package update

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

var channelRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)

// Handler 返回桌面端更新通道的 HTTP 处理器。
//
// 目录布局：<dir>/<channel>/manifest.json 与 <dir>/<channel>/files/<安装包>。
func Handler(dir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/desktop-updates/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		channel := r.URL.Query().Get("channel")
		if channel == "" {
			channel = "stable"
		}
		if !channelRe.MatchString(channel) {
			http.Error(w, "非法更新通道", http.StatusBadRequest)
			return
		}
		p := filepath.Join(dir, channel, "manifest.json")
		if _, err := os.Stat(p); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, p)
	})
	mux.HandleFunc("GET /api/desktop-updates/files/{file}", func(w http.ResponseWriter, r *http.Request) {
		channel := r.URL.Query().Get("channel")
		if channel == "" {
			channel = "stable"
		}
		name := r.PathValue("file")
		if !channelRe.MatchString(channel) || !validName(name) {
			http.Error(w, "非法文件名或通道", http.StatusBadRequest)
			return
		}
		p := filepath.Join(dir, channel, "files", name)
		if _, err := os.Stat(p); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
		http.ServeFile(w, r, p)
	})
	return mux
}

// Register 将桌面端更新通道挂载到现有 ServeMux。
func Register(mux *http.ServeMux, dir string) {
	if mux == nil {
		return
	}
	h := Handler(dir)
	mux.Handle("GET /api/desktop-updates/manifest.json", h)
	mux.Handle("GET /api/desktop-updates/files/{file}", h)
}

// ChannelDir 返回指定通道目录；通道名非法时返回错误。
func ChannelDir(dir, channel string) (string, error) {
	if channel == "" {
		channel = "stable"
	}
	if !channelRe.MatchString(channel) {
		return "", errors.New("通道名只允许字母数字、下划线与中划线（1..32 字符）")
	}
	return filepath.Join(dir, channel), nil
}
