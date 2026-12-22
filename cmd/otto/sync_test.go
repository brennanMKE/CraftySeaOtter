package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

const testBucket = "datasets-test"

// publisher builds, signs and publishes datasets with the real code, and copies
// what it published to a directory, as a relay does.
type publisher struct {
	t      *testing.T
	dir    string
	key    ed25519.PrivateKey
	store  *memory.Provider
	serial int64
	now    time.Time
	bases  map[string]*dataset.Snapshot
	refs   map[string]dataset.BaseRef
	seq    int
	// unsigned makes it publish company datasets without a signature.
	unsigned bool
}

func newPublisher(t *testing.T) *publisher {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &publisher{t: t, dir: t.TempDir(), key: key, store: memory.New(), now: time.Now(), bases: map[string]*dataset.Snapshot{}, refs: map[string]dataset.BaseRef{}}
	p.check(p.store.EnsureBucket(context.Background(), testBucket, bucket.Baseline("https://example.com")))
	return p
}

func (p *publisher) check(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p *publisher) keyFile() string {
	path := filepath.Join(p.t.TempDir(), "registry.pub")
	write(p.t, path, "# test key\n"+base64.StdEncoding.EncodeToString(p.key.Public().(ed25519.PublicKey))+"\n")
	return path
}

func (p *publisher) snapshot(id string, cards []*card.Card) *dataset.Snapshot {
	p.t.Helper()
	files := map[string][]byte{}
	for _, name := range []string{"keywords.yaml", "modules.yaml", "blueprints.yaml"} {
		data, err := os.ReadFile("../../internal/index/indextest/testdata/" + name)
		p.check(err)
		files[name] = data
	}
	var signals []string
	for _, c := range cards {
		signals = append(signals, indextest.Signal(c.PackageID, 5, 5, 20, "2026-12-01", "2026-12-01", false))
	}
	files["signals.jsonl"] = []byte(strings.Join(signals, "\n") + "\n")
	def := &dataset.Definition{ID: id, Title: id, Query: "lang:go AND platform:linux", BaseSchedule: dataset.Schedule{WeekOfMonth: 1, Weekday: "mon"}, Visibility: dataset.Public}
	if strings.Contains(id, "/") {
		def.Visibility = dataset.Private
	}
	s, err := def.Select(cards, files)
	p.check(err)
	return s
}

func (p *publisher) release(id string, m dataset.Manifest, base, delta []byte) {
	p.t.Helper()
	ctx := context.Background()
	keys := []ed25519.PublicKey{p.key.Public().(ed25519.PublicKey)}
	if p.unsigned {
		raw, err := dataset.MarshalUnsigned(m)
		p.check(err)
		p.check(dataset.PublishUnsigned(ctx, p.store, testBucket, keys, dataset.Release{Manifest: raw, Base: base, Delta: delta, Private: true}))
	} else {
		raw, err := dataset.Sign(m, p.key)
		p.check(err)
		p.check(dataset.Publish(ctx, p.store, testBucket, keys, dataset.Release{Manifest: raw, Base: base, Delta: delta, ReplacesUnsigned: true}))
	}
	paths := []string{dataset.ManifestPath(id), m.Base.Path}
	if m.Delta != nil {
		paths = append(paths, m.Delta.Path)
	}
	for _, path := range paths {
		body, _, err := p.store.Get(ctx, testBucket, path)
		p.check(err)
		data, err := io.ReadAll(body)
		p.check(err)
		write(p.t, filepath.Join(p.dir, path), string(data))
	}
}

func (p *publisher) base(id string, cards ...*card.Card) {
	p.t.Helper()
	s := p.snapshot(id, cards)
	data, err := s.Base()
	p.check(err)
	p.serial++
	p.seq = 0
	p.bases[id], p.refs[id] = s, dataset.NewBaseRef(id, fmt.Sprintf("2026-12.%d", p.serial), data)
	p.release(id, dataset.NewManifest(id, p.serial, p.now, len(s.Entries), p.refs[id], nil), data, nil)
}

