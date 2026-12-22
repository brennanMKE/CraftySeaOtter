package dataset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/vocab"
)

// Entry is one line of index.jsonl.
type Entry struct {
	PackageID string      `json:"package_id"`
	CardHash  string      `json:"card_hash"`
	Tags      *card.Tags  `json:"tags,omitempty"`
	Keywords  []string    `json:"keywords,omitempty"`
	Status    card.Status `json:"status"`
}

// Snapshot is the whole content of a dataset at one moment. Treat it as
// read-only.
type Snapshot struct {
	Entries []Entry           // one per package, by package id
	Cards   map[string][]byte // canonical bytes by hash; exactly the cards in Entries
	Files   map[string][]byte // the other files by name; no IndexFile

	left map[string]Removal // cards Select saw and left out
}

// Removal says why a package left a dataset.
type Removal struct {
	Status string // removed, yanked, renamed, suspended, deprecated or unlisted
	Reason string // short and plain, at most 200 bytes
}

// Unlisted is the status of a package whose card is fine but no longer matches
// the dataset's query.
const Unlisted = "unlisted"

func (r Removal) check() error {
	switch r.Status {
	case "removed", "yanked", "renamed", "suspended", "deprecated", Unlisted:
	default:
		return fmt.Errorf("unknown status %.40q", r.Status)
	}
	if len(r.Reason) > 200 || !utf8.ValidString(r.Reason) || strings.ContainsFunc(r.Reason, unicode.IsControl) {
		return errors.New("reason must be at most 200 bytes of plain text")
	}
	return nil
}

