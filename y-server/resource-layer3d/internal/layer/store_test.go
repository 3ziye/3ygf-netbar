package layer

import (
	"path/filepath"
	"testing"
)

// openTestStore creates a fresh SQLite store backed by a temp file.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "state.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestProgressUpsertAndRead verifies the shared db.Upsert reproduces the
// original save/overwrite behaviour (single primary key game_id).
func TestProgressUpsertAndRead(t *testing.T) {
	s := openTestStore(t)
	p := Progress{
		GameID: "g1", ServerID: "idc-1", GameCode: "CODE", GameName: "Demo",
		Version: "v1", Hash: "h1", Status: "syncing",
		BytesDone: 10, BytesTotal: 100, Percent: 10,
		Source: "idc", ChunkDone: 1, ChunkTotal: 10, InstallDir: "D:/games/demo",
	}
	if err := s.SaveProgress(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetProgress("g1")
	if err != nil {
		t.Fatal(err)
	}
	if got.GameCode != "CODE" || got.Status != "syncing" || got.Percent != 10 || got.InstallDir != "D:/games/demo" {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
	if got.UpdatedAt == "" {
		t.Fatal("SaveProgress should default UpdatedAt")
	}

	// Overwrite the same primary key; all columns must be refreshed.
	p.Status = "done"
	p.Percent = 100
	p.BytesDone = 100
	p.InstallDir = "D:/games/demo2"
	if err := s.SaveProgress(p); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetProgress("g1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "done" || got.Percent != 100 || got.BytesDone != 100 || got.InstallDir != "D:/games/demo2" {
		t.Fatalf("upsert did not overwrite: %+v", got)
	}
	all, err := s.ProgressAll()
	if err != nil || len(all) != 1 {
		t.Fatalf("ProgressAll: %v, %d rows", err, len(all))
	}
}

// TestResetFailed verifies failed progress rows return to pending with the error
// cleared, either for one game or for all games.
func TestResetFailed(t *testing.T) {
	s := openTestStore(t)
	old := "2000-01-01T00:00:00Z"
	for _, p := range []Progress{
		{GameID: "g1", Status: "failed", Error: "boom1", UpdatedAt: old},
		{GameID: "g2", Status: "failed", Error: "boom2", UpdatedAt: old},
		{GameID: "g3", Status: "done", UpdatedAt: old},
	} {
		if err := s.SaveProgress(p); err != nil {
			t.Fatal(err)
		}
	}

	if n, err := s.ResetFailed("g1"); err != nil || n != 1 {
		t.Fatalf("reset g1 = %d, %v", n, err)
	}
	g1, err := s.GetProgress("g1")
	if err != nil || g1.Status != "pending" || g1.Error != "" || g1.UpdatedAt == old {
		t.Fatalf("g1 was not reset: %+v %v", g1, err)
	}
	if g2, _ := s.GetProgress("g2"); g2.Status != "failed" || g2.Error != "boom2" {
		t.Fatalf("other failed game must be untouched: %+v", g2)
	}
	if n, _ := s.ResetFailed("g3"); n != 0 {
		t.Fatalf("resetting a non-failed game must be a no-op: %d", n)
	}

	if n, err := s.ResetFailed(""); err != nil || n != 1 {
		t.Fatalf("reset all = %d, %v", n, err)
	}
	if g2, _ := s.GetProgress("g2"); g2.Status != "pending" || g2.Error != "" || g2.UpdatedAt == old {
		t.Fatalf("g2 was not reset by reset-all: %+v", g2)
	}
	if n, _ := s.ResetFailed(""); n != 0 {
		t.Fatalf("second reset-all must be a no-op: %d", n)
	}
}

// TestChunkAndInstalledState verifies the hand-written composite-key chunk
// upsert and the shared single-key installed upsert still behave as before.
func TestChunkAndInstalledState(t *testing.T) {
	s := openTestStore(t)
	if s.ChunkDone("g1", 3) {
		t.Fatal("fresh chunk must not be done")
	}
	if err := s.MarkChunk("g1", 3); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkChunk("g1", 3); err != nil { // idempotent
		t.Fatal(err)
	}
	if !s.ChunkDone("g1", 3) {
		t.Fatal("MarkChunk did not persist")
	}
	if s.DoneChunkCount("g1") != 1 {
		t.Fatalf("unexpected chunk count %d", s.DoneChunkCount("g1"))
	}
	if err := s.ClearChunks("g1"); err != nil {
		t.Fatal(err)
	}
	if s.ChunkDone("g1", 3) {
		t.Fatal("ClearChunks did not reset")
	}

	if s.Installed("g1", "h1") {
		t.Fatal("fresh game must not be installed")
	}
	if err := s.MarkInstalled("g1", "h1", "D:/games/demo"); err != nil {
		t.Fatal(err)
	}
	if !s.Installed("g1", "h1") {
		t.Fatal("MarkInstalled did not persist")
	}
	if s.Installed("g1", "h2") {
		t.Fatal("different hash must not match")
	}
	// Overwrite with a new version/hash via the shared Upsert.
	if err := s.MarkInstalled("g1", "h2", "D:/games/demo2"); err != nil {
		t.Fatal(err)
	}
	if s.Installed("g1", "h1") || !s.Installed("g1", "h2") {
		t.Fatal("MarkInstalled overwrite failed")
	}
}

// TestProgressPlatformRoundTrip verifies the platform column is persisted and refreshed on upsert.
func TestProgressPlatformRoundTrip(t *testing.T) {
	s := openTestStore(t)
	p := Progress{GameID: "g1", GameName: "扫雷", Platform: "windows", Status: "pending"}
	if err := s.SaveProgress(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetProgress("g1")
	if err != nil || got.Platform != "windows" {
		t.Fatalf("platform round-trip: %+v err=%v", got, err)
	}
	p.Platform = "linux"
	p.Status = "done"
	if err := s.SaveProgress(p); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetProgress("g1")
	if err != nil || got.Platform != "linux" || got.Status != "done" {
		t.Fatalf("platform upsert: %+v err=%v", got, err)
	}
	all, err := s.ProgressAll()
	if err != nil || len(all) != 1 || all[0].Platform != "linux" {
		t.Fatalf("ProgressAll platform: %+v err=%v", all, err)
	}
}
