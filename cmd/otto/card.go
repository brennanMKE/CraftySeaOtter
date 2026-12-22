package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/ingest"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/safetext"
)

const cardHelp = `  {name} card new <owner/repo>     Make a local card from a public GitHub repo
  {name} card edit <package_id>    Change a local card:
      --summary <text>
      --keyword <name>, --platform <name>, --runtime <name>
                                   Repeat for several; they replace the old ones
      --guidance <file>            YAML with use_when, avoid_when, alternatives,
                                   pitfalls and integration
  {name} card refresh [<id>...]    Update release facts and signals, at most once a
                                   day for each card
  {name} card rm <package_id>      Delete a local card

Local cards stay on this machine, and "find" marks them local. The next sync
drops one when a dataset has the package. "new" and "refresh" read GitHub's API;
set GITHUB_TOKEN for a higher rate limit. A token needs no permissions.
`

// githubAPI is a variable for tests; "" means GitHub's.
var githubAPI = ""

const refreshEvery = 24 * time.Hour

func (a *app) card(args []string) error {
	fs := a.flags()
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return err
	} else if err != nil {
		return usageError("%s", err)
	}
	args = fs.Args()
	if len(args) == 0 {
		return usageError("usage: %s card new|edit|refresh|rm", a.name)
	}
	switch args[0] {
	case "new":
		return a.cardNew(args[1:])
	case "edit":
		return a.cardEdit(args[1:])
	case "refresh":
		return a.cardRefresh(args[1:])
	case "rm":
		return a.cardRemove(args[1:])
	}
	return usageError("unknown card command %q; use new, edit, refresh or rm", args[0])
}

func newBuilder(db *index.DB) (*ingest.Builder, error) {
	gh, err := ingest.NewGitHub(ingest.Options{Token: os.Getenv("GITHUB_TOKEN"), BaseURL: githubAPI})
	if err != nil {
		return nil, err
	}
	b := &ingest.Builder{Forge: gh}
	if db != nil {
		b.Keyword = func(topic string) (string, bool) {
			k, _, ok, err := db.ResolveKeyword(topic)
			return k, ok && err == nil
		}
	}
	return b, nil
}

// forgeError gives an error from the builder its exit code.
func forgeError(id string, err error) error {
	var limit *ingest.RateLimitError
	var network *url.Error
	var moved *ingest.RetaggedError
	switch {
	case errors.As(err, &limit), errors.As(err, &network):
		return &cliError{exit: exitUnreachable, code: "unreachable", message: sprintf("%s: %s", id, err)}
	case errors.As(err, &moved):
		return &cliError{exit: exitRefused, code: "retagged", message: sprintf("%s: %s", id, err)}
	case errors.Is(err, ingest.ErrNotFound):
		return notFound(nil, "%s: no such public repo on GitHub", id)
	}
	return &cliError{exit: exitFailure, code: "failed", message: sprintf("%s: %s", id, err)}
}

// openIndexQuiet opens the index if there is a usable one.
func (a *app) openIndexQuiet() *index.DB {
	dir, err := a.homeDir()
	if err != nil {
		return nil
	}
	db, err := index.Open(dir)
	if err != nil {
		return nil
	}
	return db
}

func toLocal(res *ingest.Result) (*home.LocalCard, error) {
	l := &home.LocalCard{Card: res.Card, Owner: res.Identity.Owner, NodeID: res.Identity.NodeID}
	if res.Signals != nil {
		s, err := json.Marshal(res.Signals)
		if err != nil {
			return nil, err
		}
		l.Signals = s
	}
	return l, nil
}

