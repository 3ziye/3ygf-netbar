package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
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

func TestSSECommandTriggersImmediatePoll(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/events/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "event: command\ndata: {\"machine_id\":\"A01\"}\n\n")
		case "/api/agent/commands":
			polls.Add(1)
			_, _ = w.Write([]byte(`{"commands":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	a := New(srv.URL, "A01", t.TempDir(), "", "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// consumeEventStream 在流结束后返回；收到 command 事件应立即触发一次拉取。
	if connected, _ := a.consumeEventStream(ctx, a.client); !connected {
		t.Fatal("expected stream to connect")
	}
	if polls.Load() != 1 {
		t.Fatalf("expected immediate command poll, got %d", polls.Load())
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

func TestLaunchFailureCodes(t *testing.T) {
	a := New("", "A01", t.TempDir(), t.TempDir(), "")
	_, err := a.Launch("g1")
	if got := protocol.ErrorCode(err); got != protocol.CodeSession {
		t.Fatalf("offline session code = %s, want %s", got, protocol.CodeSession)
	}
	a.session.Status = StatusActive
	_, err = a.Launch("g1")
	if got := protocol.ErrorCode(err); got != protocol.CodeNotFound {
		t.Fatalf("missing whitelist code = %s, want %s", got, protocol.CodeNotFound)
	}
	a.games["g1"] = protocol.GameItem{ID: "g1", Name: "Demo"}
	_, err = a.Launch("g1")
	if got := protocol.ErrorCode(err); got != protocol.CodeFileMissing {
		t.Fatalf("missing exe code = %s, want %s", got, protocol.CodeFileMissing)
	}
}
