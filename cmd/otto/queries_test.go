package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// ledgerHome is a home with the cards and the vocabulary in ledger/.
func ledgerHome(t *testing.T) *cli {
	t.Helper()
	c := newCLI(t)
	var cards []*card.Card
	for _, dir := range []string{"../../ledger/builtin", "../../ledger/cards"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			k, err := card.Decode(data)
			cards = append(cards, k)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	indextest.Write(t, c.home, "all", indextest.Dataset{Cards: cards, NoVocab: true})
	for _, name := range []string{"keywords.yaml", "modules.yaml", "blueprints.yaml"} {
		write(t, filepath.Join(c.home, "datasets", "all", name), read(t, "../../ledger/vocab/"+name))
	}
	c.ok("index")
	return c
}

// TestRealQueries searches the ledger's real cards as an agent would. It pins
// what the matching rule finds, and what it is known to miss, so that a change to
// the rule or the weights can be judged.
//
// On 2026-12-21 the rules compared on these 20 queries as follows. "Any word"
// finds more, but answers a search for something the index lacks with cards that
// only share a word, and a person or an agent can't tell the difference.
//
//	at least half of the words   15 in the top 5,  2.0 cards listed on average
//	at least a third             16 in the top 5,  7.8 cards
//	any word                     18 in the top 5, 11.7 cards
func TestRealQueries(t *testing.T) {
	c := ledgerHome(t)
	const top, partial, miss = "top 5", "partial match", "missed"
	for _, q := range []struct{ lang, words, want, where string }{
		{"swift", "encrypt a file with a password", "platform:apple/cryptokit", top},
		{"swift", "send push notification", "platform:apple/usernotifications", top},
		{"go", "parse command line flags", "stdlib:go/flag", top},
		{"swift", "repeat an event every week", "platform:apple/foundation.calendar.recurrencerule", top},
		{"swift", "sign in with passkeys", "platform:apple/authenticationservices", top},
		{"go", "read a CSV file", "stdlib:go/encoding/csv", top},
		{"swift", "download data over HTTP", "platform:apple/foundation.urlsession", top},
		{"go", "write structured logs as JSON", "stdlib:go/log/slog", top},
		{"go", "hash a password", "stdlib:go/crypto/pbkdf2", top},
		{"swift", "show a PDF document", "platform:apple/pdfkit", top},
		{"swift", "sell a subscription in the app", "platform:apple/storekit", top},
		{"go", "query a SQL database", "stdlib:go/database/sql", top},
		{"go", "render HTML pages from templates", "stdlib:go/html/template", top},
		{"go", "upload files to S3", "kolonnade/poikile", top},
		{"go", "create a zip archive", "stdlib:go/archive/zip", top},
		{"go", "send push notification", "appleboy/go-fcm", top},

		// These cards have no guidance yet, so the words people use aren't on them.
		{"swift", "store an API token securely", "platform:apple/security", partial},
		{"swift", "save records in a local database", "platform:apple/swiftdata", partial},
		{"go", "encrypt a file with a password", "stdlib:go/crypto/cipher", miss},
		{"go", "make an HTTP request", "stdlib:go/net/http", miss},
		{"swift", "read text from a photo", "platform:apple/vision.recognizetextrequest", miss},

		// The index has no card for these, and says so.
		{"swift", "watch a folder for changes", "", miss},
		{"go", "watch a folder for changes", "", miss},
	} {
		var ids, some []string
		for _, r := range lines[struct {
			PackageID  string   `json:"package_id"`
			PackageIDs []string `json:"package_ids"`
		}](t, c.ok("find", q.words, "--lang", q.lang, "--json")) {
			if r.PackageID != "" {
				ids = append(ids, r.PackageID)
			}
			some = append(some, r.PackageIDs...)
		}
		got := miss
		switch {
		case slices.Contains(ids[:min(5, len(ids))], q.want):
			got = top
		case slices.Contains(some, q.want):
			got = partial
		}
		if q.want == "" && len(ids) > 0 {
			t.Errorf("%q (%s): lists %v, but the index has no such card", q.words, q.lang, ids)
		}
		switch {
		case got == q.where:
		case q.where == top:
			t.Errorf("%q (%s): %s is not in the top 5 of %v", q.words, q.lang, q.want, ids)
		default:
			t.Logf("%q (%s): %s was %s and is now %s; update the table", q.words, q.lang, q.want, strings.ToLower(q.where), got)
		}
	}
}
