package auth

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"netbar-common/authkit"
)

func TestMachineGuardStrictAndCompat(t *testing.T) {
	secret := "test-secret"
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	guard := func(mode string) http.HandlerFunc {
		return New(nil, "s1", mode).MachineGuard(secret, func(r *http.Request) string { return "bootstrap" }, ok)
	}
	// strict: anonymous is rejected
	rr := httptest.NewRecorder()
	guard("strict")(rr, httptest.NewRequest("GET", "/api/bootstrap?machine_id=A01", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("strict anonymous = %d", rr.Code)
	}
	// compat: anonymous allowed for legacy callers
	rr = httptest.NewRecorder()
	guard("compat")(rr, httptest.NewRequest("GET", "/api/bootstrap?machine_id=A01", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("compat anonymous = %d", rr.Code)
	}
	// valid signature works in strict mode
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := authkit.MachineSign(secret, "bootstrap", "A01", mustUnix(ts))
	req := httptest.NewRequest("GET", "/api/bootstrap?machine_id=A01&ts="+ts+"&sig="+sig, nil)
	rr = httptest.NewRecorder()
	guard("strict")(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("valid signature = %d %s", rr.Code, rr.Body.String())
	}
	// invalid signature rejected even in compat mode
	req = httptest.NewRequest("GET", "/api/bootstrap?machine_id=A01&ts="+ts+"&sig=bad", nil)
	rr = httptest.NewRecorder()
	guard("compat")(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("invalid signature in compat = %d", rr.Code)
	}
}

func mustUnix(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}
