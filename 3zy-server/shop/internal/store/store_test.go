package store

import (
	"path/filepath"
	"testing"
)

func TestRechargeReturnsReferenceAndBalancePayment(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "shop.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := s.Recharge("u1", 30, "cashier")
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := m["reference"].(string)
	if ref == "" || m["balance"].(float64) != 30 {
		t.Fatalf("recharge result: %+v", m)
	}
	if err := s.UpsertProduct("p1", "可乐", 5, 3); err != nil {
		t.Fatal(err)
	}
	order, err := s.Order("p1", "A01", 2, "u1", "balance")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayOrder(order["id"].(string), "balance", "TX-1", "u1"); err != nil {
		t.Fatal(err)
	}
	other, err := s.PayOrder(order["id"].(string), "balance", "TX-1", "u1")
	if err != nil || other["status"] != "paid" {
		t.Fatalf("duplicate payment should be idempotent: %+v %v", other, err)
	}
	after, err := s.Member("u1")
	if err != nil || after["balance"].(float64) != 20 {
		t.Fatalf("balance payment did not charge member: %+v %v", after, err)
	}
}
