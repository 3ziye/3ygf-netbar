package httpx

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"netbar-common/logx"
)

func TestWrapRequestIDAndAccessLog(t *testing.T) {
	var buf bytes.Buffer
	prev := logx.Default()
	logx.SetDefault(logx.New(&buf, "portal-ui", logx.Info))
	defer logx.SetDefault(prev)

	h := Wrap("portal-ui", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := RequestIDFrom(r); id != "req-abc123" {
			t.Errorf("request id in context = %q", id)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ok"))
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/bootstrap?secret=hidden", nil)
	req.Header.Set("X-Request-ID", "req-abc123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || rec.Header().Get("X-Request-ID") != "req-abc123" {
		t.Fatalf("unexpected response: code=%d header=%q", rec.Code, rec.Header().Get("X-Request-ID"))
	}
	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("invalid access log: %v (%q)", err, buf.String())
	}
	if entry["request_id"] != "req-abc123" || entry["method"] != "GET" || entry["path"] != "/api/bootstrap" || entry["module"] != "portal-ui" {
		t.Fatalf("unexpected access entry: %+v", entry)
	}
	if entry["status"] != float64(http.StatusAccepted) || entry["level"] != "info" {
		t.Fatalf("unexpected status/level: %+v", entry)
	}
	if bytes.Contains(buf.Bytes(), []byte("hidden")) {
		t.Fatal("query string should not be logged")
	}
}

func TestRequestIDGeneratedAndSanitized(t *testing.T) {
	var got string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = RequestIDFrom(r)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if len(got) != 16 || rec.Header().Get("X-Request-ID") != got {
		t.Fatalf("generated id invalid: %q / %q", got, rec.Header().Get("X-Request-ID"))
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "bad\nid")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got == "bad\nid" || len(got) != 16 {
		t.Fatalf("malformed header should be replaced, got %q", got)
	}
}

func TestAccessLogErrorLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := logx.New(&buf, "idc", logx.Info)
	h := AccessLog(logger, "idc", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/x", nil))
	if !bytes.Contains(buf.Bytes(), []byte(`"level":"error"`)) {
		t.Fatalf("expected error level in log: %q", buf.String())
	}
}

func TestAPIVersionGuard(t *testing.T) {
	h := Wrap("idc", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Header().Get(apiVersionHeader) != APIVersion || rec.Code != http.StatusOK {
		t.Fatalf("expected version header %s, got %q / %d", APIVersion, rec.Header().Get(apiVersionHeader), rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set(apiVersionHeader, "99")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("unsupported version: code=%d rid=%q", rec.Code, rec.Header().Get("X-Request-ID"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["supported"] != APIVersion {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}
