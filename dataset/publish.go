package dataset

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/Kolonnade/Poikile/store"
)

// Release is what one publish writes.
type Release struct {
	Manifest []byte            // from Sign
	Base     []byte            // the base archive; nil if it is already published
	Delta    []byte            // the delta archive; nil if there is none or it is already published
	Cards    map[string][]byte // card versions to publish on their own, by hash
	Private  bool              // the dataset is private, so shared caches must not keep it
	// ReplacesUnsigned lets a signed manifest replace an unsigned one, for a company
	// that starts to sign. The old serial then doesn't count: whoever could write to
	// the bucket could have chosen it to block the signer.
	ReplacesUnsigned bool
}

// ErrConflict means an immutable path already holds different bytes.
var ErrConflict = errors.New("dataset: a different object is already published at this path")

// Publish writes a release to a bucket. Cards and archives are created and
// never overwritten: an identical object already there is fine, a different one
// is ErrConflict. The manifest is written last, after every file it names is
// known to be there, so a reader never sees a manifest that points at nothing.
//
// The manifest must be signed by one of the trusted keys and must not be older
// than the one it replaces. That check is not atomic: run one publisher per
// dataset. When rotating keys, keep the old key in trusted for the first
// publish with the new one.
func Publish(ctx context.Context, p store.Provider, bucket string, trusted []ed25519.PublicKey, r Release) error {
	m, err := Open(r.Manifest, trusted)
	if err != nil {
		return err
	}
	return publish(ctx, p, bucket, m, r, func(old []byte) (*Manifest, error) {
		prev, err := Open(old, trusted)
		if err != nil && r.ReplacesUnsigned {
			if prev, err = OpenUnsigned(old); err == nil {
				prev.Serial = 0
			}
		}
		return prev, err
	})
}

// PublishUnsigned is Publish for a manifest from MarshalUnsigned. A signed manifest
// is replaced only if one of the old keys signed it, for a company that stops
// signing.
func PublishUnsigned(ctx context.Context, p store.Provider, bucket string, old []ed25519.PublicKey, r Release) error {
	m, err := OpenUnsigned(r.Manifest)
	if err != nil {
		return err
	}
	if !r.Private {
		return errors.New("dataset: publish: only a private dataset can be unsigned")
	}
	return publish(ctx, p, bucket, m, r, func(file []byte) (*Manifest, error) {
		prev, err := OpenUnsigned(file)
		if errors.Is(err, ErrSigned) {
			prev, err = Open(file, old)
		}
		return prev, err
	})
}

// publish writes a release whose manifest m has been checked. open reads the one it
// replaces.
func publish(ctx context.Context, p store.Provider, bucket string, m *Manifest, r Release, open func([]byte) (*Manifest, error)) error {
	if err := checkSerial(ctx, p, bucket, open, m, r.Manifest); err != nil {
		return err
	}
	immutable, brief := "public, max-age=31536000, immutable", "public, max-age=300"
	if r.Private {
		immutable, brief = "private, max-age=31536000, immutable", "private, max-age=300"
	}
	for _, h := range slices.Sorted(maps.Keys(r.Cards)) {
		if hashHex(r.Cards[h]) != h {
			return corrupt("card %.64q does not match its hash", h)
		}
	}
	if m.Delta == nil && r.Delta != nil {
		return errors.New("dataset: publish: the manifest names no delta")
	}
	if r.Base != nil && hashHex(r.Base) != m.Base.SHA256 {
		return corrupt("the base is not the one the manifest names")
	}
	if r.Delta != nil && hashHex(r.Delta) != m.Delta.SHA256 {
		return corrupt("the delta is not the one the manifest names")
	}

	for _, h := range slices.Sorted(maps.Keys(r.Cards)) {
		if err := create(ctx, p, bucket, CardPath(h), r.Cards[h], h, "application/json", immutable); err != nil {
			return err
		}
	}
	archive := func(path, sum string, data []byte) error {
		if data == nil {
			return verifyObject(ctx, p, bucket, path, sum)
		}
		return create(ctx, p, bucket, path, data, sum, "application/zstd", immutable)
	}
	if err := archive(m.Base.Path, m.Base.SHA256, r.Base); err != nil {
		return err
	}
	if m.Delta != nil {
		if err := archive(m.Delta.Path, m.Delta.SHA256, r.Delta); err != nil {
			return err
		}
	}
	return p.Put(ctx, bucket, ManifestPath(m.Dataset), bytes.NewReader(r.Manifest), store.ObjectInfo{
		ContentType: "application/json", Size: int64(len(r.Manifest)), CacheControl: brief, SHA256: hashHex(r.Manifest),
	})
}

func checkSerial(ctx context.Context, p store.Provider, bucket string, open func([]byte) (*Manifest, error), m *Manifest, raw []byte) error {
	body, _, err := p.Get(ctx, bucket, ManifestPath(m.Dataset))
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	defer body.Close()
	old, err := io.ReadAll(io.LimitReader(body, maxManifest+1))
	if err != nil {
		return err
	}
	prev, err := open(old)
	if err != nil {
		return fmt.Errorf("dataset: publish: the manifest being replaced: %w", err)
	}
	if m.Serial < prev.Serial || m.Serial == prev.Serial && !bytes.Equal(raw, old) {
		return fmt.Errorf("%w: publishing serial %d over %d", ErrRollback, m.Serial, prev.Serial)
	}
	return nil
}

func create(ctx context.Context, p store.Provider, bucket, key string, data []byte, sum, contentType, cache string) error {
	err := p.Create(ctx, bucket, key, bytes.NewReader(data), store.ObjectInfo{
		ContentType: contentType, Size: int64(len(data)), CacheControl: cache, SHA256: sum,
	})
	if errors.Is(err, store.ErrExists) {
		return verifyObject(ctx, p, bucket, key, sum)
	}
	if err != nil {
		return fmt.Errorf("dataset: publish %s: %w", key, err)
	}
	return nil
}

// verifyObject checks that key holds an object with this hash.
func verifyObject(ctx context.Context, p store.Provider, bucket, key, sum string) error {
	body, info, err := p.Get(ctx, bucket, key)
	if err != nil {
		return fmt.Errorf("dataset: publish %s: %w", key, err)
	}
	defer body.Close()
	have := info.SHA256
	if have == "" { // stored without one
		h := sha256.New()
		if _, err := io.Copy(h, body); err != nil {
			return err
		}
		have = hex.EncodeToString(h.Sum(nil))
	}
	if have != sum {
		return fmt.Errorf("%w: %s", ErrConflict, key)
	}
	return nil
}
