package config

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// withFlags swaps the global flag set for the duration of a test; Load operates
// on flag.CommandLine, so each test needs an isolated one.
func withFlags(t *testing.T) *flag.FlagSet {
	t.Helper()
	old := flag.CommandLine
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	flag.CommandLine = fs
	t.Cleanup(func() { flag.CommandLine = old })
	return fs
}

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "app.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadAppliesValuesAndSkipsExplicitFlags(t *testing.T) {
	fs := withFlags(t)
	addr := fs.String("addr", "default", "")
	debug := fs.Bool("debug", false, "")
	port := fs.Int("port", 0, "")
	if err := fs.Parse([]string{"-addr=cli"}); err != nil {
		t.Fatal(err)
	}

	Load(writeTempConfig(t, `{"addr":"from-file","debug":true,"port":9101,"unknown":"ignored"}`), "unused.json")

	if *addr != "cli" {
		t.Fatalf("explicit CLI flag was overridden: got %q", *addr)
	}
	if !*debug {
		t.Fatal("bool value from config was not applied")
	}
	if *port != 9101 {
		t.Fatalf("numeric value from config was not applied: got %d", *port)
	}
}

func TestLoadIgnoresMissingFileAndMalformedJSON(t *testing.T) {
	fs := withFlags(t)
	addr := fs.String("addr", "default", "")

	Load(filepath.Join(t.TempDir(), "missing.json"), "unused.json")
	if *addr != "default" {
		t.Fatalf("missing config changed a flag: got %q", *addr)
	}

	Load(writeTempConfig(t, `not-json`), "unused.json")
	if *addr != "default" {
		t.Fatalf("malformed config changed a flag: got %q", *addr)
	}
}

func TestLoadDefaultsToExecutableDirectory(t *testing.T) {
	withFlags(t)
	// defaultName that cannot exist next to the test binary; must be a no-op, not a panic.
	Load("", "definitely-not-present-netbar-test.json")
}
