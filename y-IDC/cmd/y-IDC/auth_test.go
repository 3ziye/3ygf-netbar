package main

import (
	"net/http"
	"testing"
)

// TestServerLoginSecrets: a store server may only log in with a registered
// server_id and matching secret; unregistered IDs pass only in explicit demo mode.
func TestServerLoginSecrets(t *testing.T) {
	setupCodeTest(t)
	oldSecrets, oldDemo := serverSecrets, demoMode
	t.Cleanup(func() { serverSecrets, demoMode = oldSecrets, oldDemo })

	cases := []struct {
		name    string
		secrets map[string]string
		demo    bool
		body    string
		want    int
	}{
		{"no secrets configured", map[string]string{}, false, `{"server_id":"evil-01","secret":"whatever"}`, http.StatusUnauthorized},
		{"wrong secret", map[string]string{"server-01": "s3cret"}, false, `{"server_id":"server-01","secret":"nope"}`, http.StatusUnauthorized},
		{"unknown server", map[string]string{"server-01": "s3cret"}, false, `{"server_id":"evil-01","secret":"s3cret"}`, http.StatusUnauthorized},
		{"correct secret", map[string]string{"server-01": "s3cret"}, false, `{"server_id":"server-01","secret":"s3cret"}`, http.StatusOK},
		{"demo mode", map[string]string{}, true, `{"server_id":"evil-01","secret":"whatever"}`, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			serverSecrets, demoMode = tc.secrets, tc.demo
			code, _ := call(t, handleServerLogin, "POST", "/api/server/login", tc.body, "")
			if code != tc.want {
				t.Fatalf("status = %d, want %d", code, tc.want)
			}
		})
	}
}
