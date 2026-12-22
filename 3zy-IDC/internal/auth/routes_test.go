package auth

import (
	"net/http"
	"testing"
)

// TestRegisterNoRouteConflict ensures all IDC auth routes mount without a
// ServeMux pattern conflict (which would panic at startup).
func TestRegisterNoRouteConflict(t *testing.T) {
	s := newTestServer(t)
	mux := http.NewServeMux()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("route registration panicked: %v", r)
		}
	}()
	s.Register(mux)
}
