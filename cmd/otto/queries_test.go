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

// TestPhrases searches for packages with phrases that people type. A package must be
// among the first 5 packages; up to 5 built-ins are listed ahead of them. The phrases
// guard the synonyms in ledger/vocab/keywords.yaml and the seeds' keywords.
func TestPhrases(t *testing.T) {
	c := ledgerHome(t)
	for _, q := range []struct {
		lang, words, want string
		found             bool
	}{
		{"swift", "command line flags", "apple/swift-argument-parser", true},
		{"swift", "parse command line arguments", "apple/swift-argument-parser", true},
		{"go", "build a CLI with subcommands", "urfave/cli", true},
		{"go", "args parser", "alecthomas/kong", true},
		{"go", "send an email", "wneessen/go-mail", true},
		{"swift", "load images from the web", "onevcat/kingfisher", true},
		{"go", "postgres driver", "jackc/pgx", true},
		{"go", "talk to redis", "redis/go-redis", true},
		{"go", "web framework", "gin-gonic/gin", true},
		{"go", "http router", "go-chi/chi", true},
		{"go", "validate struct fields", "go-playground/validator", true},
		{"go", "JWT tokens", "golang-jwt/jwt", true},
		{"go", "sso login", "coreos/go-oidc", true},
		{"go", "passkey login", "go-webauthn/webauthn", true},
		{"swift", "mock objects in tests", "brightify/cuckoo", true},
		{"go", "fake data for tests", "brianvoe/gofakeit", true},
		{"go", "schedule a cronjob", "go-co-op/gocron", true},
		{"go", "background job queue", "riverqueue/river", true},
		{"go", "kafka consumer", "segmentio/kafka-go", true},
		{"go", "read an excel file", "qax-os/excelize", true},
		{"go", "generate a PDF", "pdfcpu/pdfcpu", true},
		{"go", "progress bar", "schollz/progressbar", true},
		{"go", "read config from environment variables", "caarlos0/env", true},
		{"go", "database migrations", "golang-migrate/migrate", true},
		{"go", "markdown to html", "yuin/goldmark", true},
		{"go", "scrape a website", "puerkitobio/goquery", true},
		{"swift", "parse HTML", "scinfu/swiftsoup", true},
		{"swift", "read YAML", "jpsim/yams", true},
		{"swift", "unzip a file", "weichsel/zipfoundation", true},
		{"swift", "extract a tar archive", "weichsel/zipfoundation", true},
		{"swift", "sqlite database", "groue/grdb.swift", true},
		{"swift", "keychain wrapper", "square/valet", true},
		{"swift", "auto update", "sparkle-project/sparkle", true},
		{"swift", "crash reporting", "kstenerud/kscrash", true},
		{"swift", "in-app purchases", "revenuecat/purchases-ios", true},
		{"go", "websocket server", "coder/websocket", true},
		{"go", "fuzzy search", "sahilm/fuzzy", true},
		{"go", "distributed tracing", "open-telemetry/opentelemetry-go", true},
		{"go", "watch files for changes", "fsnotify/fsnotify", true},
		{"go", "compare semantic versions", "masterminds/semver", true},
		{"swift", "auto layout constraints", "snapkit/snapkit", true},
		{"go", "take credit card payments", "stripe/stripe-go", true},

		// Too few of the words are on the card. A synonym for the others would also
		// match searches that mean something else; guidance would fix these.
		{"go", "terminal user interface", "charmbracelet/bubbletea", false},
		{"go", "run cron jobs", "go-co-op/gocron", false},
		{"go", "scrape a web page", "puerkitobio/goquery", false},
		{"go", "retry failed requests", "go-resty/resty", false},
		{"go", "single sign on", "coreos/go-oidc", false},
		{"go", "compare version numbers", "masterminds/semver", false},
	} {
		var ids []string
		for _, r := range lines[struct {
			PackageID string `json:"package_id"`
		}](t, c.ok("find", q.words, "--lang", q.lang, "--json")) {
			if r.PackageID != "" && !strings.Contains(r.PackageID, ":") {
				ids = append(ids, r.PackageID)
			}
		}
		switch found := slices.Contains(ids[:min(5, len(ids))], q.want); {
		case q.found && !found:
			t.Errorf("%q (%s): %s is not among the first 5 packages of %v", q.words, q.lang, q.want, ids)
		case !q.found && found:
			t.Logf("%q (%s): now finds %s; update the table", q.words, q.lang, q.want)
		}
	}
}
