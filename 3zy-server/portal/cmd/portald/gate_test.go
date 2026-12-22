package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"netbar-idc/protocol"
)

// TestCashierGateRequiresSecret: an unconfigured cashier secret must disable the
// cashier API instead of leaving card issuance and top-ups open to the LAN.
func TestCashierGateRequiresSecret(t *testing.T) {
	h := cashierGate("", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/cashier/checkin", nil)
	req.Header.Set("X-Cashier-Token", "")
	h(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("empty secret must disable cashier API: %d %s", rr.Code, rr.Body.String())
	}
}

// TestLicenseGate: an invalid license blocks the handler; a valid or unknown
// (standalone mode) license lets it through.
func TestLicenseGate(t *testing.T) {
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	cases := []struct {
		name string
		lic  *protocol.LicenseCheckResult
		want int
	}{
		{"invalid", &protocol.LicenseCheckResult{Allowed: false, Reason: "未授权"}, http.StatusForbidden},
		{"valid", &protocol.LicenseCheckResult{Allowed: true}, http.StatusOK},
		{"standalone", nil, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			licenseGate(func() *protocol.LicenseCheckResult { return tc.lic }, ok)(rr, httptest.NewRequest("POST", "/api/member/recharge", nil))
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rr.Code, tc.want, rr.Body.String())
			}
		})
	}
}