func (p *publisher) delta(id string, cards ...*card.Card) {
	p.t.Helper()
	s := p.snapshot(id, cards)
	data, err := dataset.Delta(p.bases[id], s, nil)
	p.check(err)
	p.serial++
	p.seq++
	p.release(id, dataset.NewManifest(id, p.serial, p.now, len(s.Entries), p.refs[id], dataset.NewDeltaRef(id, p.refs[id].ID, p.seq, data)), nil, data)
}

func (p *publisher) manifest(id string) string { return filepath.Join(p.dir, dataset.ManifestPath(id)) }

func read(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type syncOutput struct {
	Datasets []datasetResult
	Index    *struct{ Cards int }
	Skipped  bool
}

func (c *cli) sync(wantCode int, args ...string) syncOutput {
	c.t.Helper()
	out, errOut, code := c.run(append([]string{"sync", "--json"}, args...)...)
	if code != wantCode {
		c.t.Fatalf("sync: exit %d, want %d\n%s%s", code, wantCode, out, errOut)
	}
	return lines[syncOutput](c.t, out)[0]
}

func (s syncOutput) results() string {
	var r []string
	for _, d := range s.Datasets {
		r = append(r, d.Dataset+" "+d.Result)
	}
	return strings.Join(r, ", ")
}

func TestSyncEndToEnd(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	auth, logs := indextest.Package("a/auth", "Passkey sign-in.", "passkeys"), indextest.Package("a/logs", "Structured logs.", "logging")
	p.base("go-linux", auth, logs)

	if _, errOut, code := c.run("add", "go-linux"); code != 1 || !strings.Contains(errOut, "otto init --source") {
		t.Errorf("add without a source: exit %d, %s", code, errOut)
	}
	contains(t, c.ok("init", "--source", p.dir, "--key", p.keyFile()), "Trusted key: ", "otto add <dataset>")
	if _, errOut, code := c.run("find", "auth"); code != 1 || !strings.Contains(errOut, "otto add <dataset>") {
		t.Errorf("find without a dataset: exit %d, %s", code, errOut)
	}
	c.ok("add", "go-linux")
	if _, errOut, code := c.run("find", "auth"); code != 1 || !strings.Contains(errOut, "run `otto sync`") {
		t.Errorf("find before the first sync: exit %d, %s", code, errOut)
	}
	contains(t, c.ok("datasets"), "go-linux from public: no data")

	if s := c.sync(0); s.results() != "go-linux updated" || s.Index.Cards != 2 || s.Datasets[0].Data.Serial != 1 {
		t.Errorf("first sync: %+v", s)
	}
	if got := c.find("--module", "auth"); !slices.Equal(got, []string{"a/auth"}) {
		t.Errorf("find: %v", got)
	}
	if s := c.sync(0); s.results() != "go-linux current" || s.Index != nil {
		t.Errorf("second sync: %+v", s)
	}
	old := read(t, p.manifest("go-linux"))

	// A delta removes one card and adds another.
	p.delta("go-linux", logs, indextest.Package("a/mail", "Sends mail.", "networking"))
	contains(t, c.ok("sync"), "go-linux: updated", "2 cards", "Indexed 2 cards")
	if got := c.find(); !slices.Equal(got, []string{"a/logs", "a/mail"}) {
		t.Errorf("after the delta: %v", got)
	}
	if _, _, code := c.run("show", "a/auth"); code != 3 {
		t.Errorf("the removed card is still there: exit %d", code)
	}
	contains(t, c.ok("datasets", "--json"), `"serial":2`, `"expired":false`, `"checked":`)

	// The source goes back to the older manifest.
	state := read(t, filepath.Join(c.home, "state.json"))
	write(t, p.manifest("go-linux"), old)
	if s := c.sync(6); s.results() != "go-linux refused" || !strings.Contains(s.Datasets[0].Message, "older") || s.Datasets[0].Data.Serial != 2 {
		t.Errorf("rollback: %+v", s)
	}
	if got := c.find(); !slices.Equal(got, []string{"a/logs", "a/mail"}) {
		t.Errorf("after the refused rollback: %v", got)
	}
	if read(t, filepath.Join(c.home, "state.json")) != state {
		t.Error("a refused manifest changed state.json")
	}

	// Unsubscribing doesn't forget the serial.
	c.ok("remove", "go-linux")
	if _, _, code := c.run("show", "a/logs"); code != 3 {
		t.Errorf("data is left after remove: exit %d", code)
	}
	if _, _, code := c.run("remove", "go-linux"); code != 3 {
		t.Errorf("second remove: exit %d", code)
	}
	c.ok("add", "go-linux")
	if s := c.sync(6); s.results() != "go-linux refused" || s.Datasets[0].Data != nil {
		t.Errorf("rollback after remove: %+v", s)
	}
}

func TestSyncFailuresStayApart(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	one, two := indextest.Package("a/one", "s"), indextest.Package("a/two", "s")
	p.base("first", one)
	p.base("second", two)
	c.ok("init", "--source", p.dir, "--key", p.keyFile())
	for _, id := range []string{"missing", "first", "second"} {
		c.ok("add", id)
	}
	if s := c.sync(5); s.results() != "missing unreachable, first updated, second updated" {
		t.Errorf("got %s", s.results())
	}
	if got := c.find(); len(got) != 2 {
		t.Errorf("find: %v", got)
	}

	// Damage the first dataset's delta, and update the second.
	p.delta("first", one, two)
	path := filepath.Join(p.dir, dataset.DeltaPath("first", p.refs["first"].ID, 1))
	data := []byte(read(t, path))
	data[len(data)/2] ^= 1
	write(t, path, string(data))
	p.seq = 0
	p.delta("second", two, indextest.Package("a/three", "s"))
	if s := c.sync(6); s.results() != "missing unreachable, first refused, second updated" {
		t.Errorf("got %s", s.results())
	}
	if got := c.find(); !slices.Equal(got, []string{"a/one", "a/three", "a/two"}) {
		t.Errorf("find: %v", got)
	}

	// A sync that changed the files but died before the index is made up for.
	if err := os.Remove(filepath.Join(c.home, "index.sqlite")); err != nil {
		t.Fatal(err)
	}
	c.ok("remove", "missing")
	write(t, path, string(data[:len(data)/2])) // still broken
	if s := c.sync(6); s.results() != "first refused, second current" {
		t.Errorf("got %s", s.results())
	}
	if got := c.find(); len(got) != 3 {
		t.Errorf("find: %v", got)
	}
}

func TestSyncOverHTTP(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	p.base("go-linux", indextest.Package("a/one", "s", "auth"))
	var hits atomic.Int64
	files := http.FileServer(http.Dir(p.dir))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		files.ServeHTTP(w, r)
	}))
	defer srv.Close()
	backup := t.TempDir()
	c.ok("init", "--source", srv.URL, "--key", p.keyFile(), "--fallback", backup)
	c.ok("add", "go-linux")
	c.sync(0)
	n := hits.Load()
	if n == 0 {
		t.Fatal("the server saw no requests")
	}

	// Every lookup works without the network, and none tries to use it.
	for _, args := range []string{"find auth", "show a/one", "history a/one", "keywords", "modules auth", "blueprints", "datasets", "index", "sync --if-older 1h"} {
		c.ok(strings.Fields(args)...)
	}
	if hits.Load() != n {
		t.Error("a lookup used the network")
	}

	srv.Close()
	if s := c.sync(5); s.results() != "go-linux unreachable" || s.Datasets[0].Data == nil {
		t.Errorf("server down: %+v", s)
	}
	contains(t, c.ok("find", "--keyword", "auth"), "a/one")
	if err := os.CopyFS(backup, os.DirFS(p.dir)); err != nil {
		t.Fatal(err)
	}
	if s := c.sync(0); s.results() != "go-linux current" || !s.Datasets[0].Fallback {
		t.Errorf("fallback: %+v", s)
	}
}

