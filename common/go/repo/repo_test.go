package repo

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"netbar-common/db"
)

func newTestRepo(t *testing.T) *Repo {
	t.Helper()
	st, err := db.OpenStore(filepath.Join(t.TempDir(), "repo.db"), "", `
CREATE TABLE items (
  id VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  name VARCHAR(64) NOT NULL,
  qty INT NOT NULL DEFAULT 0
);`, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st)
}

func TestUpsertInsertIgnoreAndCount(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	cols := []string{"id", "machine_id", "name", "qty"}
	vals := []any{"i1", "A01", "alpha", 1}
	if err := Upsert(ctx, r.DB(), r.Driver(), "items", "id", cols, vals, []string{"name", "qty"}); err != nil {
		t.Fatal(err)
	}
	// 再次写入：更新 name/qty，不新增行
	if err := Upsert(ctx, r.DB(), r.Driver(), "items", "id", cols, []any{"i1", "A01", "beta", 5}, []string{"name", "qty"}); err != nil {
		t.Fatal(err)
	}
	if n, err := Count(ctx, r.DB(), "items", ""); err != nil || n != 1 {
		t.Fatalf("count = %d err=%v", n, err)
	}
	var name string
	var qty int
	if err := r.DB().QueryRow(`SELECT name, qty FROM items WHERE id=?`, "i1").Scan(&name, &qty); err != nil || name != "beta" || qty != 5 {
		t.Fatalf("row = %q/%d err=%v", name, qty, err)
	}
	// InsertIgnore：首次 true，重复 false
	ok, err := InsertIgnore(ctx, r.DB(), r.Driver(), "items", "id", cols, []any{"i2", "A01", "gamma", 2})
	if err != nil || !ok {
		t.Fatalf("first InsertIgnore = %v, %v", ok, err)
	}
	ok, err = InsertIgnore(ctx, r.DB(), r.Driver(), "items", "id", cols, []any{"i2", "A01", "gamma", 2})
	if err != nil || ok {
		t.Fatalf("duplicate InsertIgnore = %v, %v", ok, err)
	}
	// 复合唯一键
	if _, err := r.DB().Exec(`CREATE TABLE seen (machine_id VARCHAR(64), alert_id VARCHAR(64), PRIMARY KEY(machine_id, alert_id))`); err != nil {
		t.Fatal(err)
	}
	scols := []string{"machine_id", "alert_id"}
	if ok, err := InsertIgnore(ctx, r.DB(), r.Driver(), "seen", "machine_id,alert_id", scols, []any{"A01", "x"}); err != nil || !ok {
		t.Fatalf("seen first = %v, %v", ok, err)
	}
	if ok, _ := InsertIgnore(ctx, r.DB(), r.Driver(), "seen", "machine_id,alert_id", scols, []any{"A01", "x"}); ok {
		t.Fatal("seen duplicate should be ignored")
	}
}

func TestUpdateDeleteAndUpsertValidation(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	cols := []string{"id", "machine_id", "name", "qty"}
	if _, err := Insert(ctx, r.DB(), "items", cols, []any{"i1", "A01", "alpha", 1}); err != nil {
		t.Fatal(err)
	}
	if n, err := Update(ctx, r.DB(), "items", []string{"name", "qty"}, "id=?", "renamed", 9, "i1"); err != nil || n != 1 {
		t.Fatalf("update = %d err=%v", n, err)
	}
	if n, err := Delete(ctx, r.DB(), "items", "id=?", "i1"); err != nil || n != 1 {
		t.Fatalf("delete = %d err=%v", n, err)
	}
	if err := Upsert(ctx, r.DB(), r.Driver(), "items", "id", cols, []any{"i1", "A01", "x", 1}, []string{"missing"}); err == nil {
		t.Fatal("expected validation error for updateCols not in cols")
	}
	if _, err := Delete(ctx, r.DB(), "items", ""); err == nil {
		t.Fatal("expected error for empty where")
	}
}

func TestWithTxCommitAndRollback(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	cols := []string{"id", "machine_id", "name", "qty"}
	errBoom := errors.New("boom")
	err := r.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := Insert(ctx, tx, "items", cols, []any{"i1", "A01", "alpha", 1}); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("expected rollback error, got %v", err)
	}
	if n, _ := Count(ctx, r.DB(), "items", ""); n != 0 {
		t.Fatalf("rollback failed, count = %d", n)
	}
	if err := r.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := Insert(ctx, tx, "items", cols, []any{"i2", "A01", "beta", 2})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, _ := Count(ctx, r.DB(), "items", "machine_id=?", "A01"); n != 1 {
		t.Fatalf("commit failed, count = %d", n)
	}
	// panic 也必须回滚
	func() {
		defer func() { _ = recover() }()
		_ = r.WithTx(ctx, func(tx *sql.Tx) error {
			_, _ = Insert(ctx, tx, "items", cols, []any{"i3", "A01", "gamma", 3})
			panic("boom")
		})
	}()
	if n, _ := Count(ctx, r.DB(), "items", ""); n != 1 {
		t.Fatalf("panic rollback failed, count = %d", n)
	}
}
