package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/ingest"
	"github.com/brennanMKE/CraftySeaOtter/ledgerrepo"
)

// Limits of spec section 6.4.1.
const (
	maxSeedsPerRun    = 500 // "at most 500 cards a day": run the job once a day
	minSeedStars      = 1000
	minSeedDependents = 100
	// A seed with widelyUsed times that adoption may have an older release.
	widelyUsed              = 10
	releaseMonths           = 12
	widelyUsedReleaseMonths = 36
)

var majorRE = regexp.MustCompile(`^v[0-9]+$`)

const signalsName = "signals.jsonl"

type seedEntry struct {
	ingest.Seed
	ecosystem string
}

func loadSeeds(ledger string) ([]seedEntry, error) {
	var all []seedEntry
	for _, eco := range []string{"go", "swift"} {
		path := filepath.Join(ledger, "seeds", eco+".yaml")
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		got, seeds, err := ingest.ParseSeeds(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if got != eco {
			return nil, fmt.Errorf("%s: it is for %s", path, got)
		}
		for _, s := range seeds {
			all = append(all, seedEntry{s, eco})
		}
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("%s has no seed lists", ledger)
	}
	return all, nil
}

func loadVocabulary(ledger string) (*ingest.Vocabulary, error) {
	data, err := os.ReadFile(filepath.Join(ledger, "vocab", "keywords.yaml"))
	if err != nil {
		return nil, err
	}
	return ingest.ParseVocabulary(data)
}

// reviewed returns a lookup of the ledger's reviewed guidance, for
// ingest.Builder.Reviewed.
func reviewed(ledger string) func(id string) (*card.Guidance, error) {
	return func(id string) (*card.Guidance, error) {
		path, err := ledgerrepo.GuidancePath(id)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(ledger, path))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		g, _, err := ingest.ParseReviewed(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return g, nil
	}
}

// openForge returns clients that keep their answers on disk, outside any repo.
func openForge(env environment, cacheDir string, maxAge time.Duration) (*ingest.GitHub, *ingest.GoProxy, error) {
	if cacheDir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, nil, err
		}
		cacheDir = filepath.Join(base, "otto-registry", "github")
	}
	if err := outsideGit(cacheDir); err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, nil, err
	}
	o, p := env.github, env.proxy
	o.Cache, o.MaxAge = ingest.DiskCache(cacheDir), maxAge
	p.Cache, p.MaxAge = o.Cache, maxAge
	gh, err := ingest.NewGitHub(o)
	if err != nil {
		return nil, nil, err
	}
	modules, err := ingest.NewGoProxy(p)
	return gh, modules, err
}

type seedReport struct {
	added, present, unlicensed []string
	refused, notes             []string
}

