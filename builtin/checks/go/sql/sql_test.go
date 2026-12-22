// Package sql_test checks the guidance for database/sql, with SQLite.
package sql_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func open(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func conn(t *testing.T, db *sql.DB) *sql.Conn {
	t.Helper()
	c, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestMemoryDatabasePerConnection(t *testing.T) {
	db := open(t, ":memory:")
	exec(t, db, "CREATE TABLE t (n INTEGER)")
	held := conn(t, db) // takes the connection that has the table
	var n int
	if err := db.QueryRow("SELECT count(*) FROM t").Scan(&n); err == nil || !strings.Contains(err.Error(), "no such table") {
		t.Errorf("second connection: %v", err)
	}
	if err := held.QueryRowContext(t.Context(), "SELECT count(*) FROM t").Scan(&n); err != nil {
		t.Error(err)
	}
	one := open(t, ":memory:")
	one.SetMaxOpenConns(1)
	exec(t, one, "CREATE TABLE t (n INTEGER)")
	if err := one.QueryRow("SELECT count(*) FROM t").Scan(&n); err != nil {
		t.Error(err)
	}
}

func TestPragmaIsPerConnection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	count := func(db *sql.DB) (on int) {
		for range 3 {
			var v int
			if err := conn(t, db).QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&v); err != nil {
				t.Fatal(err)
			}
			on += v
		}
		return on
	}
	db := open(t, path)
	exec(t, db, "PRAGMA foreign_keys = ON")
	if on := count(db); on != 1 {
		t.Errorf("Exec set it on %d of 3 connections", on)
	}
	if on := count(open(t, path+"?_pragma=foreign_keys(1)")); on != 3 {
		t.Errorf("the DSN set it on %d of 3 connections", on)
	}
}

func TestOneConnectionDeadlocks(t *testing.T) {
	db := open(t, ":memory:")
	db.SetMaxOpenConns(1)
	exec(t, db, "CREATE TABLE t (n INTEGER); INSERT INTO t VALUES (1), (2)")
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	rows, err := db.Query("SELECT n FROM t")
	if err != nil {
		t.Fatal(err)
	}
	rows.Next()
	if _, err := db.ExecContext(ctx, "UPDATE t SET n = n + 1"); err != context.DeadlineExceeded {
		t.Errorf("Exec inside rows: %v", err)
	}
	rows.Close()

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := db.ExecContext(ctx, "UPDATE t SET n = n + 1"); err != context.DeadlineExceeded {
		t.Errorf("db.Exec inside a transaction: %v", err)
	}
	if _, err := tx.Exec("UPDATE t SET n = n + 1"); err != nil {
		t.Error(err)
	}
	if err := tx.Commit(); err != nil {
		t.Error(err)
	}
}

func TestDeferredTransactionIsBusyAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	const pragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db := open(t, path+pragmas)
	exec(t, db, "CREATE TABLE t (n INTEGER); INSERT INTO t VALUES (1)")
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow("SELECT n FROM t").Scan(&n); err != nil {
		t.Fatal(err)
	}
	exec(t, db, "UPDATE t SET n = 10") // another connection
	start := time.Now()
	_, err = tx.Exec("UPDATE t SET n = ?", n+1)
	if err == nil || !strings.Contains(err.Error(), "database is locked") || time.Since(start) > 2*time.Second {
		t.Errorf("write after read: %v after %v", err, time.Since(start))
	}
	tx.Rollback()

	db = open(t, path+pragmas+"&_txlock=immediate")
	if tx, err = db.Begin(); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow("SELECT n FROM t").Scan(&n); err != nil {
		t.Fatal(err)
	}
	other := make(chan error, 1)
	go func() { _, err := db.Exec("UPDATE t SET n = n + 1"); other <- err }()
	if _, err := tx.Exec("UPDATE t SET n = ?", n+1); err != nil {
		t.Error(err)
	}
	if err := tx.Commit(); err != nil {
		t.Error(err)
	}
	if err := <-other; err != nil {
		t.Error(err)
	}
	if err := db.QueryRow("SELECT n FROM t").Scan(&n); err != nil || n != 12 {
		t.Errorf("n = %d, %v", n, err)
	}
}
