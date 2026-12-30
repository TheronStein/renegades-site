// internal/store/store_test.go
// System: renegades-site
// Tests for the store package: migrations, pragmas, refusing newer schemas, atomic rebuilds.
package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var v1 = []Migration{{Name: "notes", SQL: `CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL);`}}

var v2 = append(append([]Migration(nil), v1...), Migration{
	Name: "note tags",
	SQL: `CREATE TABLE tags (note_id INTEGER NOT NULL REFERENCES notes(id), tag TEXT NOT NULL);
CREATE INDEX tags_tag ON tags(tag);`,
})

func version(t *testing.T, db *sql.DB) int {
	t.Helper()
	v, err := Version(db)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMigrateAddsStepsAndKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	db, err := Open(path, v1)
	if err != nil {
		t.Fatal(err)
	}
	if got := version(t, db); got != 1 {
		t.Fatalf("user_version = %d, want 1", got)
	}
	if _, err := db.Exec(`INSERT INTO notes (body) VALUES ('kept')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// Reopening with the same list runs nothing; with one more step runs only that step.
	db, err = Open(path, v2)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := version(t, db); got != 2 {
		t.Fatalf("user_version = %d, want 2", got)
	}
	var body string
	if err := db.QueryRow(`SELECT body FROM notes`).Scan(&body); err != nil || body != "kept" {
		t.Fatalf("data after migration: %q, %v", body, err)
	}
}

func TestPragmas(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "x.db"), v2)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var mode string
	var fk int
	db.QueryRow("PRAGMA journal_mode").Scan(&mode)
	db.QueryRow("PRAGMA foreign_keys").Scan(&fk)
	if mode != "wal" || fk != 1 {
		t.Fatalf("journal_mode=%q foreign_keys=%d, want wal and 1", mode, fk)
	}
	if _, err := db.Exec(`INSERT INTO tags (note_id, tag) VALUES (99, 'x')`); err == nil {
		t.Fatal("foreign key not enforced")
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	bad := append(append([]Migration(nil), v1...), Migration{Name: "broken", SQL: `CREATE TABLE ok (x); NOT SQL;`})
	path := filepath.Join(t.TempDir(), "x.db")
	if _, err := Open(path, bad); err == nil || !strings.Contains(err.Error(), "migration 2 (broken)") {
		t.Fatalf("err = %v, want migration 2 (broken)", err)
	}
	db, err := Open(path, v1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := version(t, db); got != 1 {
		t.Fatalf("user_version = %d, want 1 after failed step", got)
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'ok'`).Scan(&n)
	if n != 0 {
		t.Fatal("half-applied migration left table behind")
	}
}

func TestRefusesNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	db, err := Open(path, v2)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path, v1); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("err = %v, want newer-schema refusal", err)
	}
}

func TestRebuildReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "content.db")
	fill := func(body string) func(*sql.DB) error {
		return func(db *sql.DB) error {
			_, err := db.Exec(`INSERT INTO notes (body) VALUES (?)`, body)
			return err
		}
	}
	if err := Rebuild(path, v1, fill("first")); err != nil {
		t.Fatal(err)
	}
	// A failed fill keeps the old database and leaves no temp files.
	boom := errors.New("boom")
	if err := Rebuild(path, v1, func(*sql.DB) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if err := Rebuild(path, v1, fill("second")); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("dir holds %v, want only content.db", names)
	}
	db, err := Open(path, v1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var bodies []string
	rows, _ := db.Query(`SELECT body FROM notes`)
	for rows.Next() {
		var b string
		rows.Scan(&b)
		bodies = append(bodies, b)
	}
	if strings.Join(bodies, ",") != "second" {
		t.Fatalf("rows = %v, want only the second build", bodies)
	}
}