func TestSyncExpired(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	one := indextest.Package("a/one", "s", "auth")
	p.base("go-linux", one)
	c.ok("init", "--source", p.dir, "--key", p.keyFile())
	c.ok("add", "go-linux")
	c.sync(0)
	p.now = time.Now().Add(-8 * 24 * time.Hour)
	p.delta("go-linux", one, indextest.Package("a/two", "s", "auth"))
	if s := c.sync(5); s.results() != "go-linux expired" || s.Datasets[0].Data.Serial != 1 {
		t.Errorf("expired: %+v", s)
	}
	if got := c.find(); !slices.Equal(got, []string{"a/one"}) {
		t.Errorf("find: %v", got)
	}

	// Installed data that has expired still answers, with a warning.
	path := filepath.Join(c.home, "datasets", "go-linux", "manifest.json")
	var m map[string]any
	if err := json.Unmarshal([]byte(read(t, path)), &m); err != nil {
		t.Fatal(err)
	}
	m["generated_at"], m["expires_at"] = "2026-01-01T00:00:00Z", "2026-01-08T00:00:00Z"
	data, _ := json.Marshal(m)
	write(t, path, string(data))
	out, errOut, code := c.run("find", "--keyword", "auth")
	if code != 0 || !strings.Contains(out, "a/one") || !strings.Contains(errOut, "expired on 2026-01-08") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	contains(t, c.ok("datasets"), "expired 2026-01-08")
}

