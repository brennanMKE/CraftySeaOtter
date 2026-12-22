package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store"
	"github.com/Kolonnade/Poikile/upload"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
)

// keyNew writes a new Ed25519 signing key and prints its public half.
func keyNew(args []string, stdout io.Writer) error {
	path, err := parse(flag.NewFlagSet("key new", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if err := outsideGit(path); err != nil {
		return err
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	fmt.Fprintln(stdout, encodeKey(pub))
	return nil
}

func encodeKey(k ed25519.PublicKey) string { return base64.StdEncoding.EncodeToString(k) }

func readKey(path string) (ed25519.PrivateKey, error) {
	if err := outsideGit(path); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by others; its mode must be 0600", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s is not a PEM file", path)
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := k.(ed25519.PrivateKey)
	if err != nil || !ok {
		return nil, fmt.Errorf("%s is not an Ed25519 private key", path)
	}
	return key, nil
}

// buildState is what must survive between builds. It is written before anything
// is published, so that a serial or a seq is never used for two contents, even
// after a crash. Skipped numbers are harmless.
type buildState struct {
	Serial   int64                    `json:"serial"` // the last one used, across all datasets
	Datasets map[string]*datasetState `json:"datasets"`
}

type datasetState struct {
	Base  *dataset.BaseRef  `json:"base,omitempty"` // as last published
	Delta *dataset.DeltaRef `json:"delta,omitempty"`
	Seq   int               `json:"seq"` // the last one used with SeqBase
	// SeqBase is the base id Seq belongs to.
	SeqBase string `json:"seq_base,omitempty"`
}

func datasetBuild(ctx context.Context, args []string, stdout io.Writer, env environment) error {
	fl := flag.NewFlagSet("dataset build", flag.ContinueOnError)
	ledger := fl.String("ledger", "", "")
	out := fl.String("out", "", "")
	keyFile := fl.String("key", "", "")
	oldKey := fl.String("old-public-key", "", "")
	compact := fl.Bool("compact", false, "")
	only := fl.String("only", "", "")
	unsigned := fl.Bool("unsigned", false, "")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	if *ledger == "" || *out == "" || (*keyFile == "") != *unsigned {
		return fmt.Errorf("%w: --ledger, --out and either --key or --unsigned are required", errUsage)
	}
	if err := outsideGit(*out); err != nil {
		return err
	}
	var key ed25519.PrivateKey // nil with --unsigned
	var trusted []ed25519.PublicKey
	if !*unsigned {
		var err error
		if key, err = readKey(*keyFile); err != nil {
			return err
		}
		trusted = append(trusted, key.Public().(ed25519.PublicKey))
	}
	replacesUnsigned := *oldKey == "unsigned"
	if *oldKey != "" && !replacesUnsigned {
		k, err := base64.StdEncoding.DecodeString(*oldKey)
		if err != nil || len(k) != ed25519.PublicKeySize {
			return fmt.Errorf("%w: --old-public-key is not a public key", errUsage)
		}
		trusted = append(trusted, k)
	}
	defs, err := loadDefinitions(filepath.Join(*ledger, "datasets"), *only)
	if err != nil {
		return err
	}
	for _, d := range defs {
		if *unsigned && d.Visibility != dataset.Private {
			return fmt.Errorf("%w: %s is public, and a public dataset must be signed", errUsage, d.ID)
		}
	}
	cards, err := readCards(filepath.Join(*ledger, "cards"))
	if err != nil {
		return err
	}
	builtin, err := readCards(filepath.Join(*ledger, "builtin"))
	if err != nil {
		return err
	}
	cards = append(cards, builtin...)
	files := map[string][]byte{}
	for name, path := range map[string]string{
		dataset.SignalsFile:    signalsName,
		dataset.KeywordsFile:   "vocab/keywords.yaml",
		dataset.ModulesFile:    "vocab/modules.yaml",
		dataset.BlueprintsFile: "vocab/blueprints.yaml",
	} {
		data, err := os.ReadFile(filepath.Join(*ledger, path))
		if *unsigned && errors.Is(err, fs.ErrNotExist) {
			continue // a company's ledger needs no signals or vocabulary of its own
		} else if err != nil {
			return err
		}
		files[name] = data
	}

	root := filepath.Join(*out, "public")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	lock := filepath.Join(*out, "build.lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("another build is running; if not, delete %s", lock)
	} else if err != nil {
		return err
	}
	f.Close()
	defer os.Remove(lock)

	b := &datasetBuilder{
		out: *out, public: dirStore{root}, key: key, trusted: trusted, now: env.now().UTC(), compact: *compact,
		replacesUnsigned: replacesUnsigned,
	}
	if err := b.load(); err != nil {
		return err
	}
	for _, d := range defs {
		cur, err := d.Select(cards, files)
		if err != nil {
			return err
		}
		line, err := b.build(ctx, d, cur)
		if err != nil {
			return fmt.Errorf("%s: %w", d.ID, err)
		}
		fmt.Fprintln(stdout, line)
	}
	if *unsigned {
		return nil
	}
	return b.public.Put(ctx, "", "keys/registry-signing.pub", strings.NewReader(encodeKey(trusted[0])+"\n"), store.ObjectInfo{})
}

func loadDefinitions(dir, only string) ([]*dataset.Definition, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	company, err := filepath.Glob(filepath.Join(dir, "*", "*.yaml")) // <company>/<name>.yaml
	if err != nil {
		return nil, err
	}
	paths = append(paths, company...)
	var defs []*dataset.Definition
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		d, err := dataset.ParseDefinition(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if p != filepath.Join(dir, filepath.FromSlash(d.ID)+".yaml") {
			return nil, fmt.Errorf("%s defines %s", p, d.ID)
		}
		if only == "" || only == d.ID {
			defs = append(defs, d)
		}
	}
	if len(defs) == 0 {
		return nil, fmt.Errorf("no such dataset definition in %s", dir)
	}
	return defs, nil
}

type datasetBuilder struct {
	out     string
	public  dirStore
	key     ed25519.PrivateKey // nil for unsigned datasets
	trusted []ed25519.PublicKey
	now     time.Time
	compact bool
	// replacesUnsigned allows the first signed build over an unsigned one.
	replacesUnsigned bool
	state            buildState
}

func (b *datasetBuilder) load() error {
	b.state = buildState{Datasets: map[string]*datasetState{}}
	data, err := os.ReadFile(filepath.Join(b.out, "state.json"))
	if errors.Is(err, fs.ErrNotExist) {
		// Starting again at serial 1 would be a rollback for every client.
		if _, err := os.Stat(filepath.Join(b.public.root, "datasets")); err == nil {
			return fmt.Errorf("%s has datasets but no state.json; restore it", b.out)
		}
		return nil
	} else if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &b.state); err != nil || b.state.Datasets == nil {
		return fmt.Errorf("%s/state.json is damaged", b.out)
	}
	return nil
}

func (b *datasetBuilder) save() error {
	data, err := json.MarshalIndent(b.state, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(b.out, "state.json"), append(data, '\n'), 0o644)
}

// build publishes one dataset: a base if it has none, or with compact; otherwise
// a delta if the content changed since the last one, or else the same files under
// a new manifest.
func (b *datasetBuilder) build(ctx context.Context, d *dataset.Definition, cur *dataset.Snapshot) (string, error) {
	st := b.state.Datasets[d.ID]
	if st == nil {
		st = &datasetState{}
		b.state.Datasets[d.ID] = st
	}
	rel := dataset.Release{Cards: cur.Cards, Private: d.Visibility == dataset.Private}
	base, delta, count := st.Base, st.Delta, len(cur.Entries)
	var what string
	switch {
	case base == nil:
		data, err := cur.Base()
		if err != nil {
			return "", err
		}
		ref := dataset.NewBaseRef(d.ID, b.baseID(d.ID), data)
		base, delta, rel.Base, what = &ref, nil, data, "new base"
	case b.compact:
		// Compaction uses what is published, not the ledger (spec section 7.2).
		// What is new in the ledger comes with the next delta.
		old, err := b.read(base.Path, base.SHA256)
		if err != nil {
			return "", err
		}
		var change io.Reader
		if delta != nil {
			data, err := b.read(delta.Path, delta.SHA256)
			if err != nil {
				return "", err
			}
			change = bytes.NewReader(data)
		}
		data, err := dataset.Compact(bytes.NewReader(old), change)
		if err != nil {
			return "", err
		}
		merged, err := dataset.ReadBase(bytes.NewReader(data))
		if err != nil {
			return "", err
		}
		count, rel.Cards = len(merged.Entries), merged.Cards
		ref := dataset.NewBaseRef(d.ID, b.baseID(d.ID), data)
		base, delta, rel.Base, what = &ref, nil, data, "compacted base"
	default:
		old, err := b.read(base.Path, base.SHA256)
		if err != nil {
			return "", err
		}
		was, err := dataset.ReadBase(bytes.NewReader(old))
		if err != nil {
			return "", err
		}
		data, err := dataset.Delta(was, cur, nil)
		if err != nil {
			return "", err
		}
		now, err := cur.Base()
		if err != nil {
			return "", err
		}
		what = "unchanged"
		if ref := dataset.NewDeltaRef(d.ID, base.ID, 1, data); delta == nil && !bytes.Equal(now, old) || delta != nil && ref.SHA256 != delta.SHA256 {
			if st.SeqBase != base.ID {
				st.Seq, st.SeqBase = 0, base.ID
			}
			st.Seq++
			delta, rel.Delta, what = dataset.NewDeltaRef(d.ID, base.ID, st.Seq, data), data, "delta"
		}
	}

	b.state.Serial++
	err := b.save()
	if err != nil {
		return "", err
	}
	m := dataset.NewManifest(d.ID, b.state.Serial, b.now, count, *base, delta)
	if b.key == nil {
		if rel.Manifest, err = dataset.MarshalUnsigned(m); err == nil {
			err = dataset.PublishUnsigned(ctx, b.public, "", b.trusted, rel)
		}
	} else if rel.Manifest, err = dataset.Sign(m, b.key); err == nil {
		rel.ReplacesUnsigned = b.replacesUnsigned
		err = dataset.Publish(ctx, b.public, "", b.trusted, rel)
	}
	if err != nil {
		return "", err
	}
	st.Base, st.Delta = base, delta
	if err := b.save(); err != nil {
		return "", err
	}
	line := fmt.Sprintf("%s: %s, serial %d, %d cards, base %s %d bytes", d.ID, what, b.state.Serial, count, base.ID, base.Bytes)
	if delta != nil {
		line += fmt.Sprintf(", delta %d %d bytes", delta.Seq, delta.Bytes)
	}
	return line, nil
}

// baseID names a base after the month. A second base in one month gets a number.
func (b *datasetBuilder) baseID(id string) string {
	month := b.now.Format("2006-01")
	name := month
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(b.public.root, filepath.FromSlash(dataset.BasePath(id, name)))); errors.Is(err, fs.ErrNotExist) {
			return name
		}
		name = fmt.Sprintf("%s.%d", month, n)
	}
}

