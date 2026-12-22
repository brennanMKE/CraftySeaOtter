package home

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// LocalCard is a card made on this machine, local/<owner>/<repo>.json (spec
// section 8.6). It never leaves the machine.
type LocalCard struct {
	Card *card.Card
	// Signals is a line of signals.jsonl, or nil.
	Signals json.RawMessage
	// Owner and NodeID identify the repo, to notice one that changed hands.
	Owner, NodeID string
	// GuidanceEdited says that the guidance was written on this machine. The card
	// then calls its source evaluator, since the format has no word for that.
	GuidanceEdited bool
}

type localFile struct {
	Card           json.RawMessage `json:"card"`
	Signals        json.RawMessage `json:"signals,omitempty"`
	Owner          string          `json:"owner"`
	NodeID         string          `json:"repo_node_id"`
	GuidanceEdited bool            `json:"guidance_edited,omitempty"`
}

const localDir = "local"

// localPath returns the file of a local card. Only a public package can have one.
func localPath(dir, id string) (string, error) {
	p, err := card.ParseID(id)
	if err != nil {
		return "", err
	}
	if p.Kind != card.KindPackage || p.Company != "" {
		return "", errors.New("a local card must be for a public package, <owner>/<repo>")
	}
	return filepath.Join(dir, localDir, filepath.FromSlash(p.Path)+".json"), nil
}

// ReadLocal reads a local card. The error matches fs.ErrNotExist if there is none.
func ReadLocal(dir, id string) (*LocalCard, error) {
	path, err := localPath(dir, id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f localFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s is not a local card", path)
	}
	c, err := card.DecodeKnown(f.Card)
	if err != nil {
		return nil, fmt.Errorf("%s: the card can't be decoded", path)
	}
	if c.PackageID != id {
		return nil, fmt.Errorf("%s: the card is for another package", path)
	}
	return &LocalCard{c, f.Signals, f.Owner, f.NodeID, f.GuidanceEdited}, nil
}

// WriteLocal stores a local card.
func WriteLocal(dir string, l *LocalCard) error {
	path, err := localPath(dir, l.Card.PackageID)
	if err != nil {
		return err
	}
	raw, err := l.Card.Canonical()
	if err != nil {
		return err
	}
	data, err := json.Marshal(localFile{raw, l.Signals, l.Owner, l.NodeID, l.GuidanceEdited})
	if err != nil {
		return err
	}
	return WriteFile(path, append(data, '\n'))
}

// RemoveLocal deletes a local card. The error matches fs.ErrNotExist if there is
// none.
func RemoveLocal(dir, id string) error {
	path, err := localPath(dir, id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	os.Remove(filepath.Dir(path)) // the owner's directory, if it is now empty
	return nil
}

// LocalIDs lists the packages that have a local card.
func LocalIDs(dir string) ([]string, error) {
	var ids []string
	owners, err := os.ReadDir(filepath.Join(dir, localDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	for _, o := range owners {
		if !o.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(dir, localDir, o.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			name, ok := strings.CutSuffix(f.Name(), ".json")
			id := o.Name() + "/" + name
			if _, err := localPath(dir, id); ok && err == nil {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids, nil
}
