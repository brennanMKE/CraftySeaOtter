// Package home manages the client's directory, ~/.otto: configuration, trusted
// keys, sync state, local cards and the lock that writers share. See
// docs/registry-spec.md sections 8.1, 8.6 and 16.8.
package home

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// WriteFile replaces a file in one step, so a reader sees the old content or the
// new, and a crash leaves one of them.
func WriteFile(path string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Chmod(0o644); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// ErrLocked means another process kept the lock for longer than Lock waited.
var ErrLocked = errors.New("another process is changing the directory")

const lockWait = 2 * time.Minute

// Lock takes the lock that every command that changes dir holds. It waits up to
// two minutes and calls waiting once if it has to. The system releases the lock
// if the process dies. Lookups need no lock.
func Lock(ctx context.Context, dir string, waiting func()) (unlock func(), err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for first := true; ; first = false {
		held, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("locking %s: %w", dir, err)
		}
		if held {
			return func() { f.Close() }, nil
		}
		if first && waiting != nil {
			waiting()
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, ErrLocked
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// State is state.json: what sync has accepted, by source and dataset.
type State struct {
	Datasets map[string]map[string]Accepted `json:"datasets"`
}

// Accepted is the last manifest that sync accepted for a dataset.
type Accepted struct {
	Serial  int64     `json:"serial"`  // the highest; older manifests are refused
	Checked time.Time `json:"checked"` // when the source last confirmed it
	// Unsigned is true if the manifest had no signature, as the config allowed.
	Unsigned bool `json:"unsigned,omitempty"`
	// SignedSerial is the highest serial that had a signature, while Unsigned is true.
	SignedSerial int64 `json:"signed_serial,omitempty"`
}

// ReadState reads state.json. A file that can't be read is an error, not an empty
// state: starting over would let an old manifest in.
func ReadState(dir string) (*State, error) {
	s := &State{Datasets: map[string]map[string]Accepted{}}
	path := filepath.Join(dir, "state.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	} else if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.Datasets == nil {
		s.Datasets = map[string]map[string]Accepted{}
	}
	return s, nil
}

// Floor returns the serial that the next manifest must reach. A serial without a
// signature doesn't bind a source that signs now: whoever could write to the source
// could have chosen it to block every later manifest. The last one with a signature
// still does.
func (s *State) Floor(source, dataset string, unsigned bool) int64 {
	a := s.Datasets[source][dataset]
	if a.Unsigned && !unsigned {
		return a.SignedSerial
	}
	return a.Serial
}

// Accept records a synced manifest and writes state.json. The serial never goes
// below Floor.
func (s *State) Accept(dir, source, dataset string, serial int64, unsigned bool, now time.Time) error {
	if s.Datasets[source] == nil {
		s.Datasets[source] = map[string]Accepted{}
	}
	a := Accepted{Serial: max(serial, s.Floor(source, dataset, unsigned)), Checked: now.UTC().Truncate(time.Second), Unsigned: unsigned}
	if unsigned {
		a.SignedSerial = s.Floor(source, dataset, false)
	}
	s.Datasets[source][dataset] = a
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(filepath.Join(dir, "state.json"), append(data, '\n'))
}
