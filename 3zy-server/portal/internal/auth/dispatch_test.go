package auth

import (
	"strings"
	"testing"
	"time"

	"netbar-common/authkit"
	"netbar-server/internal/store"
)

func TestDispatchQRLookupAndApprove(t *testing.T) {
	m, st := newTestManager(t)
	_ = st.UpsertGrant(store.Grant{UserID: "u_d", StoreID: "store-001", Role: "customer", Account: "M9"})
	ticket, hash, _ := authkit.NewToken(PrefixQR)
	now := time.Now()
	_ = st.SaveQR(store.QRChallenge{TicketHash: hash, Scene: "seat_login", EndRef: "A07", State: "pending",
		StoreID: "store-001", CreatedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(120 * time.Second).Format(time.RFC3339)})

	// lookup
	res, err := m.Dispatch("qr.lookup", map[string]any{"ticket": ticket, "user_id": "u_d"})
	if err != nil {
		t.Fatal(err)
	}
	rm := res.(map[string]any)
	if rm["valid"] != true || rm["end_ref"] != "A07" {
		t.Fatalf("lookup: %+v", rm)
	}
	// approve via relay
	res, err = m.Dispatch("qr.approve", map[string]any{"ticket": ticket, "user_id": "u_d", "confirm": true})
	if err != nil {
		t.Fatal(err)
	}
	rm = res.(map[string]any)
	if rm["ok"] != true {
		t.Fatalf("approve: %+v", rm)
	}
	c, _ := st.QR(hash)
	if c.State != "approved" || !strings.HasPrefix(c.ResultToken, PrefixUser) {
		t.Fatalf("qr state: %+v", c)
	}
}

func TestDispatchMobileCallGate(t *testing.T) {
	m, st := newTestManager(t)
	_ = st.UpsertGrant(store.Grant{UserID: "u_m", StoreID: "store-001", Role: "customer", Account: "M1"})
	res, err := m.Dispatch("mobile.call", map[string]any{"action": "member.balance", "user_id": "u_m"})
	if err != nil {
		t.Fatal(err)
	}
	if res.(map[string]any)["ok"] != true {
		t.Fatalf("member call: %+v", res)
	}
	// No grant -> rejected.
	res, err = m.Dispatch("mobile.call", map[string]any{"action": "member.balance", "user_id": "u_stranger"})
	if err != nil {
		t.Fatal(err)
	}
	if res.(map[string]any)["ok"] != false {
		t.Fatalf("stranger call: %+v", res)
	}
}
