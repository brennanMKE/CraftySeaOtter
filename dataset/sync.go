package dataset

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Layout under the client's root directory (spec section 8.1):
//
//	cards/<sha256>.json      shared by all datasets
//	datasets/<id>/           manifest.json, index.jsonl, signals.jsonl, ...
//	datasets/<company>+<name>/   the same for a company's <company>/<name>
//	datasets/<id>/base.tar.zst   the verified base, kept so that a later delta
//	                             applies to it without another download
//	tmp/                     work in progress; safe to delete between syncs
const (
	manifestFile = "manifest.json"
	baseFile     = "base.tar.zst"
)

// folder is the name of a dataset's directory. It is one level deep for every id,
// so that replacing the public dataset acme can't touch the company's acme/platform.
// An id can't hold a plus sign.
func folder(id string) string { return strings.Replace(id, "/", "+", 1) }

// Path returns the directory of an installed dataset. id must be valid.
func Path(root, id string) string { return filepath.Join(root, "datasets", folder(id)) }

// Installed lists the ids of the datasets that have been synced to root, sorted.
func Installed(root string) ([]string, error) {
	dirs, err := os.ReadDir(filepath.Join(root, "datasets"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var ids []string
	for _, d := range dirs {
		id := strings.Replace(d.Name(), "+", "/", 1)
		if checkID(id) != nil {
			continue // nothing that Sync made
		}
		if _, err := os.Stat(filepath.Join(Path(root, id), IndexFile)); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

// SyncOptions says what to sync and from where.
type SyncOptions struct {
	Root    string              // the client's directory, such as ~/.otto
	Dataset string              // dataset id
	From    Fetcher             // where to read
	Trusted []ed25519.PublicKey // keys allowed to sign manifests
	// Unsigned accepts only manifests without a signature. Set it only because the
	// user's own config says so, never because of what a source sends. It can't be
	// combined with Trusted. The other checks stay, but without a signature they
	// catch mistakes and old copies, not somebody who can write to the source.
	Unsigned bool
	Serial   int64     // highest serial accepted before for this dataset; 0 for none
	Now      time.Time // zero means the current time

	step func(string) error // tests interrupt a sync here
}

func (o SyncOptions) open(file []byte) (*Manifest, error) {
	if o.Unsigned {
		return OpenUnsigned(file)
	}
	return Open(file, o.Trusted)
}

// SyncResult is the outcome of a successful sync.
type SyncResult struct {
	Manifest   *Manifest
	Changed    bool  // the dataset's content changed, so indexes need a rebuild
	Downloaded int64 // archive bytes fetched
}

// Sync brings one dataset up to date. On success, store Manifest.Serial and
// pass it as Serial next time.
//
// On any error the dataset on disk is as it was and still usable; call Status
// to see how old it is. ErrExpired, ErrRollback, ErrSignature and
// ErrWrongDataset say what was wrong with the manifest, ErrCorrupt that a file
// didn't match it.
//
// Two syncs at once are safe: each installs a complete state.
func Sync(ctx context.Context, o SyncOptions) (*SyncResult, error) {
	if err := checkID(o.Dataset); err != nil {
		return nil, err
	}
	if o.Unsigned && len(o.Trusted) > 0 {
		return nil, errors.New("dataset: a source with a key can't be unsigned")
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if o.step == nil {
		o.step = func(string) error { return ctx.Err() }
	}
	if err := recoverSwap(o.Root, o.Dataset); err != nil {
		return nil, err
	}
	dir := Path(o.Root, o.Dataset)

	// The installed manifest counts only if a key trusted today signed it.
	// Otherwise a revoked key's serial could block every later manifest.
	installedRaw, _ := os.ReadFile(filepath.Join(dir, manifestFile))
	installed, err := o.open(installedRaw)
	if err != nil || installed.Dataset != o.Dataset {
		installed = nil
	}

	raw, m, err := fetchManifest(ctx, o, installed, installedRaw)
	if err != nil {
		return nil, err
	}
	res := &SyncResult{Manifest: m}

	tmpRoot := filepath.Join(o.Root, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		return nil, err
	}
	removeStale(tmpRoot, o.Now)
	stage, err := os.MkdirTemp(tmpRoot, "sync-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)

	if installed != nil && sameContent(installed, m) && intact(o.Root, dir, m.CardCount) {
		if bytes.Equal(raw, installedRaw) {
			return res, nil
		}
		next := filepath.Join(stage, manifestFile)
		if err := writeFile(next, raw); err != nil {
			return nil, err
		}
		return res, os.Rename(next, filepath.Join(dir, manifestFile))
	}

	next := filepath.Join(stage, "next")
	if err := os.Mkdir(next, 0o755); err != nil {
		return nil, err
	}
	basePath := filepath.Join(next, baseFile)
	if !reuseBase(filepath.Join(dir, baseFile), basePath, m.Base) {
		if err := download(ctx, o.From, m.Base.Path, basePath, m.Base.SHA256, m.Base.Bytes); err != nil {
			return nil, err
		}
		res.Downloaded += m.Base.Bytes
	}
	s, err := readFrom(basePath, ReadBase)
	if err != nil {
		return nil, err
	}
	if m.Delta != nil {
		if err := o.step("delta"); err != nil {
			return nil, err
		}
		deltaPath := filepath.Join(stage, "delta.tar.zst")
		if err := download(ctx, o.From, m.Delta.Path, deltaPath, m.Delta.SHA256, m.Delta.Bytes); err != nil {
			return nil, err
		}
		res.Downloaded += m.Delta.Bytes
		if s, err = readFrom(deltaPath, s.Apply); err != nil {
			return nil, err
		}
	}
	if len(s.Entries) != m.CardCount {
		return nil, corrupt("dataset has %d cards, but the manifest says %d", len(s.Entries), m.CardCount)
	}

	// Cards go in first. They are named by hash, so extra ones do no harm if
	// the sync stops here.
	if err := o.step("cards"); err != nil {
		return nil, err
	}
	if err := installCards(ctx, o.Root, stage, s.Cards); err != nil {
		return nil, err
	}
	index, err := jsonl(s.Entries)
	if err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(next, IndexFile), index); err != nil {
		return nil, err
	}
	for name, data := range s.Files {
		if err := writeFile(filepath.Join(next, name), data); err != nil {
			return nil, err
		}
	}
	if err := writeFile(filepath.Join(next, manifestFile), raw); err != nil {
		return nil, err
	}
	if err := o.step("swap"); err != nil {
		return nil, err
	}
	if err := swap(o.Root, o.Dataset, next); err != nil {
		return nil, err
	}
	res.Changed = true
	return res, nil
}

func fetchManifest(ctx context.Context, o SyncOptions, installed *Manifest, installedRaw []byte) ([]byte, *Manifest, error) {
	body, err := o.From.Fetch(ctx, ManifestPath(o.Dataset))
	if err != nil {
		return nil, nil, err
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, maxManifest+1))
	if err != nil {
		return nil, nil, fmt.Errorf("dataset: fetch manifest: %w", err)
	}
	m, err := o.open(raw)
	if err != nil {
		return nil, nil, err
	}
	if m.Dataset != o.Dataset {
		return nil, nil, fmt.Errorf("%w: %s, not %s", ErrWrongDataset, m.Dataset, o.Dataset)
	}
	floor := o.Serial
	if installed != nil {
		floor = max(floor, installed.Serial)
		if m.Serial == installed.Serial && !bytes.Equal(raw, installedRaw) {
			return nil, nil, fmt.Errorf("%w: serial %d was used for two manifests", ErrRollback, m.Serial)
		}
	}
	if m.Serial < floor {
		return nil, nil, fmt.Errorf("%w: serial %d, after %d", ErrRollback, m.Serial, floor)
	}
	if !o.Now.Before(m.ExpiresAt) {
		return nil, nil, fmt.Errorf("%w: at %s", ErrExpired, m.ExpiresAt.Format(time.RFC3339))
	}
	return raw, m, nil
}

func sameContent(a, b *Manifest) bool {
	if a.Base.SHA256 != b.Base.SHA256 || (a.Delta == nil) != (b.Delta == nil) || a.CardCount != b.CardCount {
		return false
	}
	return a.Delta == nil || a.Delta.SHA256 == b.Delta.SHA256
}

// intact reports whether the installed index and all its cards are still there
// and undamaged, so that a damaged dataset repairs itself on the next sync.
func intact(root, dir string, count int) bool {
	raw, err := os.ReadFile(filepath.Join(dir, IndexFile))
	if err != nil {
		return false
	}
	n := 0
	err = eachLine(raw, func(line []byte) error {
		var e Entry
		if err := json.Unmarshal(line, &e); err != nil {
			return err
		}
		n++
		b, err := os.ReadFile(cardFile(root, e.CardHash))
		if err != nil {
			return err
		}
		if hashHex(b) != e.CardHash {
			return ErrCorrupt
		}
		return nil
	})
	return err == nil && n == count
}

func cardFile(root, hash string) string {
	return filepath.Join(root, "cards", hash+".json")
}

func readFrom(path string, read func(io.Reader) (*Snapshot, error)) (*Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return read(f)
}

// reuseBase puts the installed base archive at dst if it is the one ref names.
func reuseBase(src, dst string, ref BaseRef) bool {
	f, err := os.Open(src)
	if err != nil {
		return false
	}
	defer f.Close()
	if save(f, dst, ref.SHA256, ref.Bytes) != nil {
		os.Remove(dst)
		return false
	}
	return true
}

func download(ctx context.Context, from Fetcher, path, dst, sum string, size int64) error {
	body, err := from.Fetch(ctx, path)
	if err != nil {
		return err
	}
	defer body.Close()
	if err := save(body, dst, sum, size); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// save copies r to dst and fails unless it has exactly this size and hash. It
// never writes more than size+1 bytes.
func save(r io.Reader, dst, sum string, size int64) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, size+1))
	if err != nil {
		return err
	}
	if n != size {
		return corrupt("size differs from the manifest's %d bytes", size)
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return corrupt("hash differs from the manifest's")
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func writeFile(path string, data []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// installCards adds missing or damaged cards to the shared directory, each by a
// rename. Cards are not flushed one by one; intact catches one lost in a crash.
func installCards(ctx context.Context, root, stage string, cards map[string][]byte) error {
	if err := os.MkdirAll(filepath.Join(root, "cards"), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(stage, "card")
	now := time.Now()
	for hash, data := range cards {
		if err := ctx.Err(); err != nil {
			return err
		}
		dst := cardFile(root, hash)
		if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, data) {
			// Mark it as in use, so a Prune running now leaves it alone.
			if os.Chtimes(dst, now, now) == nil {
				continue
			}
		}
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
	}
	return nil
}

// swap makes next the installed dataset directory. Where the system can
// exchange two directories it is one atomic step. Elsewhere it is two renames,
// and recoverSwap undoes the first if the second never happened.
func swap(root, id, next string) error {
	dir := Path(root, id)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(next, dir)
	}
	if exchange(next, dir) == nil {
		return nil // next now holds the old state; the caller removes it
	}
	return swapByRename(root, id, next)
}

func oldDir(root, id string) string { return filepath.Join(root, "tmp", "old-"+folder(id)) }

func swapByRename(root, id, next string) error {
	dir, old := Path(root, id), oldDir(root, id)
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(dir, old); err != nil {
		return err
	}
	if err := os.Rename(next, dir); err != nil {
		return errors.Join(err, os.Rename(old, dir))
	}
	os.RemoveAll(old) // recoverSwap tries again if this fails
	return nil
}

func recoverSwap(root, id string) error {
	dir, old := Path(root, id), oldDir(root, id)
	if _, err := os.Lstat(old); err != nil {
		return nil
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(old, dir)
	}
	return os.RemoveAll(old)
}

// removeStale deletes what interrupted syncs left behind more than a day ago.
func removeStale(tmp string, now time.Time) {
	entries, _ := os.ReadDir(tmp)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasPrefix(e.Name(), "sync-") && now.Sub(info.ModTime()) > 24*time.Hour {
			os.RemoveAll(filepath.Join(tmp, e.Name()))
		}
	}
}

// State describes an installed dataset.
type State struct {
	Manifest *Manifest
	// Stale is true once the manifest has expired. The data still works
	// offline, but may miss yanks and advisories; tell the user.
	Stale bool
}

// Status reads the state of an installed dataset without the network. The error
// matches fs.ErrNotExist when the dataset isn't installed. It trusts the local
// files, so it needs no keys.
func Status(root, dataset string, now time.Time) (*State, error) {
	if err := checkID(dataset); err != nil {
		return nil, err
	}
	if err := recoverSwap(root, dataset); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(Path(root, dataset), manifestFile))
	if err != nil {
		return nil, err
	}
	m, err := parseManifest(raw)
	if err != nil {
		return nil, err
	}
	return &State{Manifest: m, Stale: !now.Before(m.ExpiresAt)}, nil
}

// InstalledManifest returns the manifest of an installed dataset if one of the
// trusted keys signed it. It uses only local files.
func InstalledManifest(root, dataset string, trusted []ed25519.PublicKey) (*Manifest, error) {
	return installedManifest(root, dataset, func(b []byte) (*Manifest, error) { return Open(b, trusted) })
}

// InstalledUnsignedManifest returns the manifest of an installed dataset if it came
// from an unsigned source. See OpenUnsigned.
func InstalledUnsignedManifest(root, dataset string) (*Manifest, error) {
	return installedManifest(root, dataset, OpenUnsigned)
}

func installedManifest(root, dataset string, open func([]byte) (*Manifest, error)) (*Manifest, error) {
	if err := checkID(dataset); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(Path(root, dataset), manifestFile))
	if err != nil {
		return nil, err
	}
	m, err := open(raw)
	if err != nil {
		return nil, err
	}
	if m.Dataset != dataset {
		return nil, ErrWrongDataset
	}
	return m, nil
}

// Prune deletes cards that no installed dataset uses and that were last written
// or reused before the cutoff, and returns how many. Choose a cutoff at least
// an hour back, so it can't take cards from a sync in progress.
func Prune(root string, before time.Time) (int, error) {
	used := map[string]bool{}
	dirs, err := os.ReadDir(filepath.Join(root, "datasets"))
	if err != nil {
		return 0, err
	}
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(root, "datasets", d.Name(), IndexFile))
		if err != nil {
			return 0, err // better to keep cards than to guess
		}
		err = eachLine(raw, func(line []byte) error {
			var e Entry
			err := json.Unmarshal(line, &e)
			used[e.CardHash] = true
			return err
		})
		if err != nil {
			return 0, fmt.Errorf("dataset: %s: %w", d.Name(), err)
		}
	}
	cards, err := os.ReadDir(filepath.Join(root, "cards"))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range cards {
		hash, ok := strings.CutSuffix(c.Name(), ".json")
		if !ok || !hashRE.MatchString(hash) || used[hash] {
			continue
		}
		info, err := c.Info()
		if err != nil || !info.ModTime().Before(before) {
			continue
		}
		if err := os.Remove(cardFile(root, hash)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
