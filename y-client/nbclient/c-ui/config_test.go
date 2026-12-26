package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadClientConfigDefaultsAndFlagOverrides(t *testing.T) {
	cfg, err := loadClientConfig([]string{"--base=http://127.0.0.1:19101", "--debug"}, func(string) string { return "" }, "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Base != "http://127.0.0.1:19101" || cfg.Portal != defaultPortalURL || !cfg.Debug {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadClientConfigFileAndFlagPrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, clientConfigName)
	if err := os.WriteFile(path, []byte(`{"base":"http://c-guardian.test","portal":"https://portal.test","width":900}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadClientConfig([]string{"--config", path, "--width=1000"}, func(string) string { return "" }, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Base != "http://c-guardian.test" || cfg.Portal != "https://portal.test" || cfg.Width != 1000 || cfg.Height != 760 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadClientConfigRejectsInvalidURLsAndMissingExplicitConfig(t *testing.T) {
	for _, args := range [][]string{{"--base=file:///tmp/invalid"}, {"--config", "missing.json"}} {
		if _, err := loadClientConfig(args, func(string) string { return "" }, "", t.TempDir()); err == nil {
			t.Fatalf("expected error for args %v", args)
		}
	}
}

func TestFindClientConfigSearchesMacBundleAndDevelopmentDirectories(t *testing.T) {
	root := t.TempDir()
	appContents := filepath.Join(root, "App.app", "Contents")
	macOS := filepath.Join(appContents, "MacOS")
	if err := os.MkdirAll(macOS, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(appContents, clientConfigName)
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	found, err := findClientConfig("", filepath.Join(macOS, "client-ui"), "", "")
	if err != nil || found != path {
		t.Fatalf("bundle config = %q, %v; want %q", found, err, path)
	}
	found, err = findClientConfig("", "", filepath.Dir(root), "")
	if err != nil || found != "" {
		t.Fatalf("empty development config = %q, %v; want no config", found, err)
	}
}

func TestFindClientConfigSearchesAppImageDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, clientConfigName)
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	found, err := findClientConfig("", "", "", filepath.Join(dir, "client.AppImage"))
	if err != nil || found != path {
		t.Fatalf("AppImage config = %q, %v; want %q", found, err, path)
	}
}
