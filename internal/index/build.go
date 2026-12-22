package index

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
)

// Sources returns the source that an installed dataset came from, or an error that
// says why its data can't be used. It must decide from the local config and the
// trusted keys, never from what the dataset says; home.Config.InstalledSource does.
type Sources func(dataset string) (*home.Source, error)

// Options says how Build works.
type Options struct {
	// Sources is required.
	Sources Sources
	// Now is used for activity labels when signals carry no date of their own.
	// The zero value means the current time.
	Now time.Time
}

// Report says what a build did.
type Report struct {
	Datasets   int       `json:"datasets"` // without refused ones
	Cards      int       `json:"cards"`
	Keywords   int       `json:"keywords"`
	Modules    int       `json:"modules"`
	Blueprints int       `json:"blueprints"`
	Refused    []Refusal `json:"refused"`  // datasets, cards and lines left out
	Warnings   []string  `json:"warnings"` // text is safe to print once escaped
	// LocalReplaced lists local cards left out because a dataset has the package.
	LocalReplaced []string `json:"local_replaced"`
}

// Refusal is one card or line that did not enter the index, or a file of a
// dataset, or a whole dataset.
type Refusal struct {
	Dataset   string `json:"dataset"`
	PackageID string `json:"package_id,omitempty"`
	CardHash  string `json:"card_hash,omitempty"`
	Line      int    `json:"line,omitempty"`
	File      string `json:"file,omitempty"` // a file left out whole, or from Line on
	Reason    string `json:"reason"`
}

