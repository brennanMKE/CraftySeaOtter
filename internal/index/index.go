// Package index builds and queries the client's lookup database, index.sqlite.
// See docs/registry-spec.md sections 8.4 and 8.5.
//
// [Build] reads the synced files under the client's home directory and replaces
// the database whole. [Open] opens it read-only for lookups. The database is
// derived data: deleting it loses nothing.
package index

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure Go, so the binary stays static
)

// formatVersion is stored in the database as user_version. Raise it when the
// schema or the meaning of a column changes.
const formatVersion = 4

// FileName is the name of the database in the home directory.
const FileName = "index.sqlite"

var (
	// ErrNoIndex means that the home directory has no index yet.
	ErrNoIndex = errors.New("there is no index")
	// ErrFormat means that another version of the program built the index.
	ErrFormat = errors.New("the index was built by another version")
)

const schema = `
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
CREATE TABLE packages (
  id INTEGER PRIMARY KEY,           -- also the rowid in cards_fts
  package_id TEXT NOT NULL UNIQUE,
  name TEXT, summary TEXT, repo TEXT, license TEXT,
  status TEXT NOT NULL,
  latest_tag TEXT, latest_release_date TEXT,
  guidance TEXT NOT NULL,           -- none, repo, maintainer or evaluator
  guidance_stale INTEGER NOT NULL,
  overlay INTEGER NOT NULL,
  card_hash TEXT NOT NULL,
  source TEXT NOT NULL,             -- the name of the source, or local
  unsigned INTEGER NOT NULL,        -- the source has no key, so nothing proves who wrote the card
  company TEXT NOT NULL,            -- the prefix of a company's private id, or ''
  kind TEXT NOT NULL,               -- package, platform or stdlib
  stage TEXT NOT NULL,              -- established, incubating, or '' for built-ins
  replaced_by TEXT,                 -- the company fork that replaces this card
  fallback INTEGER NOT NULL,        -- another dataset's version of this card was refused
  detail TEXT NOT NULL              -- JSON shown in results, never searched
);
CREATE TABLE availability (package_id TEXT, platform TEXT, introduced TEXT, deprecated TEXT, obsoleted TEXT, replaced_by TEXT);
CREATE TABLE tags (package_id TEXT, kind TEXT, value TEXT);
CREATE TABLE package_keywords (package_id TEXT, keyword TEXT);
CREATE TABLE keywords (keyword TEXT PRIMARY KEY, parent TEXT, meaning TEXT);
CREATE TABLE keyword_synonyms (synonym TEXT PRIMARY KEY, keyword TEXT);
CREATE TABLE modules (position INTEGER PRIMARY KEY, module TEXT UNIQUE, detail TEXT);
CREATE TABLE module_keywords (module TEXT, keyword TEXT);
CREATE TABLE blueprints (position INTEGER PRIMARY KEY, id TEXT UNIQUE, detail TEXT);
CREATE TABLE signals (
  package_id TEXT PRIMARY KEY, stars INTEGER, forks INTEGER, open_issues INTEGER,
  created_at TEXT, pushed_at TEXT, last_release_date TEXT, releases_12m INTEGER,
  commits_90d INTEGER, contributors_12m INTEGER, dependents_public INTEGER,
  reported_users INTEGER, archived INTEGER, activity TEXT NOT NULL, observed_at TEXT
);
CREATE VIRTUAL TABLE cards_fts USING fts5 (
  package_id UNINDEXED, name, summary, keywords, use_when, avoid_when,
  tokenize = 'porter unicode61'
);
`

// Indexes are made after the rows are in, which is faster.
const schemaIndexes = `
CREATE INDEX tags_by_value ON tags (kind, value, package_id);
CREATE INDEX keywords_by_value ON package_keywords (keyword, package_id);
CREATE INDEX availability_by_platform ON availability (platform);
CREATE INDEX module_keywords_by_module ON module_keywords (module);
`

// DB is an open index. It keeps answering from the same snapshot when a sync
// replaces the file.
type DB struct {
	sql  *sql.DB
	home string
}

// Open opens the index in home for lookups.
func Open(home string) (*DB, error) {
	path := filepath.Join(home, FileName)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoIndex
	} else if err != nil {
		return nil, err
	}
	// A finished index never changes in place, so immutable is true, and it
	// saves the locking that a lookup during a sync would otherwise need.
	db, err := openSQL(path, "mode=ro&immutable=1")
	if err != nil {
		return nil, err
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		db.Close()
		return nil, fmt.Errorf("reading the index: %w", err)
	}
	if version != formatVersion {
		db.Close()
		return nil, ErrFormat
	}
	return &DB{db, home}, nil
}

// Close closes the index.
func (db *DB) Close() error { return db.sql.Close() }

func openSQL(path, query string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	p := filepath.ToSlash(abs)
	if p[0] != '/' { // a Windows drive letter
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: query}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one connection, so one snapshot
	return db, nil
}
