package index

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
)

var hashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ReadCard reads a card from home/cards and verifies its bytes against its hash.
// It refuses a card whose id, kind, status or stage this version doesn't know:
// showing one as if it were an ordinary active package could be unsafe. Other
// text in the card is untrusted and unchecked.
func ReadCard(home, hash string) (*card.Card, error) {
	if !hashRE.MatchString(hash) {
		return nil, errors.New("the card hash is not a SHA-256")
	}
	f, err := os.Open(filepath.Join(home, "cards", hash+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("the card file is missing")
	} else if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, card.MaxInput+1))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != hash {
		return nil, errors.New("the card's bytes do not match its hash")
	}
	c, err := card.DecodeKnown(data)
	if err != nil {
		// The error can quote the card, and callers print reasons as their own words.
		return nil, errors.New("the card can't be decoded")
	}
	return c, accept(c)
}

// readLocal reads a card made on this machine. It has no published hash, so the
// one returned only tells one version of the file from another.
func readLocal(dir, id string) (l *home.LocalCard, hash string, err error) {
	l, err = home.ReadLocal(dir, id)
	if err != nil {
		return nil, "", errors.New("the local card can't be read")
	}
	if hash, err = l.Card.Hash(); err != nil {
		return nil, "", err
	}
	return l, hash, accept(l.Card)
}

// accept fills in a card's defaults and refuses one that this version can't
// present safely.
func accept(c *card.Card) error {
	if c.Schema != card.SchemaVersion {
		return fmt.Errorf("the card has schema %d, which this version can't read", c.Schema)
	}
	if c.Kind == "" {
		c.Kind = card.KindPackage
	}
	id, err := card.ParseID(c.PackageID)
	if err != nil {
		return err
	}
	if id.Kind != c.Kind {
		return errors.New("the card's kind does not match its id")
	}
	if statusRank(c.Status) < 0 {
		return errors.New("the card has an unknown status")
	}
	switch {
	case c.BuiltIn():
		c.Stage = ""
	case c.Stage == "":
		c.Stage = card.StageEstablished
	case c.Stage != card.StageEstablished && c.Stage != card.StageIncubating:
		return errors.New("the card has an unknown stage")
	}
	return nil
}

// statusRank orders statuses from the least to the most restrictive. An unknown
// status is -1.
func statusRank(s card.Status) int {
	for i, k := range []card.Status{card.StatusActive, card.StatusDeprecated, card.StatusSuspended, card.StatusYanked, card.StatusRemoved} {
		if s == k {
			return i
		}
	}
	return -1
}

// Company returns the prefix of a company's private package id, or "".
func Company(id string) string {
	p, err := card.ParseID(id)
	if err != nil {
		return ""
	}
	return p.Company
}

// guidanceState returns where a card's guidance came from ("none" without any)
// and whether it was written for an older release than the card's.
func guidanceState(c *card.Card) (source string, stale bool) {
	g := c.Guidance
	if g == nil || len(g.UseWhen)+len(g.AvoidWhen)+len(g.Alternatives)+len(g.Pitfalls) == 0 && g.Integration == nil {
		return "none", false
	}
	switch g.Source {
	case card.SourceRepo, card.SourceMaintainer, card.SourceEvaluator:
		source = string(g.Source)
	default:
		source = "unknown"
	}
	if c.Release != nil && g.WrittenForRelease != "" && g.WrittenForRelease != c.Release.Tag {
		stale = CompareVersions(g.WrittenForRelease, c.Release.Tag) <= 0
	}
	return source, stale
}

// CompareVersions compares two version strings, such as v1.4.2 or 10.15, part
// by part: numbers by value and other text by bytes. Missing parts are zero, so
// 14 equals 14.0. A part after a hyphen makes a pre-release, which is older.
func CompareVersions(a, b string) int {
	split := func(s string) ([]string, string) {
		s = strings.TrimPrefix(s, "v")
		s, _, _ = strings.Cut(s, "+")
		main, pre, _ := strings.Cut(s, "-")
		return strings.Split(main, "."), pre
	}
	am, ap := split(a)
	bm, bp := split(b)
	for i := range max(len(am), len(bm)) {
		if c := comparePart(part(am, i), part(bm, i)); c != 0 {
			return c
		}
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	}
	as, bs := strings.Split(ap, "."), strings.Split(bp, ".")
	for i := range min(len(as), len(bs)) {
		if c := comparePart(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}

func part(p []string, i int) string {
	if i < len(p) {
		return p[i]
	}
	return "0"
}

func comparePart(a, b string) int {
	if isDigits(a) && isDigits(b) {
		a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
		if len(a) != len(b) {
			return len(a) - len(b)
		}
	}
	return strings.Compare(a, b)
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

var versionRE = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+~:_-]{0,39}$`)

// PlainVersion reports whether v holds only the characters of a version.
func PlainVersion(v string) bool { return versionRE.MatchString(v) }

// NumericVersion reports whether v starts with a number, so that comparing it
// with another version means something.
func NumericVersion(v string) bool {
	first, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), ".")
	return isDigits(first)
}