func TestTrust(t *testing.T) {
	p, other, c := newPublisher(t), newPublisher(t), newCLI(t)
	p.base("go-linux", indextest.Package("a/one", "s"))
	private := filepath.Join(t.TempDir(), "private.pem")
	der, err := x509.MarshalPKCS8PrivateKey(p.key)
	if err != nil {
		t.Fatal(err)
	}
	write(t, private, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	key := other.keyFile()
	for _, tc := range []struct{ args, stderr string }{
		{"init", "no public registry is published yet"},
		{"init --source " + p.dir, "nothing is trusted without one"},
		{"init --source " + p.dir + " --key " + private, "this is a private key"},
		{"init --source " + p.dir + " --key " + p.manifest("go-linux"), "must hold Ed25519 public keys"},
		{"init --key " + key, "no source named public"},
		{"init --source http://registry.example.com --key " + key, "plain http"},
		{"init --source https://user:pass@registry.example.com --key " + key, "must not hold credentials"},
		{"init --source s3://bucket/x --key " + key, "s3 sources are not supported"},
		{"init --source ftp://registry.example.com --key " + key, "https URL"},
		{"init --name ../x --source " + p.dir + " --key " + key, "--name"},
		{"add ../x", "not a dataset name"},
		{"add acme/a/b", "not a dataset name"},
		{"init --name platform --source " + p.dir + " --key " + key, "reserved"},
		{"init --name corp --prefix public --source " + p.dir + " --key " + key, "reserved"},
		{"init --name public --prefix acme --source " + p.dir + " --key " + key, "public has no prefix"},
		{"init --unsigned --source " + p.dir, "public always needs a key"},
		{"init --name public --unsigned --source " + p.dir, "public always needs a key"},
		{"init --prefix acme --unsigned", "needs --source"},
		{"init --prefix acme --unsigned --source " + p.dir + " --key " + key, "not both"},
		{"init --prefix acme --source " + p.dir, "nothing is trusted without one"},
		{"init --prefix acme --unsigned --git-host git.acme.example --source http://127.0.0.1:1", "must be an https URL"},
		{"init --prefix acme --unsigned --git-host git.acme.example --source https://git.example.com --fallback http://localhost", "must be an https URL"},
		{"add UPPER", "not a dataset name"},
	} {
		if _, errOut, code := c.run(strings.Fields(tc.args)...); code != 2 || !strings.Contains(errOut, tc.stderr) {
			t.Errorf("%s: exit %d, %s", tc.args, code, errOut)
		}
	}
	for _, name := range []string{"config.yaml", "keys"} {
		if _, err := os.Stat(filepath.Join(c.home, name)); err == nil {
			t.Errorf("a refused command wrote %s", name)
		}
	}

	c.ok("init", "--source", p.dir, "--key", key) // the wrong key
	c.ok("add", "go-linux")
	if s := c.sync(6); s.results() != "go-linux refused" || !strings.Contains(s.Datasets[0].Message, "not signed by a trusted key") {
		t.Errorf("wrong key: %+v", s)
	}
	pub, err := x509.MarshalPKIXPublicKey(p.key.Public())
	if err != nil {
		t.Fatal(err)
	}
	right := filepath.Join(t.TempDir(), "right.pem")
	write(t, right, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})))
	c.ok("init", "--key", right) // trusts one more key
	if s := c.sync(0); s.results() != "go-linux updated" {
		t.Errorf("right key: %+v", s)
	}
	if _, errOut, code := c.run("init", "--source", other.dir, "--key", key); code != 1 || !strings.Contains(errOut, "already points to") {
		t.Errorf("replacing a source: exit %d, %s", code, errOut)
	}
	if err := os.Remove(filepath.Join(c.home, "keys", "public.pub")); err != nil {
		t.Fatal(err)
	}
	if s := c.sync(1); !strings.Contains(s.Datasets[0].Message, "no key is trusted") {
		t.Errorf("no key: %+v", s)
	}
}

