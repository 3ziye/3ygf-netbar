package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
)

// Handler exposes the local protocol proxy consumed by the future block driver
// or a virtual disk layer. It binds loopback by default (configured addr).
func (a *Agent) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /api/status", a.handleStatus)
	mux.HandleFunc("POST /api/mount", a.handleMount)
	mux.HandleFunc("GET /api/block/{idx}", a.handleReadBlock)
	mux.HandleFunc("POST /api/block/{idx}", a.handleWriteBlock)
	mux.HandleFunc("POST /api/flush", a.handleFlush)
	mux.HandleFunc("POST /api/reset", a.handleReset)
	mux.HandleFunc("POST /api/unmount", a.handleUnmount)
	return mux
}

func (a *Agent) handleHealth(w http.ResponseWriter, r *http.Request) {
	st := a.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": "c-diskless", "version": st.Version,
		"mounted": st.Mounted, "machine_id": st.MachineID,
		"session_id": sessionID(st.Session), "chunk_size": st.ChunkSize,
		"pending_chunks": st.PendingChunks,
		"iscsi_addr": st.ISCSIAddr, "iscsi_iqn": st.ISCSIIQN,
	})
}

func (a *Agent) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.Status())
}

func (a *Agent) handleMount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MachineID string `json:"machine_id"`
		Image     string `json:"image"`
	}
	if r.Body != nil {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeError(w, clientErr(http.StatusBadRequest, "读取请求失败: %v", err))
			return
		}
		if len(strings.TrimSpace(string(body))) > 0 {
			if err := json.Unmarshal(body, &in); err != nil {
				writeError(w, clientErr(http.StatusBadRequest, "请求 JSON 无效"))
				return
			}
		}
	}
	sess, err := a.Mount(r.Context(), in.MachineID, in.Image)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "session": sess})
}

func (a *Agent) handleReadBlock(w http.ResponseWriter, r *http.Request) {
	idx, err := parseIdx(r.PathValue("idx"))
	if err != nil {
		writeError(w, err)
		return
	}
	data, err := a.ReadChunk(r.Context(), idx)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

func (a *Agent) handleWriteBlock(w http.ResponseWriter, r *http.Request) {
	idx, err := parseIdx(r.PathValue("idx"))
	if err != nil {
		writeError(w, err)
		return
	}
	// At most 32MB for a single block write; the session chunk size is checked
	// by WriteChunk after mount.
	data, err := io.ReadAll(io.LimitReader(r.Body, (32<<20)+1))
	if err != nil {
		writeError(w, clientErr(http.StatusBadRequest, "读取块内容失败: %v", err))
		return
	}
	if len(data) > 32<<20 {
		writeError(w, clientErr(http.StatusBadRequest, "块内容过大"))
		return
	}
	if err := a.WriteChunk(r.Context(), idx, data); err != nil {
		writeError(w, err)
		return
	}
	a.mu.Lock()
	pending := len(a.pending)
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "idx": idx, "buffered": pending > 0})
}

func (a *Agent) handleFlush(w http.ResponseWriter, r *http.Request) {
	n, err := a.Flush(r.Context())
	if err != nil {
		a.mu.Lock()
		pending := len(a.pending)
		a.mu.Unlock()
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "flushed": n, "pending": pending, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "flushed": n, "pending": 0})
}

func (a *Agent) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := a.Reset(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reset": true})
}

func (a *Agent) handleUnmount(w http.ResponseWriter, r *http.Request) {
	if err := a.Unmount(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func parseIdx(raw string) (int64, error) {
	idx, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || idx < 0 {
		return 0, clientErr(http.StatusBadRequest, "块号非法")
	}
	return idx, nil
}

func sessionID(s *Session) string {
	if s == nil {
		return ""
	}
	return s.ID
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("[c-diskless] 写响应失败: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var ce *ClientError
	if errors.As(err, &ce) {
		writeJSON(w, ce.Code, map[string]any{"ok": false, "error": ce.Msg})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": fmt.Sprint(err)})
}
