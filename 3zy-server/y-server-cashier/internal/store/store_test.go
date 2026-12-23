package store

import (
	"path/filepath"
	"testing"
	"time"

	"netbar-cashier/internal/pricing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "billing.db"), "")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestCheckinSelectsRuleAndLocksPrice(t *testing.T) {
	s := testStore(t)
	if err := s.UpsertPricingRule(pricing.Rule{
		ID: "vip-rate", Name: "会员价", Scope: "member", Match: "vip",
		HourlyPrice: 2, DailyCap: 3, Active: true,
	}); err != nil {
		t.Fatal(err)
	}
	sess, err := s.CheckinWithOptions("A01", "vip001", 20, pricing.Input{
		MemberLevel: "VIP", RoomType: "hall", At: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sess.HourlyPrice != 2 || sess.RateRuleID != "vip-rate" {
		t.Fatalf("locked rate = %v/%q, want 2/vip-rate", sess.HourlyPrice, sess.RateRuleID)
	}
	// Deleting the rule must not change the already-locked session price.
	if err := s.DeletePricingRule("vip-rate"); err != nil {
		t.Fatal(err)
	}
	live, err := s.ActiveSession("A01")
	if err != nil || live.HourlyPrice != 2 {
		t.Fatalf("session rate changed after rule deletion: %+v %v", live, err)
	}
	// One seat cannot have two active sessions.
	if _, err := s.Checkin("A01", "other", 10); err == nil {
		t.Fatal("second checkin on an occupied seat must fail")
	}
}

func TestSwitchPreservesBalanceAndRate(t *testing.T) {
	s := testStore(t)
	sess, err := s.CheckinWithRate("A01", "u1", 20, RuleSnapshot{Price: 4, Cap: 60}, "vip")
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.Switch(sess.ID, "A02")
	if err != nil {
		t.Fatal(err)
	}
	if next.MachineID != "A02" || next.FromMachineID != "A01" || next.HourlyPrice != 4 {
		t.Fatalf("unexpected switched session: %+v", next)
	}
	if next.InitialBalance < 19.99 || next.InitialBalance > 20 {
		t.Fatalf("unused balance was not carried over: %v", next.InitialBalance)
	}
	if old, err := s.ActiveSession("A01"); err != nil || old != nil {
		t.Fatalf("old seat should be free: %+v %v", old, err)
	}
	if _, err := s.ActiveSession("A02"); err != nil {
		t.Fatal(err)
	}
	// Switching to an occupied seat fails and leaves both sessions intact.
	if _, err := s.Switch(next.ID, "A02"); err == nil {
		t.Fatal("switching to the same/occupied seat must fail")
	}
}

func TestRenewIsIdempotentAndExtendsActiveSessions(t *testing.T) {
	s := testStore(t)
	if _, err := s.Checkin("B01", "u2", 5); err != nil {
		t.Fatal(err)
	}
	before, err := s.ActiveSession("B01")
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Renew("u2", 20, "MT-123")
	if err != nil {
		t.Fatal(err)
	}
	if out["extended"].(int64) != 1 {
		t.Fatalf("expected one session extended, got %+v", out)
	}
	after, err := s.ActiveSession("B01")
	if err != nil {
		t.Fatal(err)
	}
	if after.InitialBalance < before.InitialBalance+19.99 {
		t.Fatalf("balance not extended: %v -> %v", before.InitialBalance, after.InitialBalance)
	}
	out, err = s.Renew("u2", 20, "MT-123")
	if err != nil {
		t.Fatal(err)
	}
	if out["duplicate"] != true || out["extended"].(int64) != 0 {
		t.Fatalf("duplicate reference must not extend again: %+v", out)
	}
	again, err := s.ActiveSession("B01")
	if err != nil {
		t.Fatal(err)
	}
	if again.InitialBalance != after.InitialBalance {
		t.Fatalf("duplicate renewal changed balance: %v -> %v", after.InitialBalance, again.InitialBalance)
	}
}

func TestPricingRuleRoundTrip(t *testing.T) {
	s := testStore(t)
	rule := pricing.Rule{ID: "night", Name: "夜间", Scope: "time", Match: "22:00-06:00",
		HourlyPrice: 3.5, DailyCap: 20, Priority: 4, Active: true}
	if err := s.UpsertPricingRule(rule); err != nil {
		t.Fatal(err)
	}
	list, err := s.PricingRules()
	if err != nil || len(list) != 1 || list[0].DailyCap != 20 || !list[0].Active {
		t.Fatalf("rules round trip failed: %+v %v", list, err)
	}
	if err := s.UpsertPricingRule(pricing.Rule{ID: "night", Name: "夜间", Scope: "time", Match: "22:00-06:00",
		HourlyPrice: 4, DailyCap: 20, Priority: 4, Active: false}); err != nil {
		t.Fatal(err)
	}
	list, _ = s.PricingRules()
	if list[0].HourlyPrice != 4 || list[0].Active {
		t.Fatalf("update failed: %+v", list[0])
	}
}
