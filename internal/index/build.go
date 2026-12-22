package index

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// Options changes how Build works. The zero value is right for the CLI.
type Options struct {
	// Now is used for activity labels when signals carry no date of their own.
	// The zero value means the current time.
	Now time.Time
}

// Report says what a build did.
type Report struct {
	Datasets   int       `json:"datasets"`
	Cards      int       `json:"cards"`
	Keywords   int       `json:"keywords"`
	Modules    int       `json:"modules"`
	Blueprints int       `json:"blueprints"`
	Refused    []Refusal `json:"refused"`  // cards and lines left out
	Warnings   []string  `json:"warnings"` // text is safe to print once escaped
}

// Refusal is one card or line that did not enter the index.
type Refusal struct {
	Dataset   string `json:"dataset"`
	PackageID string `json:"package_id,omitempty"`
	CardHash  string `json:"card_hash,omitempty"`
	Line      int    `json:"line,omitempty"`
	Reason    string `json:"reason"`
}

// Build makes the index from the synced files in home and puts it in place of
// the old one:
//
//	cards/<sha256>.json
//	datasets/<id>/index.jsonl, signals.jsonl, keywords.yaml, modules.yaml, blueprints.yaml
//
// The new index is written to its own file and renamed, so a lookup sees the old
// index or the new one and never a part of either. If Build returns an error the
// old index is untouched. A card that fails its hash, can't be decoded or is
// missing is left out and listed in Report.Refused; that is not an error.
//
// Build does not lock home. A caller that changes the files, such as sync, must
// not run Build at the same time as another writer.
func Build(ctx context.Context, home string, opts Options) (*Report, error) {
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	b := &builder{home: home, now: opts.Now, report: &Report{Refused: []Refusal{}, Warnings: []string{}}}
	if err := b.load(ctx); err != nil {
		return nil, err
	}
	if err := b.replaceUpstreams(); err != nil {
		return nil, err
	}
	if err := b.write(ctx); err != nil {
		return nil, err
	}
	return b.report, nil
}

type entry struct {
	card       *card.Card
	hash       string
	status     card.Status // the more restrictive of the card's and the dataset's
	guidance   string
	stale      bool
	replacedBy string
}

type builder struct {
	home    string
	now     time.Time
	report  *Report
	vocab   vocabulary
	cards   map[string]*entry   // by package id
	signals map[string]*Signals // by package id
}

