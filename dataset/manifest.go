package dataset

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"time"
)

// Lifetime is how long a manifest is valid after it is generated. The nightly
// build signs every manifest again even when nothing changed.
const Lifetime = 7 * 24 * time.Hour

const maxManifest = 64 << 10

var (
	// ErrSignature means no trusted key signed the manifest.
	ErrSignature = errors.New("dataset: manifest is not signed by a trusted key")
	// ErrWrongDataset means the manifest is for another dataset.
	ErrWrongDataset = errors.New("dataset: manifest is for another dataset")
	// ErrRollback means the manifest is older than one already accepted.
	ErrRollback = errors.New("dataset: manifest is older than one already accepted")
	// ErrExpired means the newest manifest available has expired. The source has
	// probably stopped updating.
	ErrExpired = errors.New("dataset: manifest has expired")
)

// Manifest names a dataset's current base and delta. The JSON fields of the
// three types are declared in key order, which makes json.Marshal canonical;
// keep them so.
type Manifest struct {
	Base        BaseRef   `json:"base"`
	CardCount   int       `json:"card_count"` // cards after the delta is applied
	Dataset     string    `json:"dataset"`
	Delta       *DeltaRef `json:"delta,omitempty"` // nil just after a base build
	ExpiresAt   time.Time `json:"expires_at"`
	GeneratedAt time.Time `json:"generated_at"`
	Serial      int64     `json:"serial"` // increases across all datasets
}

// BaseRef locates a base archive.
type BaseRef struct {
	Bytes  int64  `json:"bytes"`
	ID     string `json:"id"`
	Path   string `json:"path"` // relative to the dataset root
	SHA256 string `json:"sha256"`
}

// DeltaRef locates a delta archive.
type DeltaRef struct {
	Bytes  int64  `json:"bytes"`
	Path   string `json:"path"`
	Seq    int    `json:"seq"`
	SHA256 string `json:"sha256"`
}

// NewBaseRef describes a base archive at its standard path.
func NewBaseRef(dataset, id string, archive []byte) BaseRef {
	return BaseRef{int64(len(archive)), id, BasePath(dataset, id), hashHex(archive)}
}

// NewDeltaRef describes a delta archive at its standard path. seq starts at 1
// for each base.
func NewDeltaRef(dataset, baseID string, seq int, archive []byte) *DeltaRef {
	return &DeltaRef{int64(len(archive)), DeltaPath(dataset, baseID, seq), seq, hashHex(archive)}
}

// NewManifest fills in a manifest that is valid for Lifetime from now.
func NewManifest(dataset string, serial int64, now time.Time, cardCount int, base BaseRef, delta *DeltaRef) Manifest {
	now = now.UTC().Truncate(time.Second)
	return Manifest{
		Base: base, CardCount: cardCount, Dataset: dataset, Delta: delta,
		ExpiresAt: now.Add(Lifetime), GeneratedAt: now, Serial: serial,
	}
}

var pathRE = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

func (m *Manifest) check() error {
	if err := checkID(m.Dataset); err != nil {
		return err
	}
	ref := func(path, sum string, size int64) error {
		if !fs.ValidPath(path) || !pathRE.MatchString(path) || path == "." {
			return fmt.Errorf("dataset: manifest: invalid path %.100q", path)
		}
		if !hashRE.MatchString(sum) {
			return errors.New("dataset: manifest: invalid sha256")
		}
		if size <= 0 || size > maxArchive {
			return fmt.Errorf("dataset: manifest: invalid size %d", size)
		}
		return nil
	}
	if !baseIDRE.MatchString(m.Base.ID) {
		return fmt.Errorf("dataset: manifest: invalid base id %.80q", m.Base.ID)
	}
	if err := ref(m.Base.Path, m.Base.SHA256, m.Base.Bytes); err != nil {
		return err
	}
	if m.Delta != nil {
		if m.Delta.Seq < 1 {
			return errors.New("dataset: manifest: delta seq must be at least 1")
		}
		if err := ref(m.Delta.Path, m.Delta.SHA256, m.Delta.Bytes); err != nil {
			return err
		}
	}
	if m.Serial < 1 || m.CardCount < 0 {
		return errors.New("dataset: manifest: invalid serial or card_count")
	}
	if m.GeneratedAt.IsZero() || !m.ExpiresAt.After(m.GeneratedAt) {
		return errors.New("dataset: manifest: expires_at must follow generated_at")
	}
	return nil
}

// A signed manifest is the canonical JSON with one more field at the very end:
//
//	{...,"signature":"<base64>"}
//
// The signature covers the exact bytes before that field, plus the closing
// brace. "signature" sorts last, so the whole file is canonical too. A verifier
// cuts the fixed-length ending off and never re-encodes anything, so fields
// added later don't break older clients.
const (
	sigStart = `,"signature":"`
	sigEnd   = `"}`
)

