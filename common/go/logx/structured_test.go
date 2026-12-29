package logx

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerStructuredFieldsAndLevel(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, "portal-ui", Info)
	l.Debug("ignored", map[string]any{"k": "v"})
	l.Info("started", map[string]any{"request_id": "req-1", "port": 22000})
	if strings.Contains(buf.String(), "ignored") {
		t.Fatal("debug message should be filtered")
	}
	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("invalid JSON log: %v (%q)", err, buf.String())
	}
	if entry["level"] != "info" || entry["msg"] != "started" || entry["module"] != "portal-ui" || entry["request_id"] != "req-1" {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	if entry["port"] != float64(22000) || entry["ts"] == "" {
		t.Fatalf("missing fields: %+v", entry)
	}
	l.SetLevel(Debug)
	l.Debug("now visible", nil)
	if !strings.Contains(buf.String(), "now visible") {
		t.Fatal("debug should appear after SetLevel")
	}
}

func TestParseLevel(t *testing.T) {
	cases := map[string]Level{
		"debug": Debug, "WARN": Warn, "warning": Warn, "error": Error, "unknown": Info,
	}
	for in, want := range cases {
		if got := ParseLevel(in); got != want {
			t.Fatalf("ParseLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRotateWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	w, err := NewRotateWriter(path, 120, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for i := 0; i < 12; i++ {
		if _, err := w.Write([]byte(strings.Repeat("x", 40) + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("expected rotated file .1: %v", err)
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("expected at most 2 history files, .3 exists: %v", err)
	}
}

func TestInitJSONHonorsEnvLevel(t *testing.T) {
	t.Setenv("NETBAR_LOG_LEVEL", "debug")
	dir := t.TempDir()
	logger, closer, err := InitJSON(dir, "access.jsonl", "idc", Info, 1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closer.Close(); Reset() }()
	logger.Debug("debug visible", nil)
	data, err := os.ReadFile(filepath.Join(dir, "access.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "debug visible") {
		t.Fatalf("expected debug log with NETBAR_LOG_LEVEL=debug, got %q", data)
	}
}
