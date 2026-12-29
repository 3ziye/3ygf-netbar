package httpx

import "net/http"

// Health 返回标准化的 /health 处理函数：至少包含 ok、module、version，extra 可补充各端字段。
func Health(module, version string, extra map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{"ok": true, "module": module, "version": version}
		for k, v := range extra {
			body[k] = v
		}
		WriteJSON(w, http.StatusOK, body)
	}
}

// RegisterHealth 在 mux 上注册 GET /health。
func RegisterHealth(mux *http.ServeMux, module, version string, extra map[string]any) {
	mux.HandleFunc("GET /health", Health(module, version, extra))
}
