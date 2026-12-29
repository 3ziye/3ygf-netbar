package store

import (
	"testing"
	"time"
)

func TestCashierOrdersDiscountCreditRefund(t *testing.T) {
	s := testStore(t)
	if _, err := s.UpsertMember("u1", "张三", "vip"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenShift("tester", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RechargeWithOptions("u1", 100, 20, "cash", "充值", "tester"); err != nil {
		t.Fatal(err)
	}
	// backdate the session so it has billable time
	sess0, err := s.CheckinWithRate("A01", "u1", 50, RuleSnapshot{Price: 5}, "vip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE sessions SET start_at=? WHERE machine_id=?`,
		time.Now().Add(-2*time.Hour).Format(time.RFC3339), "A01"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateDeposit("A01", "u1", 30, "cash", "押金", "tester"); err != nil {
		t.Fatal(err)
	}
	sess, order, depRef, err := s.CheckoutWithOptions(sess0.ID, CheckoutOptions{
		PaymentMethod: "cash", Discount: 2, Credit: 3, Memo: "测试", Operator: "tester",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if sess.Status != "ended" || depRef != 30 {
		t.Fatalf("session/deposit unexpected: %+v depRef=%v", sess, depRef)
	}
	// 2h * 5 = 10; discount 2 -> payable 8; credit 3 -> paid 5, partial
	if order["amount"].(float64) != 10 || order["payable"].(float64) != 8 ||
		order["paid"].(float64) != 5 || order["credit"].(float64) != 3 || order["status"] != "partial" {
		t.Fatalf("order math unexpected: %+v", order)
	}
	oid := order["id"].(string)
	settled, err := s.SettleOrder(oid, 3, "wechat", "tester")
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if settled["order"].(map[string]any)["credit"].(float64) != 0 || settled["order"].(map[string]any)["status"] != "paid" {
		t.Fatalf("settle result: %+v", settled)
	}
	refunded, err := s.RefundOrder(oid, 2, "test", "cash", "tester")
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	after := refunded["order"].(map[string]any)
	if after["refunded_amount"].(float64) != 2 || after["status"] != "partially_refunded" {
		t.Fatalf("refund result: %+v", after)
	}
	// recharge refund deducts wallet
	orders, err := s.Orders("recharge", "", "", "", "", "")
	if err != nil || len(orders) != 1 {
		t.Fatalf("recharge orders: %+v %v", orders, err)
	}
	rid := orders[0]["id"].(string)
	if _, err := s.RefundOrder(rid, 20, "充值退款", "cash", "tester"); err != nil {
		t.Fatalf("recharge refund: %v", err)
	}
	m, err := s.Member("u1")
	if err != nil {
		t.Fatal(err)
	}
	// started 120, refund recharge -20 = 100
	if m["balance"].(float64) != 100 {
		t.Fatalf("balance after refund = %v, want 100", m["balance"])
	}
	ledger, err := s.MemberLedger("u1")
	if err != nil || len(ledger) < 3 {
		t.Fatalf("ledger: %+v %v", ledger, err)
	}
	// shift close summary
	cur, err := s.CurrentShift()
	if err != nil || cur == nil {
		t.Fatalf("current shift: %+v %v", cur, err)
	}
	closed, err := s.CloseShift(cur["id"].(string), 190, "ok", "tester")
	if err != nil {
		t.Fatalf("close shift: %v", err)
	}
	sm := closed["shift"].(map[string]any)["summary"].(map[string]any)
	// opening 100 + cash recharge 100 + checkout base cash 5 - checkout refund 2 - recharge refund 20 = 183
	// (wechat credit settlement 3 is not cash; deposits cancel out)
	if sm["cash_expected"].(float64) != 183 {
		t.Fatalf("cash_expected = %v, want 183 (%+v)", sm["cash_expected"], sm)
	}
	if sm["cash_diff"].(float64) != 7 {
		t.Fatalf("cash_diff = %v, want 7", sm["cash_diff"])
	}
	if sm["discount_total"].(float64) != 2 || sm["refunds_total"].(float64) != 22 {
		t.Fatalf("summary totals unexpected: %+v", sm)
	}
	rep, err := s.DailyReport(time.Now().Format("2006-01-02"))
	if err != nil || rep["summary"] == nil {
		t.Fatalf("daily report: %+v %v", rep, err)
	}
	// partial deposit refund keeps it open until fully refunded
	d, err := s.CreateDeposit("B01", "", 50, "cash", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	did := d["id"].(string)
	if _, err := s.RefundDeposit(did, 20, "tester", "部分"); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Deposits("open", "B01")
	if len(list) != 1 || list[0]["remaining"].(float64) != 30 {
		t.Fatalf("partial deposit unexpected: %+v", list)
	}
	if _, err := s.RefundDeposit(did, 30, "tester", "退完"); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Deposits("open", "B01")
	if len(list) != 0 {
		t.Fatalf("deposit should be closed after full refund: %+v", list)
	}
}
