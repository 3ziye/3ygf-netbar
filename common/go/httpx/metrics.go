package httpx

import (
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type metricKey struct {
	method string
	path   string
	status string
}

type metricValue struct {
	count uint64
	sum   float64
}

var (
	metricsMu     sync.Mutex
	metrics       = map[metricKey]metricValue{}
	processStart  = time.Now().Unix()
)

// MetricsMiddleware 记录 HTTP 请求计数与耗时，路径经归一化以控制指标基数。
func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		k := metricKey{method: r.Method, path: NormalizePath(r.URL.Path), status: strconv.Itoa(status)}
		metricsMu.Lock()
		v := metrics[k]
		v.count++
		v.sum += time.Since(start).Seconds()
		metrics[k] = v
		metricsMu.Unlock()
	})
}

// NormalizePath 将动态路径段折叠为 {id}，避免指标基数随资源 ID 增长。
func NormalizePath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 5 {
		parts = parts[:5]
	}
	for i, p := range parts {
		if p == "" {
			continue
		}
		if isDynamicSegment(p) {
			parts[i] = "{id}"
		}
	}
	return "/" + strings.Join(parts, "/")
}

func isDynamicSegment(s string) bool {
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return true
	}
	if hasLongDigits(s) {
		return true
	}
	if strings.HasPrefix(s, "nbp_") || strings.HasPrefix(s, "nbi_") || strings.HasPrefix(s, "u_") {
		return true
	}
	return false
}

// hasLongDigits 识别含 6 位以上连续数字的 ID（如 GRP-1798550191880-1、game_d2845b873136_1.0）。
func hasLongDigits(s string) bool {
	run := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			run++
			if run >= 6 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

// RegisterMetrics 在 mux 上注册 GET /metrics（Prometheus 文本格式）。
func RegisterMetrics(mux *http.ServeMux, module, version string) {
	mux.HandleFunc("GET /metrics", Metrics(module, version))
}

// Metrics 返回 Prometheus 文本格式的指标快照，无需额外依赖。
func Metrics(module, version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		metricsMu.Lock()
		keys := make([]metricKey, 0, len(metrics))
		for k := range metrics {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := keys[i], keys[j]
			if a.path != b.path {
				return a.path < b.path
			}
			if a.method != b.method {
				return a.method < b.method
			}
			return a.status < b.status
		})
		snapshot := make(map[metricKey]metricValue, len(keys))
		for _, k := range keys {
			snapshot[k] = metrics[k]
		}
		metricsMu.Unlock()

		var sb strings.Builder
		sb.WriteString("# HELP netbar_http_requests_total HTTP 请求总数\n")
		sb.WriteString("# TYPE netbar_http_requests_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(&sb, "netbar_http_requests_total{method=%q,path=%q,status=%q} %d\n",
				k.method, k.path, k.status, snapshot[k].count)
		}
		sb.WriteString("# HELP netbar_http_request_duration_seconds HTTP 请求耗时总和\n")
		sb.WriteString("# TYPE netbar_http_request_duration_seconds summary\n")
		for _, k := range keys {
			labels := fmt.Sprintf("method=%q,path=%q,status=%q", k.method, k.path, k.status)
			fmt.Fprintf(&sb, "netbar_http_request_duration_seconds_sum{%s} %.6f\n", labels, snapshot[k].sum)
			fmt.Fprintf(&sb, "netbar_http_request_duration_seconds_count{%s} %d\n", labels, snapshot[k].count)
		}
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		fmt.Fprintf(&sb, "# TYPE netbar_go_goroutines gauge\nnetbar_go_goroutines %d\n", runtime.NumGoroutine())
		fmt.Fprintf(&sb, "# TYPE netbar_go_mem_alloc_bytes gauge\nnetbar_go_mem_alloc_bytes %d\n", ms.Alloc)
		fmt.Fprintf(&sb, "# TYPE netbar_process_start_time_seconds gauge\nnetbar_process_start_time_seconds %d\n", processStart)
		fmt.Fprintf(&sb, "# TYPE netbar_build_info gauge\nnetbar_build_info{module=%q,version=%q} 1\n", module, version)

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(sb.String()))
	}
}