// Build makes the index from the synced files in home and puts it in place of
// the old one:
//
//	cards/<sha256>.json
//	datasets/<id>/index.jsonl, signals.jsonl, keywords.yaml, modules.yaml, blueprints.yaml
//	local/<owner>/<repo>.json
//
// The new index is written to its own file and renamed, so a lookup sees the old
// index or the new one and never a part of either. If Build returns an error the
// old index is untouched. A card that fails its hash, can't be decoded or is
// missing is left out and listed in Report.Refused; that is not an error. Neither is
// a vocabulary file that can't be read: the index is built without it.
//
// A source supplies only the ids that belong to it (spec section 16.6). Cards and
// signals for other ids are refused, whatever their status, and have no effect on
// the package they name. So is a whole dataset without a known source, and a card
// that is not under the git hosts the config lists for its source (16.5).
//
// Build does not lock home. A caller that changes the files, such as sync, must
// not run Build at the same time as another writer.
func Build(ctx context.Context, home string, opts Options) (*Report, error) {
	if opts.Sources == nil {
		return nil, errors.New("index: Options.Sources is missing")
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	b := &builder{home: home, now: opts.Now, report: &Report{Refused: []Refusal{}, Warnings: []string{}, LocalReplaced: []string{}}}
	removeStale(home)
	var err error
	if b.datasets, err = suppliers(home, opts.Sources); err != nil {
		return nil, err
	}
	if b.fingerprint, err = fingerprint(home, b.datasets); err != nil {
		return nil, err
	}
	if err := b.load(ctx); err != nil {
		return nil, err
	}
	if err := b.loadLocal(); err != nil {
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
	dataset    string
	source     string // the name of the dataset's source, or "local"
	unsigned   bool   // the source has no key
	fallback   bool
}

// supplied is an installed dataset and its source. If err is set, source is nil.
type supplied struct {
	dataset string
	source  *home.Source
	err     error
}

// suppliers finds the source of every installed dataset. The public ones come
// first, since a company's vocabulary may not redefine theirs.
func suppliers(dir string, sources Sources) ([]supplied, error) {
	ids, err := dataset.Installed(dir)
	if err != nil {
		return nil, err
	}
	var list []supplied
	for _, id := range ids {
		s, err := sources(id)
		if err == nil && s == nil {
			err = errors.New("it has no source")
		}
		list = append(list, supplied{id, s, err})
	}
	company := func(id string) int { return strings.Count(id, "/") }
	slices.SortStableFunc(list, func(a, b supplied) int { return cmp.Compare(company(a.dataset), company(b.dataset)) })
	return list, nil
}

// owned reports whether a source may supply a package id. Anything that isn't an id
// is left to the other checks.
func owned(s *home.Source, id string) bool {
	p, err := card.ParseID(id)
	return err != nil || s.Owns(p.Company)
}

// repoOfID reports whether a company's card has the repo that its id names,
// <company>:<host>/<path>. The id is what people know, and without a signature
// nothing else ties the card to the company's own repo.
func repoOfID(c *card.Card) bool {
	id, err := card.ParseID(c.PackageID)
	u, urlErr := url.Parse(c.Repo)
	if err != nil || urlErr != nil {
		return false
	}
	name := func(s string) string { return strings.TrimSuffix(strings.Trim(s, "/"), ".git") }
	return strings.EqualFold(u.Hostname()+"/"+name(u.Path), name(id.Path))
}

// notOwned is the reason for refusing an id. It holds only words from the config.
func notOwned(s *home.Source) string {
	if s.Prefix == "" {
		return "the source " + s.Name + " may not supply a company's packages"
	}
	return "the source " + s.Name + " may supply only ids that start with " + s.Prefix + ":"
}

type builder struct {
	home        string
	now         time.Time
	datasets    []supplied
	fingerprint string
	report      *Report
	vocab       vocabulary
	cards       map[string]*entry   // by package id
	signals     map[string]*Signals // by package id
	refused     map[string]entry    // by package id: status and dataset of a refused line
}

func (b *builder) load(ctx context.Context) error {
	b.cards, b.signals = map[string]*entry{}, map[string]*Signals{}
	type loaded struct {
		c   *card.Card
		err error
	}
	read := map[string]loaded{} // cards are shared between datasets
	refused := map[string]entry{}
	b.refused = refused
	for _, d := range b.datasets {
		ds, dir := d.dataset, dataset.Path(b.home, d.dataset)
		if d.err != nil {
			b.report.Refused = append(b.report.Refused, Refusal{Dataset: ds, Reason: d.err.Error()})
			continue
		}
		b.report.Datasets++
		warn := func(format string, args ...any) {
			b.report.Warnings = append(b.report.Warnings, fmt.Sprintf(format, args...))
		}
		b.vocab.add(dir, ds, d.source.Name, warn, func(file, reason string) {
			b.report.Refused = append(b.report.Refused, Refusal{Dataset: ds, File: file, Reason: reason})
		})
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
				if !owned(d.source, line.PackageID) {
					return nil // it says nothing about a package that isn't the source's
				}
				if old, ok := refused[r.PackageID]; r.PackageID != "" && (!ok || statusRank(line.Status) > statusRank(old.status)) {
					refused[r.PackageID] = entry{status: line.Status, dataset: ds}
				}
				return nil
			}
			if err := json.Unmarshal(data, &line); err != nil {
				return refuse("the line is not valid JSON")
			}
			if !owned(d.source, line.PackageID) {
				return refuse(notOwned(d.source))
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
			if d.source.Unsigned && !repoOfID(l.c) {
				return refuse("its repo is not the one that its id names, so a check against the repo would prove nothing")
			}
			if err := d.source.CheckCard(l.c); err != nil {
				return refuse(err.Error())
			}
			e := &entry{card: l.c, hash: line.CardHash, status: l.c.Status, dataset: ds, source: d.source.Name, unsigned: d.source.Unsigned}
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
			if !owned(d.source, line.PackageID) {
				b.report.Refused = append(b.report.Refused, Refusal{Dataset: ds, PackageID: line.PackageID, Line: n, Reason: "signals: " + notOwned(d.source)})
				return nil
			}
			if old := b.signals[line.PackageID]; old == nil || line.ObservedAt > old.ObservedAt {
				b.signals[line.PackageID] = &line.Signals
			}
			return nil
		})
		if errors.Is(err, bufio.ErrTooLong) { // one dataset must not stop the others
			b.report.Refused = append(b.report.Refused, Refusal{Dataset: ds, File: "signals.jsonl", Reason: "a line is too long; the signals from there on are left out, so activity may be wrong"})
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	// Where one dataset's version of a card was refused, another dataset may have
	// a version, perhaps an older one. Use it, but say so, and keep a yank or a
	// suspension that the refused line announced.
	for _, id := range sortedKeys(refused) {
		e, r := b.cards[id], refused[id]
		if e == nil {
			continue
		}
		e.fallback = true
		if statusRank(r.status) > statusRank(e.status) {
			e.status = r.status
		}
		b.report.Warnings = append(b.report.Warnings, fmt.Sprintf("%s: the card in dataset %s was refused; using the one in %s, which may be older", id, r.dataset, e.dataset))
	}
	for _, e := range b.cards {
		e.guidance, e.stale = guidanceState(e.card)
	}
	return nil
}

// loadLocal adds the cards made on this machine. A dataset's card for the same
// package always wins, whatever its status. That holds when the dataset's card was
// refused too: it may have announced a yank.
func (b *builder) loadLocal() error {
	ids, err := home.LocalIDs(b.home)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if b.cards[id] != nil {
			b.report.LocalReplaced = append(b.report.LocalReplaced, id)
			continue
		}
		if r, ok := b.refused[id]; ok {
			b.report.Refused = append(b.report.Refused, Refusal{Dataset: "local", PackageID: id, Reason: "the dataset " + r.dataset + " has this package, and its card was refused"})
			continue
		}
		l, hash, err := readLocal(b.home, id)
		if err != nil {
			b.report.Refused = append(b.report.Refused, Refusal{Dataset: "local", PackageID: id, Reason: err.Error()})
			continue
		}
		e := &entry{card: l.Card, hash: hash, status: l.Card.Status, source: "local"}
		e.guidance, e.stale = guidanceState(l.Card)
		if l.GuidanceEdited && e.guidance != "none" {
			e.guidance = "local"
		}
		b.cards[id] = e
		b.signals[id] = nil // never another package's numbers
		var s Signals
		if len(l.Signals) > 0 && json.Unmarshal(l.Signals, &s) == nil {
			b.signals[id] = &s
		}
	}
	return nil
}

// fingerprint is a hash of everything an index is made from, except the cards:
// those are named by their hash in index.jsonl. It covers what each dataset may
// supply, so a changed config makes the index out of date.
func fingerprint(dir string, datasets []supplied) (string, error) {
	h := sha256.New()
	fmt.Fprintln(h, "format", formatVersion)
	add := func(path string) error {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %d\n", path, len(data))
		h.Write(data)
		return nil
	}
	fmt.Fprintln(h, rights(datasets))
	for _, d := range datasets {
		for _, name := range []string{"index.jsonl", "signals.jsonl", "keywords.yaml", "modules.yaml", "blueprints.yaml"} {
			if err := add(filepath.Join(dataset.Path(dir, d.dataset), name)); err != nil {
				return "", err
			}
		}
	}
	local, err := home.LocalIDs(dir)
	if err != nil {
		return "", err
	}
	for _, id := range local {
		if err := add(filepath.Join(dir, "local", filepath.FromSlash(id)+".json")); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// rights describes which source each dataset came from and what it may supply.
func rights(datasets []supplied) string {
	var b strings.Builder
	for _, d := range datasets {
		if d.err != nil {
			fmt.Fprintf(&b, "%q refused\n", d.dataset)
		} else {
			fmt.Fprintf(&b, "%q %q %q %v %q\n", d.dataset, d.source.Name, d.source.Prefix, d.source.Unsigned, d.source.GitHosts)
		}
	}
	return b.String()
}

// SameSources reports whether the installed datasets still come from the sources
// they had when the index was built. If not, results can show cards that the config
// no longer allows.
func (db *DB) SameSources(sources Sources) (bool, error) {
	datasets, err := suppliers(db.home, sources)
	if err != nil {
		return false, err
	}
	var have string
	err = db.sql.QueryRow("SELECT value FROM meta WHERE key = 'sources'").Scan(&have)
	return have == rights(datasets), err
}

// Current reports whether the index in home was built by this version from the
// files that are there now. Cards that were repaired in place don't show.
func Current(home string, sources Sources) (bool, error) {
	db, err := Open(home)
	if errors.Is(err, ErrNoIndex) || errors.Is(err, ErrFormat) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	defer db.Close()
	var have string
	if err := db.sql.QueryRow("SELECT value FROM meta WHERE key = 'fingerprint'").Scan(&have); err != nil {
		return false, err
	}
	datasets, err := suppliers(home, sources)
	if err != nil {
		return false, err
	}
	want, err := fingerprint(home, datasets)
	return have == want, err
}

const tempPattern = "index-*.sqlite.tmp"

// removeStale deletes the unfinished files of builds that were killed. A build
// takes seconds, so one an hour old has no owner.
func removeStale(home string) {
	entries, _ := os.ReadDir(home)
	for _, e := range entries {
		if ok, _ := filepath.Match(tempPattern, e.Name()); !ok {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(filepath.Join(home, e.Name()))
		}
	}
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
		if up == nil || up.card.BuiltIn() || Company(e.card.Upstream) != "" {
			continue // only a public package can be replaced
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
	tmp, err := os.CreateTemp(b.home, tempPattern)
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
	in.row("INSERT INTO meta VALUES ('fingerprint', ?)", b.fingerprint)
	in.row("INSERT INTO meta VALUES ('sources', ?)", rights(b.datasets))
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
	AvoidWhen    []string                     `json:"avoid_when,omitempty"`
	Pitfalls     int                          `json:"pitfalls,omitempty"`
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
	d.AvoidWhen, d.Pitfalls = g.AvoidWhen, len(g.Pitfalls)
	var rel card.Release
	if c.Release != nil {
		rel = *c.Release
	}
	day := rel.Date
	if t, ok := parseDay(day); ok {
		day = t.Format(time.DateOnly)
	}
	in.row("INSERT INTO packages VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		rowid, id, c.Name, c.Summary, c.Repo, c.License, string(e.status), rel.Tag, day,
		e.guidance, e.stale, false, e.hash, e.source, e.unsigned, Company(id), string(c.Kind), string(c.Stage),
		sql.NullString{String: e.replacedBy, Valid: e.replacedBy != ""}, e.fallback, in.json(d))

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
