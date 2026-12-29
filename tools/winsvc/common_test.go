package main

import "testing"

func TestBuildServiceArgs(t *testing.T) {
	got := buildServiceArgs("NetBarPortal", `C:\Program Files\netbar\portal-ui.exe`, []string{"-config", `C:\netbar\portal-ui.json`})
	want := []string{"run", "NetBarPortal", `C:\Program Files\netbar\portal-ui.exe`, "-config", `C:\netbar\portal-ui.json`}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("args[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestStateName(t *testing.T) {
	if stateName(4) != "running" || stateName(1) != "stopped" || stateName(99) != "unknown(99)" {
		t.Fatal("unexpected state names")
	}
}
