package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"netbar-common/authkit"
)

func TestWithAdminOrSigned(t *testing.T) {
	serverSecrets = map[string]string{"portal-01": "secret-1"}
	defer func() { serverSecrets = nil }()
	action := func(r *http.Request) string { return "assets:" + r.URL.Query().Get("path") }
	next := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	h := withAdminOrSigned(action, next)

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	path := "spider-assets/17yoo/a.jpg"
	sig := authkit.MachineSign("secret-1", "assets:"+path, "portal-assets", mustUnix(ts))
	req := httptest.NewRequest("GET", "/assets/"+path+"?path="+path+"&ts="+ts+"&machine_id=portal-assets&sig="+sig, nil)
	rr := httptest.NewRecorder()
	h(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("valid signed asset = %d %s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	h(rr, httptest.NewRequest("GET", "/assets/"+path+"?path="+path+"&ts="+ts+"&machine_id=portal-assets&sig=bad", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("invalid signature must be rejected: %d", rr.Code)
	}
}

func mustUnix(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}
