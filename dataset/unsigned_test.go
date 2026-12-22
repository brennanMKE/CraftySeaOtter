package dataset

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

func companyManifest() Manifest {
	return NewManifest("acme/platform", 7, t0, 3, NewBaseRef("acme/platform", "2026-12", []byte("b")), nil)
}

func TestUnsignedManifest(t *testing.T) {
	key := newKey(t)
	m := companyManifest()
	raw := must(MarshalUnsigned(m))(t)
	if got := must(OpenUnsigned(raw))(t); *got != m {
		t.Errorf("got %+v", got)
	}
	// No caller of Open can take it for a signed one, with or without keys.
	if _, err := Open(raw, pubs(key)); !errors.Is(err, ErrSignature) {
		t.Errorf("Open: %v", err)
	}
	if _, err := Open(raw, nil); !errors.Is(err, ErrSignature) {
		t.Errorf("Open without keys: %v", err)
	}
	signed := must(Sign(m, key))(t)
	if _, err := OpenUnsigned(signed); !errors.Is(err, ErrSigned) {
		t.Errorf("signed: %v", err)
	}

	plain := bytes.Replace(raw, []byte(`,"unsigned":true`), nil, 1)
	for name, file := range map[string][]byte{
		"no mark": plain, "empty": nil, "false": bytes.Replace(raw, []byte("true}"), []byte("false}"), 1), "more after it": append(bytes.Clone(raw), '\n'),
		"signature cut":  bytes.Replace(signed, []byte(`"signature"`), []byte(`"sig"`), 1),
		"both":           bytes.Replace(signed, []byte(`"}`), []byte(`","unsigned":true}`), 1),
		"planted time":   bytes.Replace(raw, []byte("2026-12-19T"), []byte("PLANTED-"), 1),
		"bad path":       bytes.Replace(raw, []byte("datasets/acme"), []byte("../PLANTED"), 1),
		"public dataset": bytes.ReplaceAll(raw, []byte("acme/platform"), []byte("go-linux")),
		"too large":      bytes.Replace(raw, []byte(`{`), []byte(`{"a":"`+strings.Repeat("x", maxManifest)+`",`), 1),
	} {
		if _, err := OpenUnsigned(file); err == nil || strings.Contains(err.Error(), "PLANTED") {
			t.Errorf("%s: %v", name, err)
		}
	}
	m.Dataset = "go-linux"
	if _, err := MarshalUnsigned(m); err == nil {
		t.Error("wrote an unsigned manifest for a public dataset")
	}
}