func (b *builder) load(ctx context.Context) error {
	b.cards, b.signals = map[string]*entry{}, map[string]*Signals{}
	datasets, err := datasetIDs(filepath.Join(b.home, "datasets"))
	if err != nil {
		return err
	}
	b.report.Datasets = len(datasets)

	type loaded struct {
		c   *card.Card
		err error
	}
	read := map[string]loaded{} // cards are shared between datasets
	for _, ds := range datasets {
		dir := filepath.Join(b.home, "datasets", filepath.FromSlash(ds))
		warn := func(format string, args ...any) {
			b.report.Warnings = append(b.report.Warnings, fmt.Sprintf(format, args...))
		}
		if err := b.vocab.add(dir, ds, warn); err != nil {
			return err
		}
		err := eachLine(filepath.Join(dir, "index.jsonl"), func(n int, data []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			var line struct {
				PackageID string      `json:"package_id"`
				CardHash  string      `json:"card_hash"`
				Status    card.Status `json:"status"`
			}
			refuse := func(reason string) error {
				r := Refusal{Dataset: ds, Line: n, Reason: reason}
				if _, err := card.ParseID(line.PackageID); err == nil {
					r.PackageID = line.PackageID
				}
				if hashRE.MatchString(line.CardHash) {
					r.CardHash = line.CardHash
				}
				b.report.Refused = append(b.report.Refused, r)
				return nil
			}
			if err := json.Unmarshal(data, &line); err != nil {
				return refuse("the line is not valid JSON")
			}
			l, ok := read[line.CardHash]
			if !ok {
				l.c, l.err = ReadCard(b.home, line.CardHash)
				read[line.CardHash] = l
			}
			if l.err != nil {
				return refuse(l.err.Error())
			}
			if l.c.PackageID != line.PackageID {
				return refuse("the card is for another package")
			}
			e := &entry{card: l.c, hash: line.CardHash, status: l.c.Status}
			if line.Status != "" {
				rank := statusRank(line.Status)
				if rank < 0 {
					return refuse("the line has an unknown status")
				}
				if rank > statusRank(e.status) {
					e.status = line.Status
				}
			}
			if old := b.cards[line.PackageID]; old == nil || newer(e, old) {
				b.cards[line.PackageID] = e
			}
			return nil
		})
		if err != nil {
			return err
		}
		err = eachLine(filepath.Join(dir, "signals.jsonl"), func(n int, data []byte) error {
			var line struct {
				PackageID string `json:"package_id"`
				Signals
			}
			if err := json.Unmarshal(data, &line); err != nil {
				b.report.Refused = append(b.report.Refused, Refusal{Dataset: ds, Line: n, Reason: "the signals line is not valid"})
				return nil
			}
			if old := b.signals[line.PackageID]; old == nil || line.ObservedAt > old.ObservedAt {
				b.signals[line.PackageID] = &line.Signals
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, e := range b.cards {
		e.guidance, e.stale = guidanceState(e.card)
	}
	return nil
}

// newer decides between two versions of a card when datasets were synced at
// different times: the later facts win, then the more restrictive status, so
// that a suspension in one dataset isn't hidden by an older copy in another.
func newer(a, b *entry) bool {
	date := func(e *entry) string {
		switch {
		case e.card.Release != nil:
			return e.card.Release.Date
		case e.card.SourceIndex != nil:
			return e.card.SourceIndex.ObservedAt
		}
		return ""
	}
	return cmp.Or(
		strings.Compare(date(a), date(b)),
		cmp.Compare(statusRank(a.status), statusRank(b.status)),
		strings.Compare(a.hash, b.hash),
	) > 0
}

// replaceUpstreams applies spec section 16.7: a company's fork takes the place
// of the public package it was forked from, and inherits what it doesn't set.
func (b *builder) replaceUpstreams() error {
	for _, id := range sortedKeys(b.cards) {
		e := b.cards[id]
		if e.card.Upstream == "" || Company(id) == "" {
			continue
		}
		up := b.cards[e.card.Upstream]
		if up == nil || up.card.BuiltIn() {
			continue
		}
		c := *e.card // other datasets may share the decoded card
		c.Summary = cmp.Or(c.Summary, up.card.Summary)
		if len(c.Keywords) == 0 {
			c.Keywords = up.card.Keywords
		}
		if c.Tags == nil {
			c.Tags = up.card.Tags
		}
		if e.guidance == "none" {
			c.Guidance, e.guidance, e.stale = up.card.Guidance, up.guidance, up.stale
		}
		e.card = &c
		if e.status == card.StatusActive && up.replacedBy == "" {
			up.replacedBy = id
		}
	}
	return nil
}

func (b *builder) write(ctx context.Context) (err error) {
	tmp, err := os.CreateTemp(b.home, "index-*.sqlite.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	tmp.Close()
	defer func() {
		if err != nil {
			os.Remove(name)
		}
	}()

	// The file is private until the rename, so SQLite needs no journal and no
	// syncs of its own; a crash leaves only a stray temporary file.
	db, err := openSQL(name, "_pragma=journal_mode(off)&_pragma=synchronous(off)&_pragma=locking_mode(exclusive)")
	if err != nil {
		return err
	}
	if err = b.fill(ctx, db); err != nil {
		db.Close()
		return fmt.Errorf("writing the index: %w", err)
	}
	if err = db.Close(); err != nil {
		return err
	}
	if err = syncFile(name); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(b.home, FileName))
}

func syncFile(name string) error {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (b *builder) fill(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	in := &inserter{tx: tx, stmts: map[string]*sql.Stmt{}}
	b.fillVocabulary(in)
	for i, id := range sortedKeys(b.cards) {
		if err := ctx.Err(); err != nil {
			return err
		}
		b.fillCard(in, i+1, b.cards[id])
	}
	if in.err != nil {
		return in.err
	}
	b.report.Cards = len(b.cards)
	if _, err := tx.Exec(schemaIndexes + `
INSERT INTO cards_fts(cards_fts) VALUES ('optimize');
ANALYZE;
PRAGMA user_version = ` + fmt.Sprint(formatVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func (b *builder) fillVocabulary(in *inserter) {
	names := map[string]bool{}
	for _, k := range b.vocab.keywords {
		in.row("INSERT INTO keywords VALUES (?,?,?)", k.Keyword, k.Parent, k.Meaning)
		names[k.Keyword] = true
	}
	for _, k := range b.vocab.keywords {
		for _, s := range k.Synonyms {
			if !names[s] { // a keyword is never a synonym of another
				in.row("INSERT OR IGNORE INTO keyword_synonyms VALUES (?,?)", s, k.Keyword)
			}
		}
	}
	for i, m := range b.vocab.modules {
		in.row("INSERT INTO modules VALUES (?,?,?)", i+1, m.Module, in.json(m))
		for _, k := range uniq(append([]string{m.Module}, m.Keywords...)) {
			in.row("INSERT INTO module_keywords VALUES (?,?)", m.Module, k)
		}
	}
	for i, bp := range b.vocab.blueprints {
		in.row("INSERT INTO blueprints VALUES (?,?,?)", i+1, bp.ID, in.json(bp))
	}
	b.report.Keywords, b.report.Modules, b.report.Blueprints = len(b.vocab.keywords), len(b.vocab.modules), len(b.vocab.blueprints)
}

// detail is what results show beyond the columns of packages.
type detail struct {
	Keywords     []string                     `json:"keywords,omitempty"`
	Lang         []string                     `json:"lang,omitempty"`
	Platform     []string                     `json:"platform,omitempty"`
	Runtime      []string                     `json:"runtime,omitempty"`
	AvoidWhen    []string                     `json:"avoid_when,omitempty"` // built-ins only
	Availability map[string]card.Availability `json:"availability,omitempty"`
}

func (b *builder) fillCard(in *inserter, rowid int, e *entry) {
	c := e.card
	id := c.PackageID
	var tags card.Tags
	if c.Tags != nil {
		tags = *c.Tags
	}
	d := detail{Keywords: c.Keywords, Lang: tags.Lang, Platform: tags.Platform, Runtime: tags.Runtime, Availability: c.Availability}
	var g card.Guidance
	if c.Guidance != nil {
		g = *c.Guidance
	}
	if c.BuiltIn() {
		d.AvoidWhen = g.AvoidWhen
	}
	var rel card.Release
	if c.Release != nil {
		rel = *c.Release
	}
	day := rel.Date
	if t, ok := parseDay(day); ok {
		day = t.Format(time.DateOnly)
	}
	in.row("INSERT INTO packages VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		rowid, id, c.Name, c.Summary, c.Repo, c.License, string(e.status), rel.Tag, day,
		e.guidance, e.stale, false, e.hash, "registry", Company(id), string(c.Kind), string(c.Stage),
		sql.NullString{String: e.replacedBy, Valid: e.replacedBy != ""}, in.json(d))

	for _, t := range []struct {
		kind   string
		values []string
	}{{"lang", tags.Lang}, {"platform", tags.Platform}, {"runtime", tags.Runtime}} {
		for _, v := range uniq(t.values) {
			in.row("INSERT INTO tags VALUES (?,?,?)", id, t.kind, v)
		}
	}
	var expanded []string
	for _, k := range c.Keywords {
		expanded = append(expanded, b.vocab.ancestors(k)...)
	}
	expanded = uniq(expanded)
	for _, k := range expanded {
		in.row("INSERT INTO package_keywords VALUES (?,?)", id, k)
	}
	for _, p := range sortedKeys(c.Availability) {
		a := c.Availability[p]
		in.row("INSERT INTO availability VALUES (?,?,?,?,?,?)", id, p, a.Introduced, a.Deprecated, a.Obsoleted, a.ReplacedBy)
	}
	in.row("INSERT INTO cards_fts (rowid, package_id, name, summary, keywords, use_when, avoid_when) VALUES (?,?,?,?,?,?,?)",
		rowid, id, c.Name, c.Summary, strings.Join(expanded, " "), strings.Join(g.UseWhen, "\n"), strings.Join(g.AvoidWhen, "\n"))

	s := b.signals[id]
	if c.BuiltIn() && s == nil {
		return
	}
	label := "" // built-ins have none
	if !c.BuiltIn() {
		label = activity(s, rel.Date, b.now)
	}
	if s == nil {
		s = &Signals{}
	}
	in.row("INSERT INTO signals VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		id, s.Stars, s.Forks, s.OpenIssues, s.CreatedAt, s.PushedAt, s.LastReleaseDate, s.Releases12m,
		s.Commits90d, s.Contributors12m, s.DependentsPublic, s.ReportedUsers, s.Archived, label, s.ObservedAt)
}

// inserter prepares each statement once and keeps the first error.
type inserter struct {
	tx    *sql.Tx
	stmts map[string]*sql.Stmt
	err   error
}

func (in *inserter) row(query string, args ...any) {
	if in.err != nil {
		return
	}
	stmt := in.stmts[query]
	if stmt == nil {
		if stmt, in.err = in.tx.Prepare(query); in.err != nil {
			return
		}
		in.stmts[query] = stmt
	}
	_, in.err = stmt.Exec(args...)
}

func (in *inserter) json(v any) string {
	b, err := json.Marshal(v)
	if err != nil && in.err == nil {
		in.err = err
	}
	return string(b)
}

// datasetIDs finds the synced datasets: every directory with an index.jsonl. A
// company's dataset id has a slash (acme/platform), so it is a level deeper.
func datasetIDs(root string) ([]string, error) {
	var ids []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() || d.Name() != "index.jsonl" {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err == nil && rel != "." {
			ids = append(ids, filepath.ToSlash(rel))
		}
		return err
	})
	slices.Sort(ids)
	return ids, err
}

func eachLine(path string, f func(n int, line []byte) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 {
			if err := f(n, line); err != nil {
				return err
			}
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func uniq(list []string) []string {
	var out []string
	for _, s := range list {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
