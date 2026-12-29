package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizePath(t *testing.T) {
	cases := map[string]string{
		"/api/bootstrap":                         "/api/bootstrap",
		"/api/files/A01":                         "/api/files/A01",
		"/api/resources/12345":                   "/api/resources/{id}",
		"/api/orders/GRP-1798550191880-1":        "/api/orders/{id}",
		"/api/resources/nbp_e_abcd1234efgh5678":  "/api/resources/{id}",
		"/assets/images/3ziye-logo-2026.png":     "/assets/images/3ziye-logo-2026.png",
		"/":                                      "/",
	}
	for in, want := range cases {
		if got := NormalizePath(in); got != want {
			t.Errorf("NormalizePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMetricsEndpointCountsRequests(t *testing.T) {
	mux := http.NewServeMux()
	RegisterMetrics(mux, "portal-ui", "0.5.0")
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	})
	h := Wrap("portal-ui", mux)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/ping", nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	if rec.Header().Get("Content-Type") != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("unexpected content type: %q", rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{
		`netbar_http_requests_total{method="GET",path="/api/ping",status="200"}`,
		`netbar_http_request_duration_seconds_count{method="GET",path="/api/ping",status="200"}`,
		`netbar_build_info{module="portal-ui",version="0.5.0"} 1`,
		"netbar_go_goroutines",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
}

func TestTraceParentCorrelation(t *testing.T) {
	var got string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = RequestIDFrom(r)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got != "4bf92f3577b34da6" || rec.Header().Get("X-Request-ID") != got {
		t.Fatalf("trace correlation failed: %q / %q", got, rec.Header().Get("X-Request-ID"))
	}
}
