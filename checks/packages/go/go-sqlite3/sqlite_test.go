// Package sqlite_test checks the guidance for github.com/mattn/go-sqlite3.
package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"
)

func open(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func file(t *testing.T) string { return "file:" + filepath.Join(t.TempDir(), "app.db") }

func pragma(t *testing.T, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, name string) (v string) {
	t.Helper()
	if err := q.QueryRowContext(context.Background(), "PRAGMA "+name).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// conns takes two connections from the pool at once.
func conns(t *testing.T, db *sql.DB) (a, b *sql.Conn) {
	t.Helper()
	for _, c := range []**sql.Conn{&a, &b} {
		var err error
		if *c, err = db.Conn(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { (*c).Close() })
	}
	return a, b
}

// Foreign keys are off, a PRAGMA reaches one connection, and options written for
// modernc.org/sqlite are ignored.
func TestForeignKeys(t *testing.T) {
	db := open(t, file(t))
	if v := pragma(t, db, "foreign_keys"); v != "0" {
		t.Errorf("default %s; the card says off", v)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	a, b := conns(t, db)
	if x, y := pragma(t, a, "foreign_keys"), pragma(t, b, "foreign_keys"); x+y != "10" {
		t.Errorf("after the PRAGMA: %s and %s; the card says one connection has it", x, y)
	}

	for dsn, want := range map[string]string{
		"?_foreign_keys=1":           "1",
		"?_pragma=foreign_keys(1)":   "0", // modernc.org/sqlite's spelling
		"?_foreign_key=1":            "0", // a typo
		"?_foreign_keys=1&_fk=false": "0", // the short name wins
	} {
		a, b := conns(t, open(t, file(t)+dsn))
		if x, y := pragma(t, a, "foreign_keys"), pragma(t, b, "foreign_keys"); x != want || y != want {
			t.Errorf("%s: %s and %s, want %s", dsn, x, y, want)
		}
	}
}

// Every connection to :memory: is a database of its own.
func TestMemory(t *testing.T) {
	db := open(t, ":memory:")
	a, b := conns(t, db)
	if _, err := a.ExecContext(context.Background(), "CREATE TABLE t (n)"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ExecContext(context.Background(), "INSERT INTO t VALUES (1)"); err == nil || !strings.Contains(err.Error(), "no such table") {
		t.Errorf("second connection: %v", err)
	}
	one := open(t, ":memory:")
	one.SetMaxOpenConns(1)
	if _, err := one.Exec("CREATE TABLE t (n)"); err != nil {
		t.Fatal(err)
	}
	if _, err := one.Exec("INSERT INTO t VALUES (1)"); err != nil {
		t.Error(err)
	}
}

// A transaction that reads first and then writes fails at once when another
// writer committed in between: the busy timeout does not apply.
func TestReadThenWrite(t *testing.T) {
	try := func(params string) (error, time.Duration) {
		db := open(t, file(t)+"?_journal_mode=WAL&_busy_timeout=2000"+params)
		if _, err := db.Exec("CREATE TABLE t (n); INSERT INTO t VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var n int
		if err := tx.QueryRow("SELECT n FROM t").Scan(&n); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := db.Exec("UPDATE t SET n = n + 1")
			done <- err
		}()
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond): // waits for tx when it is immediate
		}
		start := time.Now()
		_, err = tx.Exec("UPDATE t SET n = ?", n+1)
		took := time.Since(start)
		if err == nil {
			err = tx.Commit()
			if e := <-done; e != nil {
				t.Errorf("the other writer: %v", e)
			}
		}
		return err, took
	}
	err, took := try("")
	var e sqlite3.Error
	if !errors.As(err, &e) || e.Code != sqlite3.ErrBusy || took > time.Second {
		t.Errorf("deferred: %v after %v; the card says busy at once", err, took)
	}
	if err, _ := try("&_txlock=immediate"); err != nil {
		t.Errorf("immediate: %v", err)
	}
}

// Without cgo the program builds and fails when it opens the database, where
// modernc.org/sqlite works.
func TestNoCgo(t *testing.T) {
	run := func(name string) (string, error) {
		bin := filepath.Join(t.TempDir(), name)
		build := exec.Command("go", "build", "-o", bin, "./"+name)
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s; the card says it builds", err, out)
		}
		out, err := exec.Command(bin).CombinedOutput()
		return string(out), err
	}
	if out, err := run("nocgo"); err == nil || !strings.Contains(out, "requires cgo") {
		t.Errorf("run: %v\n%s", err, out)
	}
	if out, err := run("modernc"); err != nil || out != "1\n" { // foreign keys are on
		t.Errorf("modernc.org/sqlite: %v\n%s", err, out)
	}
}