func (a *app) cardNew(args []string) error {
	words, err := a.parse(a.flags(), args)
	if err != nil {
		return err
	}
	if len(words) != 1 {
		return usageError("usage: %s card new <owner/repo>", a.name)
	}
	owner, name, err := ingest.ParseRepo(strings.TrimSuffix(strings.TrimPrefix(words[0], "https://github.com/"), ".git"))
	if err != nil {
		return usageError("%q must be <owner>/<repo> on GitHub", words[0])
	}
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	ctx, stop := netContext()
	defer stop()
	db := a.openIndexQuiet()
	if db != nil {
		defer db.Close()
	}
	exists := func(id string) error {
		if _, err := home.ReadLocal(dir, id); !errors.Is(err, fs.ErrNotExist) {
			return &cliError{exit: exitFailure, code: "card_exists", message: sprintf("%s already has a local card; use `%s card edit` or `%[2]s card refresh`", id, a.name)}
		}
		if db == nil {
			return nil
		}
		r, err := db.Get(id)
		if err != nil {
			return err
		}
		if r != nil && r.Source != "local" {
			return &cliError{exit: exitFailure, code: "card_exists", message: sprintf("%s already has a card; see `%s show %[1]s`", id, a.name)}
		}
		return nil
	}
	id := strings.ToLower(owner + "/" + name)
	if err := exists(id); err != nil {
		return err
	}
	b, err := newBuilder(db)
	if err != nil {
		return err
	}
	res, err := b.Build(ctx, owner, name)
	if err != nil {
		return forgeError(id, err)
	}
	if res.Card.PackageID != id { // the repo was renamed
		if err := exists(res.Card.PackageID); err != nil {
			return err
		}
	}
	l, err := toLocal(res)
	if err != nil {
		return err
	}
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	if err := home.WriteLocal(dir, l); err != nil {
		return err
	}
	if err := a.rebuildLocal(ctx, dir); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(map[string]any{"package_id": l.Card.PackageID, "result": "created", "notes": append([]string{}, res.Warnings...)})
	}
	a.printf("Made a local card for %s.\n", l.Card.PackageID)
	a.printNotes(res.Warnings)
	if len(l.Card.Keywords) == 0 {
		a.printf("It has no keywords, so --keyword and --module won't find it. Add some with `%s card edit %s --keyword <name>`.\n", a.name, l.Card.PackageID)
	}
	return nil
}

// printNotes prints what the builder had to say, which can quote the repo.
func (a *app) printNotes(notes []string) {
	if len(notes) > 0 {
		a.printf("Notes, which may quote the repo:\n\n")
		a.block(notes)
	}
}

func (a *app) rebuildLocal(ctx context.Context, dir string) error {
	_, cfg, err := a.config()
	if err != nil {
		return err
	}
	report, err := a.refreshIndex(ctx, dir, cfg, true)
	if err != nil {
		return err
	}
	for _, r := range report.Refused {
		if r.Dataset == "local" {
			a.note("the local card for %s was left out: %s", r.PackageID, r.Reason)
		}
	}
	return nil
}

func (a *app) cardEdit(args []string) error {
	flags := a.flags()
	summary := flags.String("summary", "", "")
	guidance := flags.String("guidance", "", "")
	var keywords, platform, runtime listFlag
	flags.Var(&keywords, "keyword", "")
	flags.Var(&platform, "platform", "")
	flags.Var(&runtime, "runtime", "")
	words, err := a.parse(flags, args)
	if err != nil {
		return err
	}
	if len(words) != 1 {
		return usageError("usage: %s card edit <package_id> [changes]", a.name)
	}
	if *summary == "" && *guidance == "" && len(keywords)+len(platform)+len(runtime) == 0 {
		return usageError("nothing to change; see `%s help card`", a.name)
	}
	e := ingest.Edit{Summary: *summary, Platform: platform, Runtime: runtime}
	if *guidance != "" {
		data, err := os.ReadFile(*guidance)
		if err != nil {
			return usageError("--guidance: %s", err)
		}
		if e.Guidance, err = ingest.ParseGuidance(data); err != nil {
			return usageError("--guidance: %s", err)
		}
	}
	ctx, stop := netContext()
	defer stop()
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	l, err := a.readLocal(dir, words[0])
	if err != nil {
		return err
	}
	if len(keywords) > 0 {
		db, err := a.openIndex()
		if err != nil {
			return err
		}
		defer db.Close()
		if e.Keywords, err = a.resolveKeywords(db, keywords); err != nil {
			return err
		}
	}
	if e.Guidance != nil && e.Guidance.WrittenForRelease == "" && l.Card.Release != nil {
		e.Guidance.WrittenForRelease = l.Card.Release.Tag
	}
	if err := e.Apply(l.Card, card.SourceEvaluator); err != nil {
		return &cliError{exit: exitUsage, code: "refused", message: sprintf("the change was refused: %s", err)}
	}
	l.GuidanceEdited = l.GuidanceEdited || e.Guidance != nil
	if err := home.WriteLocal(dir, l); err != nil {
		return err
	}
	if err := a.rebuildLocal(ctx, dir); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(map[string]string{"package_id": l.Card.PackageID, "result": "changed"})
	}
	a.printf("Changed the local card for %s.\n", l.Card.PackageID)
	return nil
}