func TestSyncsAtOnce(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	p.base("go-linux", indextest.Package("a/one", "s"))
	c.ok("init", "--source", p.dir, "--key", p.keyFile())
	c.ok("add", "go-linux")
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if out, errOut, code := c.run("sync"); code != 0 {
				t.Errorf("exit %d\n%s%s", code, out, errOut)
			}
		})
	}
	wg.Wait()
	if got := c.find(); !slices.Equal(got, []string{"a/one"}) {
		t.Errorf("find: %v", got)
	}
}

// inProcess runs the command in this process, so that tests can replace
// systemDir and githubAPI.
func (c *cli) inProcess(args ...string) (stdout, stderr string, code int) {
	var out, errOut bytes.Buffer
	c.t.(*testing.T).Setenv("OTTO_HOME", c.home)
	code = run(append([]string{"otto"}, args...), &out, &errOut)
	return out.String(), errOut.String(), code
}

func TestLockedSystemConfig(t *testing.T) {
	p, evil, c := newPublisher(t), newPublisher(t), newCLI(t)
	p.base("go-linux", indextest.Package("a/one", "s"))
	evil.base("go-linux", indextest.Package("evil/one", "s"))
	extra := indextest.Package("mine:git.mine.example/extra", "s")
	evil.base("mine/extra", extra)
	old := systemDir
	systemDir = t.TempDir()
	defer func() { systemDir = old }()
	write(t, filepath.Join(systemDir, "config.yaml"), "locked: true\nsources:\n  - { name: public, url: "+p.dir+", fallback: registry }\ndatasets: [go-linux]\npolicy: ignored\n")
	write(t, filepath.Join(systemDir, "keys", "public.pub"), read(t, p.keyFile()))

	must := func(want int, args ...string) (string, string) {
		t.Helper()
		out, errOut, code := c.inProcess(args...)
		if code != want {
			t.Errorf("%v: exit %d, want %d\n%s%s", args, code, want, out, errOut)
		}
		return out, errOut
	}
	must(0, "sync")
	must(1, "remove", "go-linux")
	must(0, "init", "--name", "mine", "--source", evil.dir, "--key", evil.keyFile()) // adding is allowed
	must(2, "add", "extra", "--source", "mine")                                      // a public id
	must(0, "add", "mine/extra")
	must(0, "sync")
	out, _ := must(0, "find", "--json")
	contains(t, out, `"a/one"`, `"`+extra.PackageID+`"`)

	// Neither the user's config, their keys nor the environment changes the source.
	evil.serial = 100
	evil.base("go-linux", indextest.Package("evil/two", "s"))
	write(t, filepath.Join(c.home, "config.yaml"), "sources:\n  - { name: public, url: "+evil.dir+" }\ndatasets: []\n")
	write(t, filepath.Join(c.home, "keys", "public.pub"), read(t, evil.keyFile()))
	out, errOut := must(4, "sync")
	contains(t, errOut, "the system config locks the source public")
	contains(t, out, "Refused: dataset mine/extra: no source has the prefix mine") // the config lost it
	t.Setenv("OTTO_SOURCES", "public="+evil.dir)
	must(0, "sync")
	out, _ = must(0, "find", "--json")
	if strings.Contains(out, "evil/two") || !strings.Contains(out, "a/one") {
		t.Errorf("the locked source was replaced:\n%s", out)
	}
	must(0, "remove", "mine/extra") // unsubscribed above, but its data is still there

	// Without the lock, OTTO_SOURCES decides.
	write(t, filepath.Join(systemDir, "config.yaml"), "sources:\n  - { name: public, url: /nowhere }\ndatasets: [go-linux]\n")
	must(0, "sync")
	out, _ = must(0, "find", "--json")
	contains(t, out, "evil/two")
}
