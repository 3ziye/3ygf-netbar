package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func seedDB(t *testing.T, path string) {
	t.Helper()
	s, err := OpenStore(path, "", `CREATE TABLE IF NOT EXISTS items (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, n := range []string{"a", "b", "c"} {
		if _, err := s.DB().Exec(`INSERT INTO items (name) VALUES (?)`, n); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBackupSQLiteTo(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.db")
	seedDB(t, src)

	s, _, err := Open(src, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	dest := filepath.Join(dir, "out", "snap.db")
	if err := BackupSQLiteTo(context.Background(), s, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("临时文件未清理: %v", err)
	}
	if err := BackupSQLiteTo(context.Background(), s, dest); err != nil {
		t.Fatalf("覆盖已有备份失败: %v", err)
	}

	bk, _, err := Open(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer bk.Close()
	var n int
	if err := bk.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("备份行数 = %d, want 3", n)
	}
	if err := BackupSQLiteTo(context.Background(), nil, dest); err == nil {
		t.Fatal("nil 连接应报错")
	}
}

func TestBackupSchedulerRunOnceAndPrune(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "portal.db")
	seedDB(t, src)
	out := filepath.Join(dir, "backups")

	sch, err := NewBackupScheduler(BackupOptions{DBPath: src, OutDir: out, Keep: 2})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	seq := 0
	sch.nowFn = func() time.Time { seq++; return base.Add(time.Duration(seq) * time.Minute) }

	var last string
	for i := 0; i < 4; i++ {
		p, err := sch.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("RunOnce %d: %v", i, err)
		}
		last = p
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("保留份数 = %d, want 2", len(entries))
	}
	// 按文件名倒序，最早两份被清理，最新一份为最后一轮生成的文件。
	if _, err := os.Stat(last); err != nil {
		t.Fatalf("最新备份被误删: %v", err)
	}
	wantOld := filepath.Join(out, "portal-20260102-030605.db")
	if _, err := os.Stat(wantOld); !os.IsNotExist(err) {
		t.Fatalf("旧备份未清理: %v", err)
	}
	if _, err := NewBackupScheduler(BackupOptions{}); err == nil {
		t.Fatal("缺少路径应报错")
	}
}

func TestBackupSchedulerStart(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "shopd.db")
	seedDB(t, src)
	out := filepath.Join(dir, "backups")
	sch, err := NewBackupScheduler(BackupOptions{DBPath: src, OutDir: out, Every: 20 * time.Millisecond, Keep: 3})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sch.Start(ctx); close(done) }()
	full := func() int {
		entries, _ := os.ReadDir(out)
		n := 0
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".db") {
				n++
			}
		}
		return n
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if full() >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("定时备份未生成足够快照")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Start 未在 ctx 取消后退出")
	}
	if n := full(); n == 0 || n > 3 {
		t.Fatalf("保留份数 = %d, want 1..3", n)
	}
	sch2, err := NewBackupScheduler(BackupOptions{DBPath: filepath.Join(dir, "missing.db"), OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sch2.RunOnce(context.Background()); err == nil {
		t.Fatal("源库不存在应报错")
	}
}
