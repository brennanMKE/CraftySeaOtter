package home

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ParseKeys reads Ed25519 public keys: PEM blocks as openssl writes them, or one
// base64 key a line, with # comments. It refuses a file that holds anything else,
// and says so plainly when that is a private key.
func ParseKeys(data []byte) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	if strings.Contains(string(data), "-----BEGIN") {
		for rest := data; ; {
			var b *pem.Block
			if b, rest = pem.Decode(rest); b == nil {
				break
			}
			if strings.Contains(b.Type, "PRIVATE") {
				return nil, errors.New("this is a private key; give the public key, and keep the private one secret")
			}
			k, err := x509.ParsePKIXPublicKey(b.Bytes)
			pub, ok := k.(ed25519.PublicKey)
			if err != nil || !ok {
				return nil, errors.New("the PEM block is not an Ed25519 public key")
			}
			keys = append(keys, pub)
		}
	} else {
		for line := range strings.Lines(string(data)) {
			line = strings.TrimSpace(line)
			if line == "" || line[0] == '#' {
				continue
			}
			k, err := base64.StdEncoding.DecodeString(line)
			if err != nil || len(k) != ed25519.PublicKeySize {
				return nil, errors.New("the file must hold Ed25519 public keys, as PEM or as 32 bytes in base64")
			}
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("the file holds no public key")
	}
	return keys, nil
}

// Fingerprint identifies a key to a person: the start of its SHA-256.
func Fingerprint(k ed25519.PublicKey) string {
	sum := sha256.Sum256(k)
	return hex.EncodeToString(sum[:16])
}

func keyFile(dir, source string) string { return filepath.Join(dir, "keys", source+".pub") }

// TrustKeys adds keys to those trusted for one source, and returns the ones that
// are new. Nothing else in this program ever trusts a key.
func TrustKeys(dir, source string, keys []ed25519.PublicKey) (added []ed25519.PublicKey, err error) {
	if !ValidName(source) {
		return nil, fmt.Errorf("invalid source name %q", source)
	}
	path := keyFile(dir, source)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		data = []byte("# Ed25519 public keys trusted to sign datasets from the source " + source + ".\n# Delete a line to stop trusting a key.\n")
	} else if err != nil {
		return nil, err
	}
	for _, k := range keys {
		line := base64.StdEncoding.EncodeToString(k)
		if !strings.Contains(string(data), "\n"+line) {
			data = append(data, line+"\n"...)
			added = append(added, k)
		}
	}
	if len(added) == 0 {
		return nil, nil
	}
	return added, WriteFile(path, data)
}

// Trust returns the keys that must have signed the source's manifests, or none if
// the config says that the source is unsigned. A source that has neither, or both, is
// an error, and so is an unsigned one without git hosts: a key never stops counting because of a setting elsewhere, and a missing
// key never means that no signature is needed.
func (c *Config) Trust(s *Source) ([]ed25519.PublicKey, error) {
	keys, err := c.Keys(s)
	switch {
	case err != nil:
		return nil, err
	case s.Unsigned && len(keys) > 0:
		return nil, fmt.Errorf("the source %s has a trusted key and also `unsigned: true`; delete keys/%[1]s.pub or that setting", s.Name)
	case !s.Unsigned && len(keys) == 0:
		return nil, fmt.Errorf("no key is trusted for the source %s; add one with init --name %[1]s --key <file>", s.Name)
	}
	return keys, s.needsGitHosts()
}

// Keys returns the keys trusted for a source: the user's, and those in the system
// config directory. For a locked source that came with a key, only the system's
// count.
func (c *Config) Keys(s *Source) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for _, dir := range []string{c.systemDir, c.dir} {
		if dir == c.dir && s.Locked && len(keys) > 0 {
			break
		}
		path := keyFile(dir, s.Name)
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		list, err := ParseKeys(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		keys = append(keys, list...)
	}
	return keys, nil
}
