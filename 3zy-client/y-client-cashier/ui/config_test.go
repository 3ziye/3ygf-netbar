package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveBasePriority(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, uiConfigName), []byte(`{"base":"http://config.test:19300"}`), 0600); err != nil {
		t.Fatal(err)
	}

	getenv := func(string) string { return "http://env.test:19300" }
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "argument overrides environment and file", args: []string{"--base=http://arg.test:19300"}, want: "http://arg.test:19300"},
		{name: "environment overrides file", want: "http://env.test:19300"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveBase(test.args, getenv, "", dir)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("resolveBase() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestResolveBaseReadsExecutableConfigAndDefaults(t *testing.T) {
	dir := t.TempDir()
	exeDir := filepath.Join(dir, "install")
	if err := os.Mkdir(exeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exeDir, uiConfigName), []byte(`{"base":"https://cashier.example.test"}`), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := resolveBase(nil, func(string) string { return "" }, filepath.Join(exeDir, "cashier.exe"), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://cashier.example.test" {
		t.Fatalf("resolveBase() = %q", got)
	}

	got, err = resolveBase(nil, func(string) string { return "" }, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != defaultCashierBase {
		t.Fatalf("resolveBase() = %q, want %q", got, defaultCashierBase)
	}
}

func TestResolveBaseReadsMacOSBundleConfig(t *testing.T) {
	dir := t.TempDir()
	contents := filepath.Join(dir, "Cashier.app", "Contents")
	macOS := filepath.Join(contents, "MacOS")
	if err := os.MkdirAll(macOS, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contents, uiConfigName), []byte(`{"base":"https://cashier.example.test"}`), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := resolveBase(nil, func(string) string { return "" }, filepath.Join(macOS, "cashier"), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://cashier.example.test" {
		t.Fatalf("resolveBase() = %q", got)
	}
}

func TestResolveBaseRejectsInvalidURLsAndExplicitMissingConfig(t *testing.T) {
	for _, base := range []string{"file:///tmp/cashier", "http://user:pass@localhost:19300", "not a URL"} {
		t.Run(base, func(t *testing.T) {
			if _, err := resolveBase([]string{"--base=" + base}, func(string) string { return "" }, "", t.TempDir()); err == nil {
				t.Fatal("resolveBase() unexpectedly accepted an invalid URL")
			}
		})
	}

	if _, err := resolveBase([]string{"--config=missing.json"}, func(string) string { return "" }, "", t.TempDir()); err == nil {
		t.Fatal("resolveBase() unexpectedly accepted a missing explicit config")
	}
}

func TestResolveBaseReadsAppImageSiblingConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, uiConfigName)
	if err := os.WriteFile(path, []byte(`{"base":"https://cashier.example.test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	getenv := func(key string) string {
		if key == "APPIMAGE" {
			return filepath.Join(dir, "cashier.AppImage")
		}
		return ""
	}
	got, err := resolveBase(nil, getenv, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://cashier.example.test" {
		t.Fatalf("resolveBase() = %q", got)
	}
}