// change is one line of changes.jsonl.
type change struct {
	Op        string `json:"op"`
	PackageID string `json:"package_id"`
	Card      string `json:"card,omitempty"`
	Status    string `json:"status,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

const (
	opUpsert    = "upsert"
	opTombstone = "tombstone"
)

// Select builds the dataset's current content from every card in the registry
// and the files to ship with them, by name. Signals may cover any packages;
// only those in the dataset are kept. A private card that matches a public
// dataset is an error, so a mistake can't publish it. So is a card in a company's
// dataset that isn't the company's: clients refuse it (spec section 16.6).
// A vocabulary file that a client couldn't read in full is an error.
func (d *Definition) Select(cards []*card.Card, files map[string][]byte) (*Snapshot, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	q, err := ParseQuery(d.Query)
	if err != nil {
		return nil, err
	}
	for name, data := range files {
		if !slices.Contains(extraFiles, name) {
			return nil, fmt.Errorf("dataset: unexpected file %.100q", name)
		}
		if err := vocab.Check(name, data); err != nil {
			return nil, fmt.Errorf("dataset: %w", err)
		}
	}
	s := &Snapshot{Cards: map[string][]byte{}, Files: maps.Clone(files), left: map[string]Removal{}}
	if s.Files == nil {
		s.Files = map[string][]byte{}
	}
	seen := map[string]bool{}
	for _, c := range cards {
		if ps := c.Validate(); len(ps) > 0 {
			return nil, fmt.Errorf("dataset: card %.100q: %v", c.PackageID, ps[0])
		}
		if seen[c.PackageID] {
			return nil, fmt.Errorf("dataset: two cards for %s", c.PackageID)
		}
		seen[c.PackageID] = true
		if !d.includes(c.Status) {
			r := Removal{Status: string(c.Status), Reason: "status is " + string(c.Status)}
			if c.Status == card.StatusActive {
				r.Status = Unlisted
			}
			s.left[c.PackageID] = r
			continue
		}
		if !q.Match(c) {
			s.left[c.PackageID] = Removal{Unlisted, "no longer matches the dataset's query"}
			continue
		}
		id, err := card.ParseID(c.PackageID)
		if err != nil {
			return nil, err
		}
		if (id.Company != "" || c.Upstream != "") && d.Visibility != Private {
			return nil, fmt.Errorf("dataset: private card %s matches public dataset %s", c.PackageID, d.ID)
		}
		if company, _, _ := ParseID(d.ID); id.Company != company {
			return nil, fmt.Errorf("dataset: card %s matches dataset %s, which may hold only ids that start with %s:", c.PackageID, d.ID, company)
		}
		b, err := c.Canonical()
		if err != nil {
			return nil, err
		}
		h := hashHex(b)
		e, err := entryOf(h, b)
		if err != nil {
			return nil, err
		}
		s.Cards[h] = b
		s.Entries = append(s.Entries, e)
	}
	return s, s.normalize()
}

// entryOf reads the index entry of a card from its stored bytes.
func entryOf(hash string, raw []byte) (Entry, error) {
	if len(raw) > card.MaxSize {
		return Entry{}, fmt.Errorf("dataset: card %s is larger than %d bytes", hash, card.MaxSize)
	}
	c, err := card.DecodeKnown(raw)
	if err != nil {
		return Entry{}, err
	}
	if _, err := card.ParseID(c.PackageID); err != nil {
		return Entry{}, fmt.Errorf("dataset: card %s: %w", hash, err)
	}
	return Entry{PackageID: c.PackageID, CardHash: hash, Tags: c.Tags, Keywords: c.Keywords, Status: c.Status}, nil
}

// normalize sorts the entries and reduces the signals to the packages present.
func (s *Snapshot) normalize() error {
	slices.SortFunc(s.Entries, func(a, b Entry) int { return strings.Compare(a.PackageID, b.PackageID) })
	raw, ok := s.Files[SignalsFile]
	if !ok {
		return nil
	}
	in := make(map[string]bool, len(s.Entries))
	for _, e := range s.Entries {
		in[e.PackageID] = true
	}
	lines := map[string][]byte{}
	seen := map[string]bool{}
	err := eachLine(raw, func(line []byte) error {
		var v struct {
			PackageID string `json:"package_id"`
		}
		if err := json.Unmarshal(line, &v); err != nil {
			return err
		}
		if v.PackageID == "" || seen[v.PackageID] {
			return fmt.Errorf("missing or repeated package_id %.100q", v.PackageID)
		}
		seen[v.PackageID] = true
		if !in[v.PackageID] {
			return nil
		}
		var b bytes.Buffer
		if err := json.Compact(&b, line); err != nil {
			return err
		}
		b.WriteByte('\n')
		lines[v.PackageID] = b.Bytes()
		return nil
	})
	if err != nil {
		return fmt.Errorf("dataset: %s: %w", SignalsFile, err)
	}
	out := []byte{}
	for _, id := range slices.Sorted(maps.Keys(lines)) {
		out = append(out, lines[id]...)
	}
	s.Files[SignalsFile] = out
	return nil
}

// eachLine calls f for every line that is not empty.
func eachLine(data []byte, f func(line []byte) error) error {
	n := 0
	for line := range bytes.Lines(data) {
		n++
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		if err := f(line); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
	}
	return nil
}

func jsonl[T any](items []T) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	for _, it := range items {
		if err := enc.Encode(it); err != nil {
			return nil, err
		}
	}
	return b.Bytes(), nil
}

// Base builds the base archive. Equal snapshots give identical bytes.
func (s *Snapshot) Base() ([]byte, error) {
	index, err := jsonl(s.Entries)
	if err != nil {
		return nil, err
	}
	files := maps.Clone(s.Files)
	files[IndexFile] = index
	return pack(append([]string{IndexFile}, extraFiles...), archive{files, s.Cards})
}

// ReadBase reads and checks a base archive.
func ReadBase(r io.Reader) (*Snapshot, error) { return readBase(r, defaultLimits) }

func readBase(r io.Reader, lim limits) (*Snapshot, error) {
	a, err := unpack(r, append([]string{IndexFile}, extraFiles...), lim)
	if err != nil {
		return nil, err
	}
	raw, ok := a.files[IndexFile]
	if !ok {
		return nil, corrupt("base has no %s", IndexFile)
	}
	delete(a.files, IndexFile)
	s := &Snapshot{Cards: a.cards, Files: a.files}
	seen, used := map[string]bool{}, map[string]bool{}
	err = eachLine(raw, func(line []byte) error {
		var want Entry
		if err := json.Unmarshal(line, &want); err != nil {
			return err
		}
		b, ok := a.cards[want.CardHash]
		if !ok {
			return errors.New("card is not in the archive")
		}
		// The entry is rebuilt from the card, so the two can't disagree.
		e, err := entryOf(want.CardHash, b)
		if err != nil {
			return err
		}
		if e.PackageID != want.PackageID || seen[e.PackageID] {
			return fmt.Errorf("wrong or repeated package %.100q", want.PackageID)
		}
		seen[e.PackageID], used[e.CardHash] = true, true
		s.Entries = append(s.Entries, e)
		return nil
	})
	if err != nil {
		return nil, corrupt("%s: %v", IndexFile, err)
	}
	if len(used) != len(a.cards) {
		return nil, corrupt("base has cards that are not in its index")
	}
	if err := s.normalize(); err != nil {
		return nil, corrupt("%v", err)
	}
	return s, nil
}

// Delta builds the cumulative delta that turns base into cur. It always starts
// from the base, never from an earlier delta. gone explains packages that left;
// one it doesn't mention gets the reason Select found, or else "removed".
//
// Signals, gaps, shared packages and surveys are sent whole. Vocabulary files
// are sent when they changed. A file in the base must also be in cur: a delta
// can empty a file but not delete it.
func Delta(base, cur *Snapshot, gone map[string]Removal) ([]byte, error) {
	a := archive{files: map[string][]byte{}, cards: map[string][]byte{}}
	for name := range base.Files {
		if _, ok := cur.Files[name]; !ok {
			return nil, fmt.Errorf("dataset: the base has %s but the current content does not", name)
		}
	}
	for name, data := range cur.Files {
		old, had := base.Files[name]
		if strings.HasSuffix(name, ".jsonl") || !had || !bytes.Equal(old, data) {
			a.files[name] = data
		}
	}
	was := map[string]string{}
	for _, e := range base.Entries {
		was[e.PackageID] = e.CardHash
	}
	var changes []change
	for _, e := range cur.Entries {
		if was[e.PackageID] != e.CardHash {
			changes = append(changes, change{Op: opUpsert, PackageID: e.PackageID, Card: e.CardHash})
			a.cards[e.CardHash] = cur.Cards[e.CardHash]
		}
		delete(was, e.PackageID)
	}
	for id := range was {
		r, ok := gone[id]
		if !ok {
			r, ok = cur.left[id]
		}
		if !ok {
			r = Removal{"removed", "no longer in the registry"}
		}
		if err := r.check(); err != nil {
			return nil, fmt.Errorf("dataset: removal of %s: %w", id, err)
		}
		changes = append(changes, change{Op: opTombstone, PackageID: id, Status: r.Status, Reason: r.Reason})
	}
	slices.SortFunc(changes, func(a, b change) int { return strings.Compare(a.PackageID, b.PackageID) })
	var err error
	if a.files[changesFile], err = jsonl(changes); err != nil {
		return nil, err
	}
	return pack(append([]string{changesFile}, extraFiles...), a)
}

// Apply reads a delta archive and returns the content it leads to. s must be
// the content of the delta's base. s itself doesn't change.
func (s *Snapshot) Apply(delta io.Reader) (*Snapshot, error) { return s.apply(delta, defaultLimits) }

func (s *Snapshot) apply(delta io.Reader, lim limits) (*Snapshot, error) {
	a, err := unpack(delta, append([]string{changesFile}, extraFiles...), lim)
	if err != nil {
		return nil, err
	}
	raw, ok := a.files[changesFile]
	if !ok {
		return nil, corrupt("delta has no %s", changesFile)
	}
	delete(a.files, changesFile)

	entries := make(map[string]Entry, len(s.Entries))
	for _, e := range s.Entries {
		entries[e.PackageID] = e
	}
	seen, used := map[string]bool{}, map[string]bool{}
	err = eachLine(raw, func(line []byte) error {
		var c change
		if err := json.Unmarshal(line, &c); err != nil {
			return err
		}
		if c.PackageID == "" || seen[c.PackageID] {
			return fmt.Errorf("missing or repeated package %.100q", c.PackageID)
		}
		seen[c.PackageID] = true
		switch c.Op {
		case opUpsert:
			b, ok := a.cards[c.Card]
			if !ok {
				return errors.New("card is not in the archive")
			}
			e, err := entryOf(c.Card, b)
			if err != nil {
				return err
			}
			if e.PackageID != c.PackageID {
				return fmt.Errorf("card is for %s, not %.100q", e.PackageID, c.PackageID)
			}
			entries[c.PackageID] = e
			used[c.Card] = true
		case opTombstone:
			delete(entries, c.PackageID)
		default:
			return fmt.Errorf("unknown op %.40q", c.Op)
		}
		return nil
	})
	if err != nil {
		return nil, corrupt("%s: %v", changesFile, err)
	}
	if len(used) != len(a.cards) {
		return nil, corrupt("delta has cards that no change names")
	}

	out := &Snapshot{Cards: make(map[string][]byte, len(entries)), Files: maps.Clone(s.Files)}
	maps.Copy(out.Files, a.files)
	for _, e := range entries {
		b, ok := a.cards[e.CardHash]
		if !ok {
			b = s.Cards[e.CardHash]
		}
		out.Cards[e.CardHash] = b
		out.Entries = append(out.Entries, e)
	}
	if err := out.normalize(); err != nil {
		return nil, corrupt("%v", err)
	}
	return out, nil
}

// Compact flattens a base and its current delta into the next base archive.
// delta may be nil. Card bytes are carried over as they are.
func Compact(base, delta io.Reader) ([]byte, error) {
	s, err := ReadBase(base)
	if err != nil {
		return nil, err
	}
	if delta != nil {
		if s, err = s.Apply(delta); err != nil {
			return nil, err
		}
	}
	return s.Base()
}
