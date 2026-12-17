package store

import (
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "portald.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAlertDedupSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portald.db")
	s, err := Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.MarkAlertDispatched("A01", "AL-1")
	if err != nil || !first {
		t.Fatalf("first dispatch = %v, %v", first, err)
	}
	second, err := s.MarkAlertDispatched("A01", "AL-1")
	if err != nil || second {
		t.Fatalf("duplicate dispatch = %v, %v", second, err)
	}
	if other, _ := s.MarkAlertDispatched("A02", "AL-1"); !other {
		t.Fatal("same alert on another seat must dispatch")
	}
	_ = s.Close()
	s, err = Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if again, _ := s.MarkAlertDispatched("A01", "AL-1"); again {
		t.Fatal("alert was re-dispatched after store reopen")
	}
}

func TestCommandStatsCategories(t *testing.T) {
	s := testStore(t)
	if _, err := s.CreateCommand("A01", "billing_alert", `{"message":"low"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCommand("A02", "lock", `{}`); err != nil {
		t.Fatal(err)
	}
	list, err := s.Commands("")
	if err != nil || len(list) != 2 {
		t.Fatalf("commands: %+v %v", list, err)
	}
	if err := s.CompleteCommand(list[0]["id"].(string), "acked", false); err != nil {
		t.Fatal(err)
	}
	stats, err := s.CommandStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats["total"] != 2 || stats["failed"] != 1 {
		t.Fatalf("unexpected counts: %+v", stats)
	}
	actions := stats["by_action"].(map[string]int)
	if actions["billing_alert"] != 1 || actions["lock"] != 1 {
		t.Fatalf("unexpected action counts: %+v", actions)
	}
	failures := stats["recent_failures"].([]map[string]any)
	if len(failures) != 1 || failures[0]["result"] != "acked" {
		t.Fatalf("unexpected failure list: %+v", failures)
	}
}
