package ultra

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestRuntimeBackupRestore(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite3", filepath.Join(dir, "primary.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	first, second := t.TempDir(), t.TempDir()
	if err := transfer(db, "load", first, "missing"); err != nil {
		t.Fatal(err)
	}
	work, _ := sql.Open("sqlite3", filepath.Join(first, "vpn-ui.db"))
	if _, err := work.Exec("create table a (k text); insert into a values ('first')"); err != nil {
		t.Fatal(err)
	}
	if err := transfer(db, "save", first, "missing"); err != nil {
		t.Fatal(err)
	}
	if err := transfer(db, "load", second, "missing"); err != nil {
		t.Fatal(err)
	}
	fresh, _ := sql.Open("sqlite3", filepath.Join(second, "vpn-ui.db"))
	defer fresh.Close()
	var row string
	if err := fresh.QueryRow("select k from a").Scan(&row); err != nil || row != "first" {
		t.Fatalf("restore %q %v", row, err)
	}
	work.Exec("update a set k='second'")
	work.Close()
	if err := transfer(db, "save", first, "missing"); err != nil {
		t.Fatal(err)
	}
	fresh.Exec("update a set k='stale'")
	if err := transfer(db, "save", second, "missing"); err == nil {
		t.Fatal("stale worker replaced state")
	}
}
