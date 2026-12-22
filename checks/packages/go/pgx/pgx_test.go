// Package pgx_test checks the guidance for github.com/jackc/pgx/v5 against a
// stand-in for PostgreSQL on loopback. It speaks the wire protocol and answers
// every query with the same rows.
package pgx_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type server struct {
	addr string
	rows int
	fail bool // send an error after the rows

	mu       sync.Mutex
	prepared []string // names of the statements parsed
	password string
}

func serve(t *testing.T, s *server) *server {
	t.Helper()
	for _, k := range []string{"PGSSLMODE", "PGSSLROOTCERT", "PGHOST", "PGPORT", "PGSERVICE"} {
		t.Setenv(k, "")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s.addr = l.Addr().String()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.session(c)
		}
	}()
	return s
}

func (s *server) session(c net.Conn) {
	defer c.Close()
	b := pgproto3.NewBackend(c, c)
	var params []uint32
	for {
		m, err := b.ReceiveStartupMessage()
		if err != nil {
			return
		}
		if _, ok := m.(*pgproto3.StartupMessage); ok {
			break
		}
		c.Write([]byte("N")) // no TLS, no GSS
	}
	b.Send(&pgproto3.AuthenticationCleartextPassword{})
	b.Flush()
	b.SetAuthType(pgproto3.AuthTypeCleartextPassword)
	if m, err := b.Receive(); err == nil {
		if p, ok := m.(*pgproto3.PasswordMessage); ok {
			s.mu.Lock()
			s.password = p.Password
			s.mu.Unlock()
		}
	}
	ready := &pgproto3.ReadyForQuery{TxStatus: 'I'}
	b.Send(&pgproto3.AuthenticationOk{})
	b.Send(&pgproto3.BackendKeyData{ProcessID: 1, SecretKey: []byte{0, 0, 0, 1}})
	b.Send(ready)
	b.Flush()
	for {
		m, err := b.Receive()
		if err != nil {
			return
		}
		switch m := m.(type) {
		case *pgproto3.Parse:
			s.mu.Lock()
			s.prepared = append(s.prepared, m.Name)
			s.mu.Unlock()
			params = nil
			if strings.Contains(m.Query, "$1") {
				params = []uint32{pgtype.TextOID}
			}
			b.Send(&pgproto3.ParseComplete{})
		case *pgproto3.Bind:
			b.Send(&pgproto3.BindComplete{})
		case *pgproto3.Describe:
			if m.ObjectType == 'S' {
				b.Send(&pgproto3.ParameterDescription{ParameterOIDs: params})
			}
			b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{
				{Name: []byte("n"), DataTypeOID: pgtype.TextOID, DataTypeSize: -1, TypeModifier: -1}}})
		case *pgproto3.Execute:
			for i := range s.rows {
				b.Send(&pgproto3.DataRow{Values: [][]byte{fmt.Append(nil, i)}})
			}
			if s.fail {
				b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "57014", Message: "canceling statement"})
			} else {
				b.Send(&pgproto3.CommandComplete{CommandTag: fmt.Appendf(nil, "SELECT %d", s.rows)})
			}
		case *pgproto3.Sync:
			b.Send(ready)
			b.Flush()
		case *pgproto3.Query: // Exec without arguments
			b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 0")})
			b.Send(ready)
			b.Flush()
		case *pgproto3.Terminate:
			return
		}
	}
}

func (s *server) url(params string) string {
	return "postgres://u:hunter2@" + s.addr + "/db?" + params
}

