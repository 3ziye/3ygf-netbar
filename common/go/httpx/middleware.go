package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"netbar-common/logx"
)

const (
	requestIDHeader    = "X-Request-ID"
	apiVersionHeader   = "X-NB-API-Version"
	// APIVersion 是 REST 契约的当前主版本，通过响应头声明并校验客户端请求头。
	APIVersion = "1"
)

type requestIDKey struct{}

// RequestID 从请求头读取或生成请求 ID，写入响应头与 request context。
// 仅接受 64 字符内的字母数字与 -_，避免日志注入。
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := sanitizeRequestID(r.Header.Get(requestIDHeader))
		if id == "" {
			id = traceIDFromTraceparent(r.Header.Get("traceparent"))
		}
		if id == "" {
			id = randomRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// WithRequestID 将请求 ID 放入 context（测试中构造请求时使用）。
func WithRequestID(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), requestIDKey{}, sanitizeRequestID(id)))
}

// RequestIDFrom 读取请求关联的 ID。
func RequestIDFrom(r *http.Request) string {
	if r == nil {
		return ""
	}
	if id, ok := r.Context().Value(requestIDKey{}).(string); ok {
		return id
	}
	return sanitizeRequestID(r.Header.Get(requestIDHeader))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(p)
	s.bytes += n
	return n, err
}

// Flush 透传底层 http.Flusher，使 SSE 流经中间件包装后仍可逐帧刷新。
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		if s.status == 0 {
			s.WriteHeader(http.StatusOK)
		}
		f.Flush()
	}
}

// Unwrap 暴露底层 ResponseWriter，供 http.ResponseController 等按需取回原始接口。
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// AccessLog 以结构化 JSON 记录每次 HTTP 访问，包含 request_id、method、path、status、duration_ms 与 ip。
func AccessLog(logger *logx.Logger, module string, next http.Handler) http.Handler {
	if logger == nil {
		logger = logx.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			level := logx.Info
			if status >= 500 {
				level = logx.Error
			} else if status >= 400 {
				level = logx.Warn
			}
			logger.Log(level, "http access", map[string]any{
				"request_id":   RequestIDFrom(r),
				"method":       r.Method,
				"path":         r.URL.Path,
				"status":       status,
				"duration_ms":  float64(time.Since(start).Microseconds()) / 1000,
				"response_bytes": rec.bytes,
				"ip":           clientIP(r),
			})
		}()
		next.ServeHTTP(rec, r)
	})
}

// APIVersionGuard 在响应头声明当前 REST 契约版本；客户端可发送
// X-NB-API-Version 显式锁定版本，不支持的版本返回 400。
func APIVersionGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(apiVersionHeader, APIVersion)
		if v := strings.TrimSpace(r.Header.Get(apiVersionHeader)); v != "" && v != APIVersion {
			WriteJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": "unsupported API version: " + v, "supported": APIVersion,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Wrap 组合 RequestID、AccessLog、APIVersionGuard 与指标，供各 HTTP 服务统一接入。
func Wrap(module string, next http.Handler) http.Handler {
	return RequestID(AccessLog(nil, module, APIVersionGuard(MetricsMiddleware(next))))
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		if part := strings.TrimSpace(strings.Split(fwd, ",")[0]); part != "" {
			return part
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func sanitizeRequestID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 64 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return ""
		}
	}
	return s
}

// traceIDFromTraceparent 从 W3C traceparent（00-<32hex>-<16hex>-<2hex>）提取 16 位 trace 前缀，
// 使反向代理或上游链路的 trace 与本地访问日志 request_id 可关联。
func traceIDFromTraceparent(s string) string {
	parts := strings.Split(strings.TrimSpace(s), "-")
	if len(parts) != 4 || len(parts[1]) != 32 {
		return ""
	}
	id := strings.ToLower(parts[1])[:16]
	return sanitizeRequestID(id)
}

func randomRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}
