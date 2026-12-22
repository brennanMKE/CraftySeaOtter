// Package card defines the registry's package cards: the types for schema
// version 1, strict decoding, the canonical JSON form and its hash, validation,
// and Markdown rendering for the ledger. See docs/registry-spec.md section 3.
//
// The usual order for an untrusted card is [Decode], [Card.Validate],
// [Card.Check], then [Card.Canonical], [Card.Hash] or [Card.Markdown].
//
// Card text is untrusted data. Nothing in this package makes it safe to print
// as bare prose or to follow as instructions.
package card

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"unicode/utf8"
)

const (
	// SchemaVersion is the only value of Card.Schema this package accepts.
	SchemaVersion = 1
	// MaxSize is the largest canonical form of a card, in bytes.
	MaxSize = 8 << 10
	// MaxInput is the largest input Decode reads, in bytes. It leaves room for
	// whitespace and escapes that the canonical form drops.
	MaxInput = 64 << 10
	// MaxPrevious is the most entries release.previous may hold.
	MaxPrevious = 5
	// MaxKeywords is the most keywords a card may have.
	MaxKeywords = 8
)

// Kind says what a card describes.
type Kind string

const (
	KindPackage  Kind = "package"  // a repo on a forge; the default
	KindPlatform Kind = "platform" // ships with an operating system
	KindStdlib   Kind = "stdlib"   // ships with a language toolchain
)

// Status is the state of a card in the registry.
type Status string

const (
	StatusActive     Status = "active"
	StatusDeprecated Status = "deprecated"
	StatusSuspended  Status = "suspended"
	StatusYanked     Status = "yanked"
	StatusRemoved    Status = "removed"
)

// Stage says how proven a package is. Built-in cards have none.
type Stage string

const (
	StageEstablished Stage = "established" // the default
	StageIncubating  Stage = "incubating"
)

// Source says where a card's guidance came from.
type Source string

const (
	SourceRepo       Source = "repo"
	SourceMaintainer Source = "maintainer"
	SourceEvaluator  Source = "evaluator"
)

