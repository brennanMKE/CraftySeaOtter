package dataset

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// ErrCorrupt means an archive or a download is not what it should be: a wrong
// hash or size, or contents that break the archive format. Nothing was applied.
var ErrCorrupt = errors.New("dataset: corrupt data")

func corrupt(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrCorrupt, fmt.Sprintf(format, args...))
}

const (
	maxArchive = 512 << 20 // compressed bytes
	windowSize = 8 << 20
)

// limits bound what reading an archive may cost, so a small archive can't
// expand without end.
type limits struct {
	unpacked int64 // bytes of tar, headers included
	file     int64 // bytes of one file that is not a card
	cards    int
}

var defaultLimits = limits{unpacked: 1 << 30, file: 256 << 20, cards: 200_000}

type archive struct {
	files map[string][]byte
	cards map[string][]byte // by hash
}

func hashHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// pack writes the archive: files in the given order, then cards by hash. Every
// header field is fixed and compression uses one goroutine, so equal content
// gives equal bytes for one version of the compression library.
func pack(order []string, a archive) ([]byte, error) {
	var out bytes.Buffer
	zw, err := zstd.NewWriter(&out,
		zstd.WithEncoderConcurrency(1),
		zstd.WithEncoderLevel(zstd.SpeedBetterCompression),
		zstd.WithWindowSize(windowSize))
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(zw)
	add := func(name string, data []byte) error {
		h := &tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(len(data)), Mode: 0o644, Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	for _, name := range order {
		if data, ok := a.files[name]; ok {
			if err := add(name, data); err != nil {
				return nil, err
			}
		}
	}
	for _, h := range slices.Sorted(maps.Keys(a.cards)) {
		if err := add(CardPath(h), a.cards[h]); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	if out.Len() > maxArchive {
		return nil, fmt.Errorf("dataset: archive is %d bytes, more than %d", out.Len(), maxArchive)
	}
	return out.Bytes(), nil
}

// futureRE matches names that a later version may add at the archive's root.
var futureRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}\.(jsonl|yaml)$`)

// unpack reads an archive into memory. It keeps only regular files named in
// allowed and cards named by the hash of their bytes, each at most once. It
// skips other .jsonl and .yaml files at the root and refuses anything else. It
// never writes to disk, so no name in an archive can become a path.
func unpack(r io.Reader, allowed []string, lim limits) (*archive, error) {
	zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(4*windowSize))
	if err != nil {
		return nil, corrupt("%v", err)
	}
	defer zr.Close()
	in := &budget{r: zr, left: lim.unpacked}
	tr := tar.NewReader(in)
	a := &archive{files: map[string][]byte{}, cards: map[string][]byte{}}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, corrupt("%v", err)
		}
		// PAX records can override names and sizes and describe sparse files.
		// We never write them.
		if h.Typeflag != tar.TypeReg || len(h.PAXRecords) > 0 {
			return nil, corrupt("%.100q is not a plain file", h.Name)
		}
		hash, isCard := strings.CutPrefix(h.Name, "cards/")
		limit := lim.file
		if isCard {
			var ok bool
			if hash, ok = strings.CutSuffix(hash, ".json"); !ok || !hashRE.MatchString(hash) {
				return nil, corrupt("unexpected name %.100q", h.Name)
			}
			limit = card.MaxSize
			if len(a.cards) >= lim.cards {
				return nil, corrupt("more than %d cards", lim.cards)
			}
		} else if !slices.Contains(allowed, h.Name) {
			// A newer registry may add a file; skipping it still counts
			// against the unpacked limit.
			if futureRE.MatchString(h.Name) && h.Name != IndexFile && h.Name != changesFile {
				continue
			}
			return nil, corrupt("unexpected name %.100q", h.Name)
		}
		if h.Size > limit {
			return nil, corrupt("%s is %d bytes, more than %d", h.Name, h.Size, limit)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, corrupt("%s: %v", h.Name, err)
		}
		into, key := a.files, h.Name
		if isCard {
			into, key = a.cards, hash
			if hashHex(data) != hash {
				return nil, corrupt("%s does not match its hash", h.Name)
			}
		}
		if _, dup := into[key]; dup {
			return nil, corrupt("%s appears twice", h.Name)
		}
		into[key] = data
	}
	if n, err := io.ReadFull(in, make([]byte, 1)); n != 0 || err != io.EOF {
		return nil, corrupt("data after the end of the archive")
	}
	return a, nil
}

// budget fails, rather than ending, once more than left bytes are read.
type budget struct {
	r    io.Reader
	left int64
}

func (b *budget) Read(p []byte) (int, error) {
	if b.left < 0 {
		return 0, errors.New("archive unpacks to too much data")
	}
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.r.Read(p)
	b.left -= int64(n)
	if b.left < 0 {
		return 0, errors.New("archive unpacks to too much data")
	}
	return n, err
}