var sigLen = base64.StdEncoding.EncodedLen(ed25519.SignatureSize)

// Sign returns the signed manifest file. key must hold an Ed25519 key; an
// ed25519.PrivateKey works, and so does a signer backed by a key service.
func Sign(m Manifest, key crypto.Signer) ([]byte, error) {
	m.GeneratedAt = m.GeneratedAt.UTC().Truncate(time.Second)
	m.ExpiresAt = m.ExpiresAt.UTC().Truncate(time.Second)
	if err := m.check(); err != nil {
		return nil, err
	}
	pub, ok := key.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("dataset: signing key is not Ed25519")
	}
	msg, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	sig, err := key.Sign(rand.Reader, msg, crypto.Hash(0))
	if err != nil {
		return nil, fmt.Errorf("dataset: sign: %w", err)
	}
	out := append(msg[:len(msg)-1:len(msg)-1], sigStart...)
	out = base64.StdEncoding.AppendEncode(out, sig)
	out = append(out, sigEnd...)
	if _, err := Open(out, []ed25519.PublicKey{pub}); err != nil {
		return nil, fmt.Errorf("dataset: check after signing: %w", err)
	}
	return out, nil
}

// Open verifies a signed manifest file against the trusted keys and returns the
// manifest. It does not check the dataset, serial or expiry; Sync does.
func Open(file []byte, trusted []ed25519.PublicKey) (*Manifest, error) {
	if len(file) > maxManifest {
		return nil, fmt.Errorf("%w: it is larger than %d bytes", ErrSignature, maxManifest)
	}
	cut := len(file) - len(sigStart) - sigLen - len(sigEnd)
	if cut < 1 || !bytes.HasPrefix(file[cut:], []byte(sigStart)) || !bytes.HasSuffix(file, []byte(sigEnd)) {
		return nil, fmt.Errorf("%w: no signature at the end", ErrSignature)
	}
	start := cut + len(sigStart)
	sig, err := base64.StdEncoding.Strict().DecodeString(string(file[start : start+sigLen]))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSignature, err)
	}
	msg := append(bytes.Clone(file[:cut]), '}')
	ok := false
	for _, k := range trusted {
		ok = ok || len(k) == ed25519.PublicKeySize && ed25519.Verify(k, msg, sig)
	}
	if !ok {
		return nil, ErrSignature
	}
	return parseManifest(msg)
}

// ErrSigned means that a manifest is signed although the source is set up without a
// key. The signature can't be checked, so the config has to change first.
var ErrSigned = errors.New("dataset: manifest is signed, but this source is set up as unsigned")

// unsignedEnd takes the place of the signature in an unsigned manifest, so the file
// itself says that nobody signed it. Open refuses such a file.
const unsignedEnd = `,"unsigned":true}`

// MarshalUnsigned returns the manifest file of a company's dataset without a
// signature (spec section 16.5). Nothing in it proves who wrote it. A public
// dataset is an error.
func MarshalUnsigned(m Manifest) ([]byte, error) {
	m.GeneratedAt = m.GeneratedAt.UTC().Truncate(time.Second)
	m.ExpiresAt = m.ExpiresAt.UTC().Truncate(time.Second)
	if err := m.check(); err != nil {
		return nil, err
	}
	msg, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	out := append(msg[:len(msg)-1:len(msg)-1], unsignedEnd...)
	if _, err := OpenUnsigned(out); err != nil {
		return nil, err
	}
	return out, nil
}

// OpenUnsigned reads a file from MarshalUnsigned. Use it only where the user's own
// config says that the source is unsigned: anyone who can write to the source can
// write such a file. It refuses public datasets, and signed files with ErrSigned.
func OpenUnsigned(file []byte) (*Manifest, error) {
	if len(file) > maxManifest {
		return nil, fmt.Errorf("dataset: manifest is larger than %d bytes", maxManifest)
	}
	var v struct {
		Signature json.RawMessage `json:"signature"`
	}
	if json.Unmarshal(file, &v) == nil && v.Signature != nil {
		return nil, ErrSigned
	}
	msg, ok := bytes.CutSuffix(file, []byte(unsignedEnd))
	if !ok {
		return nil, corrupt("manifest has neither a signature nor the mark of an unsigned one")
	}
	m, err := parseManifest(append(bytes.Clone(msg), '}'))
	if err != nil {
		// The error can quote the file, and nothing vouches for its words.
		return nil, corrupt("the unsigned manifest is not valid")
	}
	if company, _, _ := ParseID(m.Dataset); company == "" {
		return nil, fmt.Errorf("%w: %s is public, and a public dataset must be signed", ErrSignature, m.Dataset)
	}
	return m, nil
}

func parseManifest(b []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("dataset: manifest: %w", err)
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	return &m, nil
}
