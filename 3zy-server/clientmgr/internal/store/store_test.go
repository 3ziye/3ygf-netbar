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

func TestHeartbeatRecordsVersion(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "clientmgr.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Heartbeat("PC-01", "10.0.0.5", "1.1.0"); err != nil {
		t.Fatal(err)
	}
	list, err := s.Machines()
	if err != nil || len(list) != 1 {
		t.Fatalf("unexpected machines: %v %v", list, err)
	}
	m := list[0]
	if m["ip"] != "10.0.0.5" || m["version"] != "1.1.0" || m["status"] != "online" {
		t.Fatalf("unexpected machine: %+v", m)
	}
	// An empty ip/version heartbeat keeps the stored values.
	if err := s.Heartbeat("PC-01", "", ""); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Machines()
	if list[0]["ip"] != "10.0.0.5" || list[0]["version"] != "1.1.0" {
		t.Fatalf("empty heartbeat overwrote fields: %+v", list[0])
	}
}
