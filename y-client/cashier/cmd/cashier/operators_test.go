package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestOperatorRolesAndLogin(t *testing.T) {
	dir := t.TempDir()
	s, err := newOperatorStore(filepath.Join(dir, "operators.json"), "strong-pass")
	if err != nil {
		t.Fatal(err)
	}
	adminToken, role, ok := s.Login("admin", "strong-pass")
	if !ok || role != roleAdmin {
		t.Fatalf("admin login failed: role=%s ok=%v", role, ok)
	}
	if _, _, ok := s.Login("admin", "admin123"); ok {
		t.Fatal("wrong password must fail")
	}
	if err := s.UpsertOperator("clerk", "clerk-pass", roleCashier); err != nil {
		t.Fatal(err)
	}
	clerkToken, _, ok := s.Login("clerk", "clerk-pass")
	if !ok {
		t.Fatal("clerk login failed")
	}
	okHandler := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	// cashier can read and perform cashier actions but cannot close shifts
	for _, tc := range []struct {
		token, method string
		want          int
	}{
		{adminToken, "POST", http.StatusOK},
		{clerkToken, "GET", http.StatusOK},
		{clerkToken, "POST", http.StatusOK},
		{"", "GET", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(tc.method, "/api/state", nil)
		if tc.token != "" {
			req.Header.Set("X-Operator-Token", tc.token)
		}
		rr := httptest.NewRecorder()
		s.WithRole(roleViewer, okHandler)(rr, req)
		if rr.Code != tc.want {
			t.Fatalf("withRole(viewer) token=%s method=%s = %d, want %d", tc.token, tc.method, rr.Code, tc.want)
		}
	}
	req := httptest.NewRequest("POST", "/api/shifts/s1/close", nil)
	req.Header.Set("X-Operator-Token", clerkToken)
	rr := httptest.NewRecorder()
	withOperatorAuth(http.HandlerFunc(okHandler), s).ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("clerk must not close shifts: %d", rr.Code)
	}
	// persisted file should not contain plaintext password
	b, _ := json.Marshal(s.ops)
	if strings.Contains(string(b), "strong-pass") {
		t.Fatal("plaintext password must not be stored")
	}
}

func TestOperatorStoreUpgradesDefaultAdminPass(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "operators.json")
	old, err := newOperatorStore(file, "admin123")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := old.Login("admin", "admin123"); !ok {
		t.Fatal("default admin login failed")
	}
	updated, err := newOperatorStore(file, "netbar-demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := updated.Login("admin", "admin123"); ok {
		t.Fatal("old default password must stop working after upgrade")
	}
	if _, _, ok := updated.Login("admin", "netbar-demo"); !ok {
		t.Fatal("configured admin password must work after upgrade")
	}
	// A custom password must not be overwritten by a later env change.
	custom, err := newOperatorStore(file, "other-pass")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := custom.Login("admin", "netbar-demo"); !ok {
		t.Fatal("custom admin password must be preserved")
	}
}
