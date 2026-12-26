package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDashboardConfigDefaultsAndOverrides(t *testing.T) {
	cfg, err := loadDashboardConfig([]string{"--portald=http://portal.test", "--interval=1500", "--games-all"}, "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Portald != "http://portal.test" || cfg.Interval != 1500 || !cfg.GamesAll || cfg.Clientmgr != dashboardDefaults.Clientmgr {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadDashboardConfigFileAndFlags(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, dashboardConfigName)
	if err := os.WriteFile(path, []byte(`{"portald":"https://portal.test","width":1300,"interval":1000}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadDashboardConfig([]string{"--config", path, "--width=1400"}, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Portald != "https://portal.test" || cfg.Width != 1400 || cfg.Interval != 1000 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadDashboardConfigRejectsInvalidValues(t *testing.T) {
	for _, args := range [][]string{{"--portald=file:///tmp"}, {"--view=9"}, {"--timeout=0"}, {"--config=missing.json"}} {
		if _, err := loadDashboardConfig(args, "", t.TempDir()); err == nil {
			t.Fatalf("expected error for args %v", args)
		}
	}
}

func TestFindDashboardConfigSearchesAppImageDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, dashboardConfigName)
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	found, err := findDashboardConfig("", "", "", filepath.Join(dir, "portal-ui.AppImage"))
	if err != nil || found != path {
		t.Fatalf("AppImage config = %q, %v; want %q", found, err, path)
	}
}
