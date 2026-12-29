package db

import (
	"path/filepath"
	"testing"
)

func TestOpenStore(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "test.db"), "",
		`CREATE TABLE IF NOT EXISTS items (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`,
		map[string]map[string]string{"items": {"note": "TEXT NOT NULL DEFAULT ''"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Mode() != "sqlite" || s.Driver() != "sqlite" {
		t.Fatalf("driver = %s", s.Driver())
	}
	if _, err := s.DB().Exec(`INSERT INTO items (id, name) VALUES (1, 'a')`); err != nil {
		t.Fatal(err)
	}
	var note string
	if err := s.DB().QueryRow(`SELECT note FROM items WHERE id = 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if note != "" {
		t.Fatalf("note = %q", note)
	}
}
