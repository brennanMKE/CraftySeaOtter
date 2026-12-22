// Package poikile verifies ledger/guidance/kolonnade/poikile.yaml against the
// release it was written for. Run "go test ./..." here; it needs no server.
//
// Not verified, because they need AWS or libheif: the IAM permissions, the
// account-wide block on public bucket policies, AllowUnsupported against a MinIO
// server, and decoding HEIF. They are what Poikile's README says.
package poikile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/cache"
	"github.com/Kolonnade/Poikile/process"
	"github.com/Kolonnade/Poikile/process/image"
	"github.com/Kolonnade/Poikile/process/image/imagetest"
	"github.com/Kolonnade/Poikile/serve"
	"github.com/Kolonnade/Poikile/store"
	"github.com/Kolonnade/Poikile/store/fs"
	"github.com/Kolonnade/Poikile/store/memory"
	"github.com/Kolonnade/Poikile/store/s3"
	"github.com/Kolonnade/Poikile/upload"
)

const (
	id1 = "11111111-1111-4111-8111-111111111111"
	id2 = "22222222-2222-4222-8222-222222222222"
)

func provider(t *testing.T) (store.Provider, string) {
	t.Helper()
	p := memory.New()
	name, err := bucket.Name("check-", "u", id1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.EnsureBucket(t.Context(), name, bucket.Baseline("http://localhost:8080")); err != nil {
		t.Fatal(err)
	}
	return p, name
}

// create is the guidance's minimal example.
func create(ctx context.Context, p store.Provider, bucket string, data []byte) error {
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:])
	return p.Create(ctx, bucket, "cards/"+h, bytes.NewReader(data), store.ObjectInfo{
		ContentType:  "application/json",
		CacheControl: process.PublicCacheControl,
		SHA256:       h,
	})
}