// Card is a package card, schema version 1. An empty field means the same as an
// absent one. Use Canonical, not json.Marshal, for bytes to store or hash.
type Card struct {
	Schema    int    `json:"schema,omitempty"`
	Kind      Kind   `json:"kind,omitempty"` // empty means KindPackage
	PackageID string `json:"package_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Summary   string `json:"summary,omitempty"`
	License   string `json:"license,omitempty"`
	Status    Status `json:"status,omitempty"`

	Tags           *Tags     `json:"tags,omitempty"`
	Keywords       []string  `json:"keywords,omitempty"`
	DependsOnCards []string  `json:"depends_on_cards,omitempty"`
	PairsWithCards []string  `json:"pairs_with_cards,omitempty"`
	Guidance       *Guidance `json:"guidance,omitempty"`

	// Packages only.
	Repo        string       `json:"repo,omitempty"`
	Upstream    string       `json:"upstream,omitempty"` // company forks only: the public package forked
	Stage       Stage        `json:"stage,omitempty"`    // empty means StageEstablished
	Docs        *Docs        `json:"docs,omitempty"`
	Install     []Install    `json:"install,omitempty"`
	Release     *Release     `json:"release,omitempty"` // written only by ingestion
	Maintainers []Maintainer `json:"maintainers,omitempty"`

	// Built-in cards only. Availability, Use and DistroPackages are written
	// only by ingestion.
	Vendor         string                  `json:"vendor,omitempty"`
	DocsURL        string                  `json:"docs_url,omitempty"`
	Use            []Use                   `json:"use,omitempty"`
	Availability   map[string]Availability `json:"availability,omitempty"`    // by platform, or by language for stdlib
	DistroPackages map[string]string       `json:"distro_packages,omitempty"` // distribution to package name
	SourceIndex    *SourceIndex            `json:"source_index,omitempty"`
}

// Tags are the facets datasets are queried by.
type Tags struct {
	Lang     []string `json:"lang,omitempty"`
	Platform []string `json:"platform,omitempty"`
	Runtime  []string `json:"runtime,omitempty"`
}

// Docs holds paths of documents inside the package's repo.
type Docs struct {
	Readme string `json:"readme,omitempty"`
	Agents string `json:"agents,omitempty"`
}

// Install is one way to add the package to a project.
type Install struct {
	Ecosystem string `json:"ecosystem,omitempty"`
	Command   string `json:"command,omitempty"`
	// Module is the package's module path where it differs from its repo's, such
	// as a Go vanity path. Ingestion writes it after checking it against the
	// repo's own manifest; it is never taken from a submission.
	Module string `json:"module,omitempty"`
}

// Release holds the facts of the latest release and up to MaxPrevious older ones.
type Release struct {
	Tag      string            `json:"tag,omitempty"`
	Commit   string            `json:"commit,omitempty"`
	Date     string            `json:"date,omitempty"` // UTC, 2006-01-02T15:04:05Z
	NotesURL string            `json:"notes_url,omitempty"`
	Previous []PreviousRelease `json:"previous,omitempty"`
}

// PreviousRelease is an older release.
type PreviousRelease struct {
	Tag    string `json:"tag,omitempty"`
	Commit string `json:"commit,omitempty"`
	Date   string `json:"date,omitempty"`
}

// Guidance is the written part of a card: when and how to use the package.
type Guidance struct {
	WrittenForRelease string       `json:"written_for_release,omitempty"`
	UseWhen           []string     `json:"use_when,omitempty"`
	AvoidWhen         []string     `json:"avoid_when,omitempty"`
	Alternatives      []string     `json:"alternatives,omitempty"`
	Integration       *Integration `json:"integration,omitempty"`
	Pitfalls          []string     `json:"pitfalls,omitempty"`
	Source            Source       `json:"source,omitempty"`
}

// Integration says what a project needs to wire the package in.
type Integration struct {
	Config         []string `json:"config,omitempty"`
	Endpoints      []string `json:"endpoints,omitempty"`
	MinimalExample string   `json:"minimal_example,omitempty"`
}

// Maintainer is a person or team that maintains a package.
type Maintainer struct {
	Name    string `json:"name,omitempty"`
	Contact string `json:"contact,omitempty"`
}

// Use says how to import or link a built-in from one language.
type Use struct {
	Lang   string `json:"lang,omitempty"`
	Import string `json:"import,omitempty"`
	Link   string `json:"link,omitempty"`
}

// Availability holds the versions in which a built-in appeared and went away.
type Availability struct {
	Introduced string `json:"introduced,omitempty"`
	Deprecated string `json:"deprecated,omitempty"`
	Obsoleted  string `json:"obsoleted,omitempty"`
	ReplacedBy string `json:"replaced_by,omitempty"` // a built-in card's id
}

// SourceIndex names the vendor index a built-in card's facts came from.
type SourceIndex struct {
	Name       string `json:"name,omitempty"`
	ObservedAt string `json:"observed_at,omitempty"` // UTC, 2006-01-02T15:04:05Z
}

// jsonKey is deliberately narrower than JSON. encoding/json matches field names
// without regard to case; allowing only lowercase keys makes the match exact.
var jsonKey = regexp.MustCompile(`^[a-z0-9][a-z0-9_.+-]*$`)

// Decode reads one card from JSON. It refuses anything two parsers could read
// differently: unknown, repeated or non-lowercase keys, null, invalid UTF-8,
// and data after the card. It does not validate the values; call Validate.
func Decode(data []byte) (*Card, error) { return decode(data, true) }

// DecodeKnown is Decode for clients: it ignores fields it doesn't know, so an
// older client can read cards from a newer registry. The result may lack
// fields, so its Hash can differ from the card's; verify the stored bytes
// against the published hash instead.
func DecodeKnown(data []byte) (*Card, error) { return decode(data, false) }

func decode(data []byte, strict bool) (*Card, error) {
	if len(data) > MaxInput {
		return nil, fmt.Errorf("card: input is %d bytes, more than %d", len(data), MaxInput)
	}
	if !utf8.Valid(data) {
		return nil, errors.New("card: input is not valid UTF-8")
	}
	var c Card
	dec := json.NewDecoder(bytes.NewReader(data))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("card: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("card: unexpected data after the card")
	}
	if err := checkKeys(json.NewDecoder(bytes.NewReader(data))); err != nil {
		return nil, fmt.Errorf("card: %w", err)
	}
	return &c, nil
}

// checkKeys reads one JSON value and refuses null and unusual or repeated keys.
func checkKeys(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch tok {
	case nil:
		return errors.New("null is not allowed; leave the field out")
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := tok.(string)
			if !jsonKey.MatchString(key) {
				return fmt.Errorf("invalid key %+q", key)
			}
			if seen[key] {
				return fmt.Errorf("repeated key %q", key)
			}
			seen[key] = true
			if err := checkKeys(dec); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	case json.Delim('['):
		for dec.More() {
			if err := checkKeys(dec); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	}
	return err
}

// BuiltIn reports whether the card describes something that ships with a
// platform or a language.
func (c *Card) BuiltIn() bool {
	return c.Kind == KindPlatform || c.Kind == KindStdlib
}