func pool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// Without sslmode the client goes on in plain text when the server has no TLS, and
// sslmode=require does not check the certificate.
func TestSSLMode(t *testing.T) {
	s := serve(t, &server{})
	c, err := pgx.Connect(context.Background(), s.url(""))
	if err != nil {
		t.Fatalf("%v; the card says it connects without TLS", err)
	}
	c.Close(context.Background())
	s.mu.Lock()
	if s.password != "hunter2" {
		t.Errorf("password %q", s.password)
	}
	s.mu.Unlock()
	if _, err := pgx.Connect(context.Background(), s.url("sslmode=require")); err == nil {
		t.Error("require: connected without TLS")
	}

	parse := func(mode string) *pgconn.Config {
		t.Helper()
		c, err := pgconn.ParseConfig("postgres://u@db.example.com/db?" + mode)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	if c := parse("sslmode=require"); c.TLSConfig == nil || !c.TLSConfig.InsecureSkipVerify || c.TLSConfig.VerifyPeerCertificate != nil || c.TLSConfig.VerifyConnection != nil {
		t.Errorf("require: %+v; the card says the certificate is not checked", c.TLSConfig)
	}
	if c := parse("sslmode=verify-full"); c.TLSConfig.InsecureSkipVerify || c.TLSConfig.ServerName != "db.example.com" || len(c.Fallbacks) != 0 {
		t.Errorf("verify-full: %+v", c.TLSConfig)
	}
}

// An error in the middle of a result ends the loop like the last row does.
func TestRowsErr(t *testing.T) {
	s := serve(t, &server{rows: 2, fail: true})
	p := pool(t, s.url("sslmode=disable"))
	rows, err := p.Query(context.Background(), "select n from t")
	if err != nil {
		t.Fatalf("%v; the card says Query succeeds", err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	if n != 2 || rows.Err() == nil {
		t.Errorf("%d rows, Err %v; the card says the loop just ends", n, rows.Err())
	}
	rows, _ = p.Query(context.Background(), "select n from t")
	if _, err := pgx.CollectRows(rows, pgx.RowTo[string]); err == nil {
		t.Error("CollectRows returned no error")
	}
}

// Extra rows are dropped without an error.
func TestOneRow(t *testing.T) {
	s := serve(t, &server{rows: 2})
	p := pool(t, s.url("sslmode=disable"))
	var v string
	if err := p.QueryRow(context.Background(), "select n from t").Scan(&v); err != nil {
		t.Errorf("QueryRow: %v; the card says the first row is returned", err)
	}
	rows, _ := p.Query(context.Background(), "select n from t")
	if _, err := pgx.CollectOneRow(rows, pgx.RowTo[string]); err != nil {
		t.Errorf("CollectOneRow: %v; the card says the first row is returned", err)
	}
	rows, _ = p.Query(context.Background(), "select n from t")
	if _, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[string]); !errors.Is(err, pgx.ErrTooManyRows) {
		t.Errorf("CollectExactlyOneRow: %v", err)
	}
}

// Rows hold their connection until they are read or closed, and an empty pool
// blocks without an error.
func TestOpenRowsHoldTheConnection(t *testing.T) {
	s := serve(t, &server{rows: 2})
	p := pool(t, s.url("sslmode=disable&pool_max_conns=1"))
	rows, err := p.Query(context.Background(), "select n from t")
	if err != nil {
		t.Fatal(err)
	}
	rows.Next()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := p.Exec(ctx, "select 1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("query inside the loop: %v; the card says it waits", err)
	}
	rows.Close()
	if _, err := p.Exec(context.Background(), "select 1"); err != nil {
		t.Error(err)
	}
	c, err := pgxpool.ParseConfig("postgres://localhost/db")
	if err != nil {
		t.Fatal(err)
	}
	if want := int32(max(4, runtime.NumCPU())); c.MaxConns != want {
		t.Errorf("MaxConns %d, want %d", c.MaxConns, want)
	}
}

// By default every query becomes a named prepared statement on its connection.
func TestStatementCache(t *testing.T) {
	names := func(params string) []string {
		s := serve(t, &server{rows: 1})
		if _, err := pool(t, s.url("sslmode=disable"+params)).Exec(context.Background(), "select n from t where n = $1", "x"); err != nil {
			t.Fatal(err)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.prepared
	}
	if n := names(""); len(n) == 0 || n[0] == "" {
		t.Errorf("default: %q; the card says statements are named", n)
	}
	if n := names("&default_query_exec_mode=exec"); len(n) == 0 || n[0] != "" {
		t.Errorf("exec: %q", n)
	}
}

// pgx.ErrNoRows also matches the error of database/sql.
func TestNoRows(t *testing.T) {
	s := serve(t, &server{})
	var v string
	if err := pool(t, s.url("sslmode=disable")).QueryRow(context.Background(), "select n from t").Scan(&v); !errors.Is(err, pgx.ErrNoRows) {
		t.Error(err)
	}
}

// The stdlib package registers the driver for database/sql.
func TestDatabaseSQL(t *testing.T) {
	db, err := sql.Open("pgx", serve(t, &server{rows: 1}).url("sslmode=disable"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v string
	if err := db.QueryRow("select n from t").Scan(&v); err != nil {
		t.Error(err)
	}
}
