package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// DiskCache is a Cache in a directory, one file per URL, so that a job can stop
// and go on later. A file it can't read counts as absent, and one it can't write
// is skipped: a cache never makes a job fail. Give it a directory of its own.
type DiskCache string

func (d DiskCache) path(url string) string {
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(string(d), hex.EncodeToString(sum[:])+".json")
}

type diskEntry struct {
	URL string `json:"url"`
	Cached
}

func (d DiskCache) Get(url string) (Cached, bool) {
	data, err := os.ReadFile(d.path(url))
	if err != nil {
		return Cached{}, false
	}
	var e diskEntry
	if json.Unmarshal(data, &e) != nil || e.URL != url {
		return Cached{}, false
	}
	return e.Cached, true
}

func (d DiskCache) Put(url string, c Cached) {
	data, err := json.Marshal(diskEntry{url, c})
	if err != nil {
		return
	}
	// Rename into place, so a reader never sees half a file.
	f, err := os.CreateTemp(string(d), "tmp-*")
	if err != nil {
		return
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err != nil || cerr != nil || os.Rename(f.Name(), d.path(url)) != nil {
		os.Remove(f.Name())
	}
}