func seedCmd(ctx context.Context, args []string, stdout, stderr io.Writer, env environment) error {
	fl := flag.NewFlagSet("seed", flag.ContinueOnError)
	ledger := fl.String("ledger", "", "")
	out := fl.String("out", "", "")
	cache := fl.String("cache", "", "")
	only := fl.String("only", "", "")
	rebuild := fl.Bool("rebuild", false, "")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	if *ledger == "" {
		return fmt.Errorf("%w: --ledger is required", errUsage)
	}
	if *out == "" {
		*out = *ledger
	}
	seeds, err := loadSeeds(*ledger)
	if err != nil {
		return err
	}
	vocab, err := loadVocabulary(*ledger)
	if err != nil {
		return err
	}
	// A day-old answer is good enough, so a run that stopped goes on for free.
	gh, modules, err := openForge(env, *cache, 24*time.Hour)
	if err != nil {
		return err
	}
	b := &ingest.Builder{Forge: gh, Modules: modules, Reviewed: reviewed(*ledger), NoSignals: true, Now: env.now}

	var rep seedReport
	var stopped error
	done := 0
	for _, s := range seeds {
		if *only != "" && !strings.EqualFold(s.Repo, *only) {
			continue
		}
		path, err := ledgerrepo.Path(strings.ToLower(s.Repo))
		if err != nil {
			rep.refused = append(rep.refused, s.Repo+": "+err.Error())
			continue
		}
		done++
		old, err := existing(filepath.Join(*out, path))
		if err != nil {
			rep.refused = append(rep.refused, s.Repo+": "+err.Error())
			continue
		}
		if old != nil && !*rebuild {
			rep.present = append(rep.present, s.Repo)
			continue
		}
		if len(rep.added) == maxSeedsPerRun {
			stopped = fmt.Errorf("stopped at %d new cards, the most for one day", maxSeedsPerRun)
			break
		}
		if err := replaceable(old); err != nil {
			rep.refused = append(rep.refused, s.Repo+": "+err.Error())
			continue
		}
		res, err := buildSeed(ctx, b, s, vocab, env.now())
		var limit *ingest.RateLimitError
		if errors.As(err, &limit) || ctx.Err() != nil {
			stopped = err
			break
		}
		if err != nil {
			rep.refused = append(rep.refused, s.Repo+": "+err.Error())
			fmt.Fprintf(stderr, "%s: refused\n", s.Repo)
			continue
		}
		if res.Card.PackageID != strings.ToLower(s.Repo) { // the repo has another name now
			path, err := ledgerrepo.Path(res.Card.PackageID)
			if err != nil {
				return err
			}
			there, err := existing(filepath.Join(*out, path))
			switch {
			case err != nil:
			case old != nil:
				err = fmt.Errorf("the repo is now %s, and a rebuild doesn't rename a card", res.Card.PackageID)
			case there != nil && !*rebuild:
				rep.present = append(rep.present, s.Repo)
				continue
			default:
				err = replaceable(there)
			}
			if err != nil {
				rep.refused = append(rep.refused, s.Repo+": "+err.Error())
				continue
			}
		}
		if _, err := ledgerrepo.Write(*out, res.Card); err != nil {
			return err
		}
		rep.added = append(rep.added, s.Repo)
		if res.Card.License == "" {
			rep.unlicensed = append(rep.unlicensed, s.Repo)
		}
		for _, w := range res.Warnings {
			rep.notes = append(rep.notes, s.Repo+": "+w)
		}
		fmt.Fprintf(stderr, "%s: %s\n", s.Repo, res.Card.Release.Tag)
	}
	rep.print(stdout, len(seeds), gh.Requests())
	if stopped != nil {
		return fmt.Errorf("%w; run the same command again to go on", stopped)
	}
	if *only != "" && done == 0 {
		return fmt.Errorf("%s is not in the seed lists", *only)
	}
	return nil
}