func (a *app) readLocal(dir, id string) (*home.LocalCard, error) {
	id = strings.ToLower(id)
	l, err := home.ReadLocal(dir, id)
	if errors.Is(err, fs.ErrNotExist) {
		ids, err := home.LocalIDs(dir)
		if err != nil {
			return nil, err
		}
		return nil, notFound(index.Closest(id, ids), "%s has no local card", id)
	}
	return l, err
}

func (a *app) cardRemove(args []string) error {
	words, err := a.parse(a.flags(), args)
	if err != nil {
		return err
	}
	if len(words) != 1 {
		return usageError("usage: %s card rm <package_id>", a.name)
	}
	ctx, stop := netContext()
	defer stop()
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	id := strings.ToLower(words[0])
	if err := home.RemoveLocal(dir, id); errors.Is(err, fs.ErrNotExist) {
		return notFound(nil, "%s has no local card", id)
	} else if err != nil {
		return err
	}
	if err := a.rebuildLocal(ctx, dir); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(map[string]string{"package_id": id, "result": "deleted"})
	}
	a.printf("Deleted the local card for %s.\n", id)
	return nil
}

type refreshResult struct {
	PackageID string   `json:"package_id"`
	Result    string   `json:"result"` // refreshed, recent, suspended or failed
	Message   string   `json:"message,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

func (a *app) cardRefresh(args []string) error {
	ids, err := a.parse(a.flags(), args)
	if err != nil {
		return err
	}
	ctx, stop := netContext()
	defer stop()
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	if len(ids) == 0 {
		if ids, err = home.LocalIDs(dir); err != nil {
			return err
		}
	}
	b, err := newBuilder(nil) // refreshing never touches keywords
	if err != nil {
		return err
	}
	exit, changed := 0, false
	var results []refreshResult
	for _, id := range ids {
		l, err := a.readLocal(dir, id)
		if err != nil {
			return err
		}
		r, err := refreshOne(ctx, dir, b, l)
		if err != nil {
			var ce *cliError
			if !errors.As(forgeError(l.Card.PackageID, err), &ce) {
				return err
			}
			r = refreshResult{PackageID: l.Card.PackageID, Result: "failed", Message: err.Error()}
			exit = max(exit, ce.exit)
		}
		if r.Result == "suspended" {
			exit = exitRefused
		}
		changed = changed || r.Result == "refreshed" || r.Result == "suspended"
		results = append(results, r)
	}
	if changed {
		if err := a.rebuildLocal(ctx, dir); err != nil {
			return err
		}
	}
	if a.json {
		if err := printList(a, results); err != nil {
			return err
		}
	} else {
		if len(results) == 0 {
			a.printf("There are no local cards.\n")
		}
		for _, r := range results {
			line := r.PackageID + ": " + r.Result
			if r.Message != "" {
				line += ": " + safetext.Line(r.Message)
			}
			a.printf("%s\n", line)
			a.printNotes(r.Notes)
		}
	}
	if exit != 0 {
		return exitError(exit)
	}
	return nil
}

func refreshOne(ctx context.Context, dir string, b *ingest.Builder, l *home.LocalCard) (refreshResult, error) {
	id := l.Card.PackageID
	var last struct {
		ObservedAt time.Time `json:"observed_at"`
	}
	age := func() time.Duration { return time.Since(last.ObservedAt) } // negative if the clock was wrong
	if json.Unmarshal(l.Signals, &last) == nil && age() >= 0 && age() < refreshEvery {
		return refreshResult{PackageID: id, Result: "recent", Message: "refreshed less than a day ago"}, nil
	}
	res, err := b.Refresh(ctx, l.Card, ingest.Identity{Owner: l.Owner, NodeID: l.NodeID})
	if err != nil {
		return refreshResult{}, err
	}
	next, err := toLocal(res)
	if err != nil {
		return refreshResult{}, err
	}
	next.GuidanceEdited = l.GuidanceEdited && next.Card.Guidance != nil && next.Card.Guidance.Source != card.SourceRepo
	if next.Signals == nil {
		next.Signals = l.Signals
	}
	if err := home.WriteLocal(dir, next); err != nil {
		return refreshResult{}, err
	}
	r := refreshResult{PackageID: next.Card.PackageID, Result: "refreshed", Notes: slices.Clone(res.Warnings)}
	if res.PreviousID != "" {
		r.Message = "renamed from " + res.PreviousID
		if err := home.RemoveLocal(dir, res.PreviousID); err != nil {
			return refreshResult{}, err
		}
	}
	if res.Suspended != "" {
		r.Result, r.Message = "suspended", res.Suspended+"; check who controls the repo now before using it"
	}
	return r, nil
}
