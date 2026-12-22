package index_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// A dataset that yanked a package wins over a local card, even when its own card
// can't be read.
func TestLocalCardDoesNotReplaceARefusedCard(t *testing.T) {
	dir := t.TempDir()
	yanked := indextest.Package("e/held", "s")
	yanked.Status = card.StatusYanked
	h := indextest.Write(t, dir, "d", indextest.Dataset{Cards: []*card.Card{yanked}})
	if err := os.Remove(filepath.Join(dir, "cards", h["e/held"]+".json")); err != nil {
		t.Fatal(err)
	}
	if err := home.WriteLocal(dir, &home.LocalCard{Card: indextest.Package("e/held", "local"), Signals: json.RawMessage(`{}`), Owner: "e", NodeID: "R"}); err != nil {
		t.Fatal(err)
	}
	r := build(t, dir)
	if row, err := open(t, dir).Get("e/held"); err != nil || row != nil {
		t.Errorf("the local card took the place of a yanked one: %+v, %v", row, err)
	}
	// The local card is kept, and the report says why it isn't used.
	if len(r.LocalReplaced) != 0 || len(r.Refused) != 2 || r.Refused[1].Dataset != "local" || !strings.Contains(r.Refused[1].Reason, "the dataset d has this package") {
		t.Errorf("report: %+v", r)
	}
}

func TestForkReplacesOnlyPublicCards(t *testing.T) {
	dir := t.TempDir()
	theirs := indextest.Package("acme:git.acme.internal/a/auth", "Sign-in", "passkeys")
	fork := indextest.Package("beta:git.beta.internal/a/auth", "Sign-in", "passkeys")
	fork.Upstream = theirs.PackageID
	indextest.Write(t, dir, "acme/a", indextest.Dataset{Cards: []*card.Card{theirs}})
	indextest.Write(t, dir, "beta/a", indextest.Dataset{Cards: []*card.Card{fork}})
	build(t, dir)
	expect(t, find(t, open(t, dir), index.Query{}), theirs.PackageID, fork.PackageID)
}