func TestSyncUnsigned(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	d := goLinux()
	d.ID, d.Visibility = "acme/platform", Private
	client := func(version string) *card.Card {
		c := pkg("client", version)
		c.PackageID, c.Repo, c.Install = "acme:git.example.com/client", "https://git.example.com/client", nil
		c.Release.NotesURL = ""
		return c
	}
	publish := func(id, version string, signed bool) {
		t.Helper()
		s := must(d.Select([]*card.Card{client(version)}, nil))(t)
		b := must(s.Base())(t)
		r.serial++
		m := NewManifest(d.ID, r.serial, r.now, 1, NewBaseRef(d.ID, id, b), nil)
		var err error
		if signed {
			err = Publish(context.Background(), r.p, testBucket, pubs(r.key), Release{Manifest: must(Sign(m, r.key))(t), Base: b, Private: true, ReplacesUnsigned: true})
		} else {
			err = PublishUnsigned(context.Background(), r.p, testBucket, pubs(r.key), Release{Manifest: must(MarshalUnsigned(m))(t), Base: b, Private: true})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	signed := r.options(root)
	signed.Dataset = d.ID
	unsigned := signed
	unsigned.Trusted, unsigned.Unsigned = nil, true
	fails := func(what string, o SyncOptions, want error) {
		t.Helper()
		before := tree(t, root)
		if _, err := Sync(context.Background(), o); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
		for name, text := range tree(t, root) {
			if before[name] != text {
				t.Errorf("%s changed %s", what, name)
			}
		}
	}

	publish("b1", "1", true)
	must(Sync(context.Background(), signed))(t)
	fails("a signed manifest for an unsigned source", unsigned, ErrSigned)
	publish("b2", "2", false)
	fails("a downgrade", signed, ErrSignature)
	noKeys := signed
	noKeys.Trusted = nil
	fails("no keys", noKeys, ErrSignature)
	both := signed
	both.Unsigned = true
	if _, err := Sync(context.Background(), both); err == nil {
		t.Error("a source with a key was unsigned")
	}

	if res := must(Sync(context.Background(), unsigned))(t); !res.Changed || res.Manifest.Serial != 2 {
		t.Errorf("%+v", res)
	}
	if _, err := InstalledUnsignedManifest(root, d.ID); err != nil {
		t.Error(err)
	}
	if _, err := InstalledManifest(root, d.ID, pubs(r.key)); !errors.Is(err, ErrSignature) {
		t.Errorf("InstalledManifest: %v", err)
	}

	// The other checks don't need a signature.
	o := unsigned
	o.Serial = 3
	fails("rollback", o, ErrRollback)
	o = unsigned
	o.Now = r.now.Add(Lifetime)
	fails("expired", o, ErrExpired)
	publish("b3", "3", false)
	r.mangle = func(path string, data []byte) []byte {
		if strings.HasSuffix(path, ".zst") {
			data[len(data)/2] ^= 1
		}
		return data
	}
	fails("damaged file", unsigned, ErrCorrupt)
	r.mangle = nil
	o = unsigned
	o.Dataset = "acme/other"
	o.From = fetchFunc(func(ctx context.Context, p string) (io.ReadCloser, error) {
		return r.Fetch(ctx, strings.Replace(p, "acme/other", "acme/platform", 1))
	})
	fails("another dataset", o, ErrWrongDataset)
}

func TestPublishUnsigned(t *testing.T) {
	r, ctx := newRegistry(t), context.Background()
	other := newKey(t)
	release := func(serial int64, signed bool) Release {
		m := companyManifest()
		m.Serial = serial
		rel := Release{Base: []byte("b"), Private: true}
		if signed {
			rel.Manifest = must(Sign(m, r.key))(t)
		} else {
			rel.Manifest = must(MarshalUnsigned(m))(t)
		}
		return rel
	}
	rel := release(1, false)
	rel.Private = false
	if err := PublishUnsigned(ctx, r.p, testBucket, nil, rel); err == nil {
		t.Error("published an unsigned dataset as public")
	}
	if err := Publish(ctx, r.p, testBucket, pubs(r.key), release(1, false)); !errors.Is(err, ErrSignature) {
		t.Errorf("Publish took an unsigned manifest: %v", err)
	}
	if err := PublishUnsigned(ctx, r.p, testBucket, nil, release(1, true)); !errors.Is(err, ErrSigned) {
		t.Errorf("PublishUnsigned took a signed manifest: %v", err)
	}
	step := func(err error, ok bool) {
		t.Helper()
		if (err == nil) != ok {
			t.Errorf("got %v, want ok %v", err, ok)
		}
	}
	step(PublishUnsigned(ctx, r.p, testBucket, nil, release(2, false)), true)
	step(PublishUnsigned(ctx, r.p, testBucket, nil, release(1, false)), false)
	step(Publish(ctx, r.p, testBucket, pubs(r.key), release(3, true)), false)
	rel = release(3, true)
	rel.ReplacesUnsigned = true
	step(Publish(ctx, r.p, testBucket, pubs(r.key), rel), true)
	step(PublishUnsigned(ctx, r.p, testBucket, pubs(r.key), release(math.MaxInt64, false)), true)
	step(Publish(ctx, r.p, testBucket, pubs(r.key), rel), true) // a planted serial doesn't block the signer
	step(PublishUnsigned(ctx, r.p, testBucket, nil, release(4, false)), false)
	step(PublishUnsigned(ctx, r.p, testBucket, pubs(other), release(4, false)), false)
	step(PublishUnsigned(ctx, r.p, testBucket, pubs(r.key), release(4, false)), true)
}
