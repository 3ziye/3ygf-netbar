package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type testConfig struct {
	Addr    string   `json:"addr"`
	Debug   bool     `json:"debug"`
	Port    int      `json:"port"`
	Poll    Duration `json:"poll"`
	Timeout Duration `json:"timeout"`
}

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "app.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadOverridesDefaultsOnlyForPresentKeys(t *testing.T) {
	cfg := testConfig{Addr: "default", Debug: true, Port: 1, Poll: Duration(time.Hour)}
	err := Load(writeTempConfig(t, `{"addr":"from-file","port":22001,"poll":"2s","timeout":30}`), "unused.json", &cfg)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "from-file" || cfg.Port != 22001 {
		t.Fatalf("file values not applied: %+v", cfg)
	}
	if !cfg.Debug {
		t.Fatal("absent key must keep its default")
	}
	if time.Duration(cfg.Poll) != 2*time.Second || time.Duration(cfg.Timeout) != 30 {
		t.Fatalf("duration values not applied: poll=%v timeout=%v", time.Duration(cfg.Poll), time.Duration(cfg.Timeout))
	}
}

func TestLoadRejectsUnknownKeysAndBadJSON(t *testing.T) {
	cfg := testConfig{Addr: "default"}
	if err := Load(writeTempConfig(t, `{"addres":"typo"}`), "unused.json", &cfg); err == nil {
		t.Fatal("unknown key must fail")
	}
	if err := Load(writeTempConfig(t, `{"poll":"not-a-duration"}`), "unused.json", &cfg); err == nil {
		t.Fatal("bad duration must fail")
	}
	if err := Load(writeTempConfig(t, `not-json`), "unused.json", &cfg); err == nil {
		t.Fatal("malformed JSON must fail")
	}
	if cfg.Addr != "default" {
		t.Fatalf("failed loads must not change defaults: got %q", cfg.Addr)
	}
}

func TestLoadMissingAndExplicitPath(t *testing.T) {
	cfg := testConfig{Addr: "default"}
	if err := Load("", "definitely-not-present-netbar-test.json", &cfg); err != nil {
		t.Fatalf("missing default config must not fail: %v", err)
	}
	if err := Load(filepath.Join(t.TempDir(), "missing.json"), "unused.json", &cfg); err == nil {
		t.Fatal("explicit missing config must fail")
	}
}

func TestLoadFallsBackToWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cwd-test.json"), []byte(`{"addr":"from-cwd"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	cfg := testConfig{Addr: "default"}
	if err := Load("", "cwd-test.json", &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "from-cwd" {
		t.Fatalf("cwd config not loaded: %q", cfg.Addr)
	}
}