// existing reads the card at path, or returns nil if there is none.
func existing(path string) (*card.Card, error) {
	c, err := readCard(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return c, err
}

// replaceable refuses to build over a card that was withdrawn: a new card is active,
// and nothing here proves that the reason is gone (spec section 6.3).
func replaceable(old *card.Card) error {
	if old == nil || old.Status == card.StatusActive || old.Status == card.StatusDeprecated {
		return nil
	}
	return fmt.Errorf("its card is %s, and a rebuild doesn't change that", old.Status)
}

// buildSeed builds one seed's card, and refuses it if the repo isn't the one that
// was chosen or no longer meets the criteria.
func buildSeed(ctx context.Context, b *ingest.Builder, s seedEntry, vocab *ingest.Vocabulary, now time.Time) (*ingest.Result, error) {
	owner, name, err := ingest.ParseRepo(s.Repo)
	if err != nil {
		return nil, err
	}
	repo, err := b.Forge.Repo(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	switch yearAgo := now.AddDate(-1, 0, 0); {
	case repo.ID != s.RepoID:
		return nil, fmt.Errorf("the repo has id %d, not the %d in the seed list", repo.ID, s.RepoID)
	case repo.Archived:
		return nil, errors.New("the repo is archived")
	case repo.Fork:
		return nil, errors.New("the repo is a fork")
	case repo.CreatedAt.After(yearAgo):
		return nil, errors.New("the repo is less than 12 months old")
	case repo.Stars < minSeedStars && s.Dependents.Count < minSeedDependents:
		return nil, fmt.Errorf("%d stars and %d dependents are too few", repo.Stars, s.Dependents.Count)
	}
	res, err := b.Build(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	c := res.Card
	note := func(format string, args ...any) { res.Warnings = append(res.Warnings, fmt.Sprintf(format, args...)) }

	// The list's keywords come first, then the topics that count.
	var kws []string
	for _, k := range s.Keywords {
		if !slices.Contains(vocab.Keywords, k) {
			note("keyword %q is not in the vocabulary", k)
		} else if !slices.Contains(kws, k) {
			kws = append(kws, k)
		}
	}
	for _, k := range vocab.TopicKeywords(repo.Topics, c.Name+". "+repo.Description) {
		if !slices.Contains(kws, k) && !vocab.Covers(kws, k) {
			kws = append(kws, k)
		}
	}
	c.Keywords = kws[:min(len(kws), card.MaxKeywords)]
	if c.Tags == nil {
		c.Tags = &card.Tags{}
	}
	if len(s.Platform) > 0 {
		c.Tags.Platform = slices.Clone(s.Platform)
	}

	// The release rule can pick an older release than the tag the list was
	// admitted by, so either date will do.
	months := releaseMonths
	if repo.Stars >= widelyUsed*minSeedStars || s.Dependents.Count >= widelyUsed*minSeedDependents {
		months = widelyUsedReleaseMonths
	}
	recent := func(date string) bool {
		t, err := time.Parse(time.DateOnly, date[:min(len(date), len(time.DateOnly))])
		return err == nil && t.After(now.AddDate(0, -months, 0))
	}
	if !recent(c.Release.Date) && !recent(s.LatestDate) {
		return nil, fmt.Errorf("its latest release, %q, is more than %d months old", c.Release.Tag, months)
	}
	if s.LatestTag != c.Release.Tag {
		note("the seed list has tag %q, the card %q", s.LatestTag, c.Release.Tag)
	}
	i := slices.IndexFunc(c.Install, func(in card.Install) bool { return in.Ecosystem == s.ecosystem })
	if i < 0 {
		note("no %s install command", s.ecosystem)
	} else if s.ecosystem == "go" {
		module := strings.TrimPrefix(strings.TrimSuffix(c.Install[i].Command, "@"+c.Release.Tag), "go get ")
		if module != s.Package {
			note("the seed list has module %q, the card %q", s.Package, module)
		}
		// The root module of a repo such as an SDK doesn't include the module the
		// repo was chosen for, so its command would mislead.
		if sub, ok := strings.CutPrefix(s.Package, module+"/"); ok && !majorRE.MatchString(sub) {
			c.Install = slices.Delete(c.Install, i, i+1)
			note("no go install command: %q is a module of its own", s.Package)
		}
	}
	if license := s.License; license != "NOASSERTION" && license != c.License {
		note("the seed list has license %q, GitHub %q", license, c.License)
	}
	if ps := append(c.Validate(), c.Check(card.Policy{Keywords: vocab.Keywords})...); len(ps) > 0 {
		return nil, fmt.Errorf("the card fails a check: %s", ps[0])
	}
	return res, nil
}

func (r *seedReport) print(w io.Writer, total, requests int) {
	fmt.Fprintf(w, "%d seeds: %d cards added, %d already there, %d refused; %d requests to GitHub\n",
		total, len(r.added), len(r.present), len(r.refused), requests)
	for _, part := range []struct {
		title string
		lines []string
	}{
		{"Refused", r.refused},
		{"No license recognized by GitHub, for a person to read", r.unlicensed},
		{"Notes", r.notes},
	} {
		if len(part.lines) > 0 {
			fmt.Fprintf(w, "\n%s (%d):\n", part.title, len(part.lines))
			for _, l := range part.lines {
				fmt.Fprintln(w, "  "+l)
			}
		}
	}
}

// signalsCmd refreshes signals.jsonl for every package card in the ledger, and
// suspends the card of a repo that changed hands (spec section 6.3).
func signalsCmd(ctx context.Context, args []string, stdout io.Writer, env environment) error {
	fl := flag.NewFlagSet("signals", flag.ContinueOnError)
	ledger := fl.String("ledger", "", "")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	if *ledger == "" {
		return fmt.Errorf("%w: --ledger is required", errUsage)
	}
	cards, err := readCards(filepath.Join(*ledger, "cards"))
	if err != nil {
		return err
	}
	seeds, err := loadSeeds(*ledger)
	if err != nil {
		return err
	}
	dependents := map[string]int{}
	for _, s := range seeds {
		if s.Dependents.Count > 0 {
			dependents[strings.ToLower(s.Repo)] = s.Dependents.Count
		}
	}
	file := filepath.Join(*ledger, signalsName)
	stored, err := readSignals(file)
	if err != nil {
		return err
	}
	gh, err := ingest.NewGitHub(env.github)
	if err != nil {
		return err
	}
	byID := map[string]*card.Card{}
	for _, c := range cards {
		if c.Status != card.StatusRemoved {
			byID[c.PackageID] = c
		}
	}
	ids := slices.Sorted(maps.Keys(byID))
	got, err := gh.Signals(ctx, ids)
	if err != nil {
		return err
	}

	var lines bytes.Buffer
	enc := json.NewEncoder(&lines)
	var notes []string
	suspend := func(id string) error {
		c := byID[id]
		if c.Status != card.StatusActive && c.Status != card.StatusDeprecated {
			return nil
		}
		c.Status = card.StatusSuspended
		if _, err := ledgerrepo.Write(*ledger, c); err != nil {
			return err
		}
		notes = append(notes, id+": SUSPENDED, the repo's owner or node id changed")
		return nil
	}
	for _, id := range ids {
		s, old := got[id], stored[id]
		if s == nil {
			notes = append(notes, id+": the repo is gone or private; its old signals stay")
			s = old
		} else if s.PackageID != id && old == nil {
			notes = append(notes, id+": the repo is now "+s.PackageID+"; its signals are left out")
			// Without a stored identity, the id still names the owner.
			if owner, _, _ := strings.Cut(id, "/"); !strings.EqualFold(s.Owner, owner) {
				if err := suspend(id); err != nil {
					return err
				}
			}
			s = nil
		} else if old != nil && (s.RepoNodeID != old.RepoNodeID || !strings.EqualFold(s.Owner, old.Owner)) {
			// The old line keeps the identity the card was built for.
			s = old
			if err := suspend(id); err != nil {
				return err
			}
		}
		if s == nil {
			continue
		}
		s.PackageID = id
		s.AtLeast(byID[id].Release)
		if n, ok := dependents[id]; ok {
			s.DependentsPublic = &n
		}
		if err := enc.Encode(s); err != nil {
			return err
		}
	}
	if err := writeAtomic(file, lines.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "signals for %d of %d packages; %d requests to GitHub\n", bytes.Count(lines.Bytes(), []byte("\n")), len(ids), gh.Requests())
	for _, n := range notes {
		fmt.Fprintln(stdout, "  "+n)
	}
	return nil
}

func readSignals(file string) (map[string]*ingest.Signals, error) {
	out := map[string]*ingest.Signals{}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	for line := range bytes.Lines(data) {
		var s ingest.Signals
		if err := json.Unmarshal(line, &s); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out[s.PackageID] = &s
	}
	return out, nil
}

// readCards reads every card below a directory, which need not exist.
func readCards(dir string) ([]*card.Card, error) {
	var cards []*card.Card
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == dir {
			return nil
		} else if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		c, err := readCard(path)
		if err == nil {
			cards = append(cards, c)
		}
		return err
	})
	return cards, err
}
