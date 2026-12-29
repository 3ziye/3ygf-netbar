package apisdk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"netbar-common/authkit"
	"netbar-common/httpx"
)

func TestHealthAndVersionHeaders(t *testing.T) {
	srv := httptest.NewServer(httpx.Wrap("idc", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.Health("idc", "0.5.0", nil)(w, r)
	})))
	defer srv.Close()

	c := New(srv.URL)
	c.RequestID = "sdk-req-1"
	h, err := c.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !h.OK || h.Module != "idc" || h.Version != "0.5.0" || h.RequestID != "sdk-req-1" || h.APIVersion != APIVersion {
		t.Fatalf("unexpected health: %+v", h)
	}
	if _, err := c.Metrics(context.Background()); err != nil {
		t.Fatalf("metrics: %v", err)
	}
	c.Version = "99"
	_, err = c.Health(context.Background())
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("expected 400 for unsupported version, got %v", err)
	}
}

func TestIDCLoginAndAudit(t *testing.T) {
	secret := "admin-token-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-NB-API-Version") != APIVersion {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/api/login":
			_, _ = w.Write([]byte(`{"token":"` + secret + `"}`))
		case "/api/ops/audit":
			if r.Header.Get("X-Admin-Token") != secret {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"entries":[{"ts":"2026-12-29T00:00:00Z","action":"resource.delete","actor":"admin","ok":true}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	if _, err := c.IDCLogin(context.Background(), "admin", "pass"); err != nil {
		t.Fatal(err)
	}
	entries, err := c.IDCOpsAudit(context.Background())
	if err != nil || len(entries) != 1 || entries[0].Action != "resource.delete" {
		t.Fatalf("audit = %+v err=%v", entries, err)
	}
	if _, err := c.IDCManifest(context.Background()); err == nil {
		t.Fatal("expected 404 APIError")
	}
}

func TestMachineSignAndBootstrap(t *testing.T) {
	const secret, machineID = "machine-secret", "A01"
	tok := "nbp_e_signed"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/machine/token":
			var body struct {
				MachineID string `json:"machine_id"`
				TS        string `json:"ts"`
				Sig       string `json:"sig"`
			}
			if err := jsonDecode(r, &body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body.MachineID != machineID || !authkit.VerifyMachineSign(secret, "machine-token", body.MachineID, body.TS, body.Sig) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"end_token":"` + tok + `"}`))
		case "/api/bootstrap":
			if r.URL.Query().Get("lang") != "zh-CN" || r.Header.Get("Authorization") != "Bearer "+tok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"ok":true,"offline":false}`))
		case "/api/files/game-1":
			if !authkit.VerifyMachineSign(secret, "file:game-1", machineID, r.Header.Get("X-NB-Timestamp"), r.Header.Get("X-NB-Signature")) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	c.MachineID, c.MachineSecret = machineID, secret
	got, err := c.PortalIssueMachineToken(context.Background(), machineID)
	if err != nil || got != tok {
		t.Fatalf("machine token = %q err=%v", got, err)
	}
	boot, err := c.PortalBootstrap(context.Background(), "zh-CN", machineID)
	if err != nil || !strings.Contains(string(boot), `"offline":false`) {
		t.Fatalf("bootstrap = %s err=%v", boot, err)
	}
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/api/files/game-1", &out); err != nil || out["ok"] != true {
		t.Fatalf("signed file = %+v err=%v", out, err)
	}
}

func TestCashierOperatorLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			_, _ = w.Write([]byte(`{"token":"op-token"}`))
			return
		}
		if r.Header.Get("X-Operator-Token") != "op-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"calls":[]}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	if _, err := c.CashierOperatorLogin(context.Background(), "admin", "pass"); err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := c.GetJSON(context.Background(), "/api/state", &state); err != nil {
		t.Fatal(err)
	}
}

func jsonDecode(r *http.Request, out any) error {
	return json.NewDecoder(r.Body).Decode(out)
}

func TestActionFor(t *testing.T) {
	cases := map[string]string{
		"/api/bootstrap":         "bootstrap",
		"/api/auth/machine/token": "machine-token",
		"/api/files/game-1":      "file:game-1",
		"/api/commands":          "api/commands",
	}
	for in, want := range cases {
		if got := ActionFor(in); got != want {
			t.Errorf("ActionFor(%q) = %q, want %q", in, got, want)
		}
	}
}