// read returns a published archive if it is still the one that state.json names.
// What it holds can end up in the next base and be signed again.
func (b *datasetBuilder) read(path, sum string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(b.public.root, filepath.FromSlash(path)))
	if err != nil {
		return nil, err
	}
	if have := sha256.Sum256(data); hex.EncodeToString(have[:]) != sum {
		return nil, fmt.Errorf("the published file %s is not the one that was built; restore it", path)
	}
	return data, nil
}

// dirStore publishes to a plain directory, one file per object, so that
// dataset.Dir, a web server or a file sync can read it. Poikile's own fs provider
// puts a header into every file, which those can't. There is only one bucket; its
// name is ignored. The other operations of a store.Provider are not supported.
type dirStore struct{ root string }

func (s dirStore) path(key string) (string, error) {
	if err := store.ValidKey(key); err != nil {
		return "", err
	}
	return filepath.Join(s.root, filepath.FromSlash(key)), nil
}

func (s dirStore) Get(_ context.Context, _, key string) (io.ReadCloser, store.ObjectInfo, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, store.ObjectInfo{}, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, store.ObjectInfo{}, store.ErrNotFound
	} else if err != nil {
		return nil, store.ObjectInfo{}, err
	}
	return f, store.ObjectInfo{}, nil // without a hash, so Publish computes it
}

func (s dirStore) Put(_ context.Context, _, key string, body io.Reader, _ store.ObjectInfo) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return writeAtomic(p, data, 0o644)
}

func (s dirStore) Create(ctx context.Context, name, key string, body io.Reader, info store.ObjectInfo) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	// The build lock keeps other writers away between the check and the write.
	if _, err := os.Lstat(p); err == nil {
		return store.ErrExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.Put(ctx, name, key, body, info)
}

var errUnsupported = errors.New("not supported by a plain directory")

func (dirStore) Delete(context.Context, string, string) error { return errUnsupported }
func (dirStore) SignUpload(context.Context, string, string, upload.Limits) (upload.Target, error) {
	return upload.Target{}, errUnsupported
}
func (dirStore) EnsureBucket(context.Context, string, bucket.Template) error { return errUnsupported }
func (dirStore) DeleteBucket(context.Context, string) error                  { return errUnsupported }
