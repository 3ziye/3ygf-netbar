package logx

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitFile(t *testing.T) {
	dir := t.TempDir()
	closer, err := InitFile(dir, "app.log", false)
	if err != nil {
		t.Fatal(err)
	}
	log.Print("hello logx")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	Reset()
	data, err := os.ReadFile(filepath.Join(dir, "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "hello logx") {
		t.Fatalf("log content = %q", string(data))
	}
}
