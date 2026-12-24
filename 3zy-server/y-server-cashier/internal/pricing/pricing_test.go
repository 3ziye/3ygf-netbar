package pricing

import (
	"testing"
	"time"
)

func at(h, m int) time.Time {
	return time.Date(2026, 12, 17, h, m, 0, 0, time.UTC)
}

func TestSelectScopes(t *testing.T) {
	rules := []Rule{
		{ID: "night", Name: "夜间", Scope: "time", Match: "22:00-06:00", HourlyPrice: 3, Active: true},
		{ID: "vip", Name: "会员", Scope: "member", Match: "vip", HourlyPrice: 4, Active: true},
		{ID: "private", Name: "包房", Scope: "room", Match: "private", HourlyPrice: 8, Active: true},
	}
	tests := []struct {
		name  string
		in    Input
		want  string
		found bool
	}{
		{"night window", Input{MemberLevel: "normal", At: at(23, 30)}, "night", true},
		{"midnight wrap", Input{MemberLevel: "normal", At: at(2, 0)}, "night", true},
		{"window is half-open", Input{MemberLevel: "normal", At: at(6, 0)}, "", false},
		{"member tier", Input{MemberLevel: "VIP", RoomType: "hall", At: at(12, 0)}, "vip", true},
		{"room beats member", Input{MemberLevel: "vip", RoomType: "private", At: at(12, 0)}, "private", true},
		{"unknown tier", Input{MemberLevel: "guest", At: at(12, 0)}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Select(rules, tt.in)
			if ok != tt.found || (tt.found && got.ID != tt.want) {
				t.Fatalf("Select() = %q, %v; want %q, %v", got.ID, ok, tt.want, tt.found)
			}
		})
	}
}

func TestSelectPriorityAndActive(t *testing.T) {
	rules := []Rule{
		{ID: "low", Scope: "member", Match: "vip", HourlyPrice: 3, Priority: 1, Active: true},
		{ID: "high", Scope: "member", Match: "vip", HourlyPrice: 6, Priority: 9, Active: true},
		{ID: "off", Scope: "member", Match: "vip", HourlyPrice: 99, Priority: 99, Active: false},
	}
	got, ok := Select(rules, Input{MemberLevel: "vip", At: at(10, 0)})
	if !ok || got.ID != "high" || got.HourlyPrice != 6 {
		t.Fatalf("highest-priority active rule should win, got %+v %v", got, ok)
	}
}

func TestChargeCapAndRounding(t *testing.T) {
	tests := []struct {
		name    string
		seconds float64
		rule    Rule
		want    float64
	}{
		{"30 minutes", 1800, Rule{HourlyPrice: 5}, 2.5},
		{"90 seconds rounds to 0.13", 90, Rule{HourlyPrice: 5}, 0.13},
		{"daily cap", 7200, Rule{HourlyPrice: 5, DailyCap: 8}, 8},
		{"no negative", -60, Rule{HourlyPrice: 5}, 0},
		{"zero price", 3600, Rule{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Charge(tt.seconds, tt.rule); got != tt.want {
				t.Fatalf("Charge(%v) = %v, want %v", tt.seconds, got, tt.want)
			}
		})
	}
}

func TestMalformedWindowNeverMatches(t *testing.T) {
	if _, ok := Select([]Rule{{ID: "bad", Scope: "time", Match: "noon", HourlyPrice: 5, Active: true}},
		Input{At: at(12, 0)}); ok {
		t.Fatal("malformed time window must not match")
	}
}