func TestCreateOnlyAndHashes(t *testing.T) {
	p, b := provider(t)
	ctx := t.Context()
	if err := create(ctx, p, b, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := create(ctx, p, b, []byte("{}")); !errors.Is(err, store.ErrExists) {
		t.Errorf("a second create: %v", err)
	}
	wrong := store.ObjectInfo{ContentType: "text/plain", SHA256: strings.Repeat("0", 64)}
	if err := p.Create(ctx, b, "cards/x", strings.NewReader("x"), wrong); !errors.Is(err, store.ErrChecksumMismatch) {
		t.Errorf("a wrong hash: %v", err)
	}
	for _, body := range []string{"one", "two"} {
		if err := p.Put(ctx, b, "cards/y", strings.NewReader(body), store.ObjectInfo{ContentType: "text/plain"}); err != nil {
			t.Fatal(err)
		}
	}
	r, _, err := p.Get(ctx, b, "cards/y")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got, _ := io.ReadAll(r); string(got) != "two" {
		t.Errorf("Put did not overwrite: %q", got)
	}
}

// No provider can list a bucket.
func TestNoList(t *testing.T) {
	for _, v := range []any{(*store.Provider)(nil), (*s3.Provider)(nil), (*fs.Provider)(nil), (*memory.Provider)(nil)} {
		typ := reflect.TypeOf(v)
		if typ.Elem().Kind() == reflect.Interface {
			typ = typ.Elem()
		}
		for i := range typ.NumMethod() {
			if strings.Contains(typ.Method(i).Name, "List") {
				t.Errorf("%s has %s", typ, typ.Method(i).Name)
			}
		}
	}
}

func TestSignedUploads(t *testing.T) {
	limits := upload.Limits{MaxBytes: 1000, ContentTypePrefix: "image/"}
	onS3, err := s3.FromStatic("http://127.0.0.1:9", "key", "secret", s3.Options{})
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := fs.New(t.TempDir(), fs.Options{BaseURL: "http://localhost/upload", Secret: make([]byte, 16)})
	if err != nil {
		t.Fatal(err)
	}
	_, b := provider(t)
	if err := onDisk.EnsureBucket(t.Context(), b, bucket.Baseline("http://localhost:8080")); err != nil {
		t.Fatal(err)
	}
	key, err := store.IncomingKey(id2)
	if err != nil {
		t.Fatal(err)
	}
	for want, p := range map[string]store.Provider{upload.MethodPost: onS3, upload.MethodPut: onDisk} {
		target, err := p.SignUpload(t.Context(), b, key, limits)
		if err != nil || target.Method != want {
			t.Errorf("%T: %q, %v", p, target.Method, err)
		}
	}
	if _, err := onS3.SignUpload(t.Context(), b, key, upload.Limits{ContentTypePrefix: "image/"}); err == nil {
		t.Error("signed an upload without a size limit")
	}
}

type resolver map[string]serve.Asset

func (r resolver) Resolve(req *http.Request, id, variant string) (serve.Asset, error) {
	a, ok := r[id+"/"+variant]
	if !ok || req.Header.Get("X-User") != a.Owner {
		return serve.Asset{}, serve.ErrNotFound
	}
	return a, nil
}

// An image loses its metadata, and every read is authorized before the cache.
func TestImagesAndServing(t *testing.T) {
	p, b := provider(t)
	ctx := t.Context()
	photo := imagetest.JPEG(400, 300, func(x, y int) color.Color { return color.Gray{Y: uint8(x)} }, &imagetest.EXIF{GPS: true, Make: "Otter"})
	if !imagetest.HasEXIF(photo) {
		t.Fatal("the fixture has no metadata")
	}
	in, _ := store.IncomingKey(id2)
	if err := p.Put(ctx, b, in, bytes.NewReader(photo), store.ObjectInfo{ContentType: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	pl, err := process.New("photos", image.DefaultConfig(), 1)
	if err != nil {
		t.Fatal(err)
	}
	res, err := pl.Run(ctx, p, b, id2, id2)
	if err != nil {
		t.Fatal(err)
	}
	assets, variants := resolver{}, []string{}
	var last serve.Asset
	for _, v := range res.Variants {
		r, _, err := p.Get(ctx, b, v.Key)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(r)
		r.Close()
		if imagetest.HasEXIF(data) {
			t.Errorf("%s kept metadata", v.Name)
		}
		if v.Served {
			last = serve.Asset{ID: id2, Owner: "ada", Bucket: b, Key: v.Key, Variant: v.Name, ContentType: v.ContentType, Size: v.Size, CreatedAt: time.Now(), ETag: "x"}
			assets[id2+"/"+v.Name], variants = last, append(variants, v.Name)
		}
	}
	if len(variants) < 2 {
		t.Fatalf("variants %v", res.Variants)
	}
	c := cache.New(cache.Config{Tiers: []cache.Tier{{Name: "all", Bytes: 1 << 20}}})
	mux := http.NewServeMux()
	mux.Handle("GET /a/{id}", serve.New(serve.Config{Resolver: assets, Provider: p, Cache: c, Variants: variants}))
	get := func(user string) int {
		req := httptest.NewRequest("GET", "/a/"+id2+"?size="+last.Variant, nil)
		req.Header.Set("X-User", user)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w.Code
	}
	if got := []int{get("ada"), get("eve"), get("ada")}; got[0] != 200 || got[1] != 404 || got[2] != 200 {
		t.Errorf("owner, stranger after it was cached, owner: %v", got)
	}
	// Deleting only in storage leaves the cached copy; serve.Delete doesn't.
	if err := p.Delete(ctx, b, last.Key); err != nil || get("ada") != 200 {
		t.Errorf("after Provider.Delete the cache should still answer: %v", err)
	}
	if err := serve.Delete(ctx, c, p, b, last.Key); err != nil || get("ada") == 200 {
		t.Errorf("after serve.Delete: %v", err)
	}
}

// Without the heif build tag an iPhone's HEIC photo is refused.
func TestHEICNeedsATag(t *testing.T) {
	p, b := provider(t)
	in, _ := store.IncomingKey(id2)
	if err := p.Put(t.Context(), b, in, bytes.NewReader(imagetest.HEICHeader()), store.ObjectInfo{ContentType: "image/heic"}); err != nil {
		t.Fatal(err)
	}
	pl, err := process.New("photos", image.DefaultConfig(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pl.Run(t.Context(), p, b, id2, id2); err == nil {
		t.Error("took a HEIC file")
	}
}

func TestPublicNeedsItsOwnTemplate(t *testing.T) {
	private := bucket.Baseline("http://localhost:8080")
	public := private
	public.PublicPrefixes = []string{"photos/"}
	if private.Public() || !public.Public() || public.Validate() != nil {
		t.Error("templates are not as described")
	}
	public.PublicPrefixes = []string{"incoming/"}
	if public.Validate() == nil {
		t.Error("uploads can be public before they are processed")
	}
}
