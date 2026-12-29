package authkit

import (
	"strconv"
	"testing"
	"time"
)

func TestMachineSignAndVerify(t *testing.T) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := MachineSign("secret", "bootstrap", "A01", mustInt64(ts))
	if !VerifyMachineSign("secret", "bootstrap", "A01", ts, sig) {
		t.Fatal("valid signature must pass")
	}
	if VerifyMachineSign("secret", "files:x", "A01", ts, sig) {
		t.Fatal("signature must bind to action")
	}
	if VerifyMachineSign("secret", "bootstrap", "A02", ts, sig) {
		t.Fatal("signature must bind to machine id")
	}
	if VerifyMachineSign("other", "bootstrap", "A01", ts, sig) {
		t.Fatal("signature must bind to secret")
	}
	old := strconv.FormatInt(time.Now().Unix()-3600, 10)
	if VerifyMachineSign("secret", "bootstrap", "A01", old, MachineSign("secret", "bootstrap", "A01", mustInt64(old))) {
		t.Fatal("expired timestamp must be rejected")
	}
}

func mustInt64(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}
