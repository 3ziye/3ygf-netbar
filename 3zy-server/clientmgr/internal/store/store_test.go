package store

import (
	"path/filepath"
	"testing"
)

func TestCommandStats(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "clientmgr.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateCommand("CMD-1", "A01", "lock", `{}`); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteCommand("CMD-1", "timeout", false); err != nil {
		t.Fatal(err)
	}
	stats, err := s.CommandStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats["total"] != 1 || stats["failed"] != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if stats["by_action"].(map[string]int)["lock"] != 1 {
		t.Fatalf("unexpected actions: %+v", stats["by_action"])
	}
}
