// internal/store/store.go
// System: renegades-site
// SQLite access shared by every database of the site: open with WAL and foreign keys, versioned migrations, atomic rebuilds.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go driver, registered as "sqlite"
)

// busyTimeoutMS is how long a connection waits for another writer's lock before failing.
const busyTimeoutMS = 5000

// Migration is one schema step. Migrations are applied in order; migration i
// brings the database to PRAGMA user_version i+1. Never edit or remove a
// migration that has shipped: append a new one. Authoritative databases
// (e.g. player stats) must only ever add to their schema; never drop data.
type Migration struct {
	Name string // short description, shown in errors
	SQL  string
}

// Open opens (creating if needed) the SQLite database at path with WAL
// journaling, foreign keys and a busy timeout on every connection, then
// applies any pending migrations.
func Open(path string, migrations []Migration) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	if err := Migrate(db, migrations); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: %s: %w", path, err)
	}
	return db, nil
}

// dsn applies the pragmas to each new connection (foreign_keys is per connection).
func dsn(path string) string {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMS))
	q.Add("_pragma", "synchronous(NORMAL)")
	return "file:" + path + "?" + q.Encode()
}

// Version returns the database's PRAGMA user_version.
func Version(db *sql.DB) (int, error) {
	var v int
	err := db.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}

// Migrate applies the migrations the database has not seen yet, each in its
// own transaction together with the user_version bump. A database newer than
// the code (user_version > len(migrations)) is refused rather than touched.
func Migrate(db *sql.DB, migrations []Migration) error {
	ctx := context.Background()
	// One connection, so the version read and every step see the same database state.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	var have int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&have); err != nil {
		return err
	}
	if have > len(migrations) {
		return fmt.Errorf("schema version %d is newer than this program knows (%d)", have, len(migrations))
	}
	for i := have; i < len(migrations); i++ {
		m := migrations[i]
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d (%s): %w", i+1, m.Name, err)
		}
		// PRAGMA takes no bound parameters; the value is an int we own.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d (%s): %w", i+1, m.Name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %d (%s): %w", i+1, m.Name, err)
		}
	}
	return nil
}

// Rebuild creates a fresh database at path from nothing: it builds into a
// temporary file in the same directory (migrations, then fill), and only if
// that succeeds renames it over path. Readers never see a half-built file and
// a failed build leaves the old one in place. Only for derived databases,
// such as the content index; authoritative data must use Open and Migrate.
func Rebuild(path string, migrations []Migration, fill func(*sql.DB) error) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".build-*")
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	tmp := f.Name()
	f.Close()
	defer func() {
		if err != nil {
			removeDB(tmp)
		}
	}()

	db, err := Open(tmp, migrations)
	if err != nil {
		return err
	}
	if err := fill(db); err != nil {
		db.Close()
		return err
	}
	// Fold the WAL into the main file so the rename moves the whole database.
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		db.Close()
		return fmt.Errorf("store: checkpoint %s: %w", tmp, err)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("store: close %s: %w", tmp, err)
	}
	// A WAL left by the old file would be replayed onto the new one.
	for _, side := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + side); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("store: %w", err)
		}
	}
	removeSidecars(tmp)
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return nil
}

func removeSidecars(path string) {
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
}

func removeDB(path string) {
	os.Remove(path)
	removeSidecars(path)
}
