package agent

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"netbar-common/authkit"
	"c-guardian/internal/protocol"
)

func TestSignedGetBindsActionAndMachine(t *testing.T) {
	const secret = "test-machine-secret"
	var gotAction, gotMachine string
	var gotTS int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMachine = r.Header.Get("X-NB-Machine-ID")
		rawTS := r.Header.Get("X-NB-Timestamp")
		gotTS, _ = strconv.ParseInt(rawTS, 10, 64)
		sig := r.Header.Get("X-NB-Signature")
		gotAction = "bootstrap"
		if !authkit.VerifyMachineSign(secret, "bootstrap", "A01", rawTS, sig) {
			gotAction = "bootstrap:invalid"
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	a := New(srv.URL, "A01", t.TempDir(), "", "")
	a.SetMachineSecret(secret)
	resp, err := a.signedGet(srv.URL+"/api/bootstrap", "bootstrap")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if gotMachine != "A01" || gotAction != "bootstrap" || time.Since(time.Unix(gotTS, 0)) > 5*time.Second {
		t.Fatalf("signedGet headers invalid: machine=%q action=%q ts=%d", gotMachine, gotAction, gotTS)
	}
}

func TestBootstrapAndFileUseMachineSignature(t *testing.T) {
	const secret = "portal-secret"
	seen := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawTS := r.Header.Get("X-NB-Timestamp")
		action := "bootstrap"
		if r.URL.Path == "/api/files/game-1" {
			action = "file:game-1"
		}
		if !authkit.VerifyMachineSign(secret, action, "A01", rawTS, r.Header.Get("X-NB-Signature")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		seen[r.URL.Path] = action
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	a := New(srv.URL, "A01", t.TempDir(), "", "")
	a.SetMachineSecret(secret)
	if _, err := a.Bootstrap("zh-CN"); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	body, ct, err := a.File("game-1")
	if err != nil || string(body) != "payload" || ct != "application/octet-stream" {
		t.Fatalf("File failed: body=%q ct=%q err=%v", body, ct, err)
	}
	if seen["/api/bootstrap"] != "bootstrap" || seen["/api/files/game-1"] != "file:game-1" {
		t.Fatalf("unexpected signed actions: %+v", seen)
	}
}

func TestHealthAndStatePersistence(t *testing.T) {
	dir := t.TempDir()
	a := New("http://127.0.0.1:22000", "A01", dir, "", "")
	a.SetVersion("0.5.0")
	if _, err := a.Login(protocol.LoginRequest{Account: "tester"}); err != nil {
		t.Fatal(err)
	}
	a.SetLocked("test")
	if h := a.Health(); h.MachineID != "A01" || h.Version != "0.5.0" || h.Status != StatusLocked {
		t.Fatalf("unexpected health: %+v", h)
	}
	if a.statePath() == "" {
		t.Fatal("statePath should not be empty with dataDir")
	}
	// 重新创建 Agent 应能加载已持久化状态
	a2 := New("http://127.0.0.1:22000", "A01", dir, "", "")
	if sess := a2.Session(); sess.Account != "tester" || sess.Status != StatusLocked {
		t.Fatalf("session state was not persisted: %+v", sess)
	}
}
