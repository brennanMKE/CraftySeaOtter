// Command lockbox keeps named secrets in one encrypted file.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
)

// File layout: magic (8), salt (16), AES-256-GCM sealed JSON. A new salt for
// every write gives a new key, so the random nonce is never reused with it. The
// magic and salt are authenticated as additional data.
const (
	magic      = "LOCKBOX1"
	saltLen    = 16
	headerLen  = len(magic) + saltLen
	iterations = 600_000
)

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func newAEAD(pass string, salt []byte) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, pass, salt, iterations, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func load(path, pass string) (map[string][]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bad := errors.New("wrong passphrase, or the file is damaged")
	if len(b) < headerLen || string(b[:len(magic)]) != magic {
		return nil, bad
	}
	a, err := newAEAD(pass, b[len(magic):headerLen])
	if err != nil {
		return nil, err
	}
	plain, err := a.Open(nil, nil, b[headerLen:], b[:headerLen])
	if err != nil {
		return nil, bad
	}
	m := map[string][]byte{}
	return m, json.Unmarshal(plain, &m)
}

func save(path, pass string, m map[string][]byte) error {
	plain, err := json.Marshal(m)
	if err != nil {
		return err
	}
	out := append([]byte(magic), make([]byte, saltLen)...)
	rand.Read(out[len(magic):])
	a, err := newAEAD(pass, out[len(magic):])
	if err != nil {
		return err
	}
	out = append(out, a.Seal(nil, nil, plain, out)...)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lockbox-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(out)
	if err := errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// update changes the secrets under a lock, so that no other lockbox writes in between.
func update(path, pass string, create bool, change func(map[string][]byte) error) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	// The lock is on the folder: the file itself is replaced by each save.
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	m, err := load(path, pass)
	if create && errors.Is(err, fs.ErrNotExist) {
		m, err = map[string][]byte{}, nil
	}
	if err != nil {
		return err
	}
	if err := change(m); err != nil {
		return err
	}
	return save(path, pass, m)
}

func start(m map[string][]byte, args []string) (int, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = os.Environ()
	for k, v := range m {
		if slices.Contains(v, 0) {
			return 0, fmt.Errorf("%s contains a zero byte and can't be an environment variable", k)
		}
		cmd.Env = append(cmd.Env, k+"="+string(v))
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		for s := range sigs {
			cmd.Process.Signal(s)
		}
	}()
	err := cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return ee.ExitCode(), nil
	}
	return 0, err
}

func run() (int, error) {
	path := flag.String("file", "", "encrypted file")
	flag.Parse()
	usage := errors.New("usage: lockbox -file FILE set NAME | get NAME | list | rm NAME | run -- COMMAND [ARGS...]")
	args := flag.Args()
	if *path == "" || len(args) == 0 {
		return 0, usage
	}
	pass := os.Getenv("LOCKBOX_PASSPHRASE")
	if pass == "" {
		return 0, errors.New("LOCKBOX_PASSPHRASE is not set")
	}
	cmd, args := args[0], args[1:]
	name := ""
	switch cmd {
	case "set", "get", "rm":
		if len(args) != 1 {
			return 0, usage
		}
		if name = args[0]; !namePattern.MatchString(name) {
			return 0, fmt.Errorf("%q is not a valid name", name)
		}
	}
	missing := fmt.Errorf("there is no secret %q", name)
	switch cmd {
	case "set":
		val, err := io.ReadAll(os.Stdin)
		if err != nil {
			return 0, err
		}
		return 0, update(*path, pass, true, func(m map[string][]byte) error { m[name] = val; return nil })
	case "rm":
		return 0, update(*path, pass, false, func(m map[string][]byte) error {
			if _, ok := m[name]; !ok {
				return missing
			}
			delete(m, name)
			return nil
		})
	}
	m, err := load(*path, pass)
	if err != nil {
		return 0, err
	}
	switch cmd {
	case "get":
		v, ok := m[name]
		if !ok {
			return 0, missing
		}
		_, err := os.Stdout.Write(v)
		return 0, err
	case "list":
		for _, k := range slices.Sorted(maps.Keys(m)) {
			fmt.Println(k)
		}
		return 0, nil
	case "run":
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		if len(args) == 0 {
			return 0, usage
		}
		return start(m, args)
	}
	return 0, usage
}

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lockbox:", err)
		code = 1
	}
	os.Exit(code)
}
