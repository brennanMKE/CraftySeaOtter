package ingest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

const (
	webURL       = "https://github.com/"
	guidancePath = ".otto/guidance.yaml"
	timeLayout   = "2006-01-02T15:04:05Z"

	maxHistory   = card.MaxPrevious
	maxSummary   = 300 // characters
	maxLanguages = 5
	// minLanguage is the share of a repo's code, in percent, that a language needs
	// to become a tag. It keeps out build scripts.
	minLanguage = 10
)

// ErrPrivate means the forge says the repo is private. Public cards are never
// made for one, even if the client's token can read it.
var ErrPrivate = errors.New("the repo is private")

// ErrInvalidCard means the forge's facts don't make a valid card.
var ErrInvalidCard = errors.New("the forge's facts do not make a valid card")

// RetaggedError means the tag of the card's current release now points at another
// commit. The card is left alone: replaced code under a known version is what an
// attack looks like.
type RetaggedError struct{ Tag, Was, Now string }

func (e *RetaggedError) Error() string {
	return fmt.Sprintf("release tag %q moved from commit %s to %s; the card was not changed", e.Tag, e.Was, e.Now)
}

// Builder makes cards from a forge's facts.
type Builder struct {
	Forge Forge
	// Modules proves that a Go module path other than the repo's own leads to the
	// repo. If it is nil, such a module gets no install command.
	Modules Modules
	// Keyword maps a repo topic to a keyword of the vocabulary. If it is nil, new
	// cards have no keywords.
	Keyword func(topic string) (keyword string, ok bool)
	// Reviewed returns the registry's reviewed guidance for a package, or nil. It
	// is used if the repo publishes none that passes the checks. An error, or
	// guidance that fails a check, stops the build, so that it is never lost.
	Reviewed func(packageID string) (*card.Guidance, error)
	// NoSignals leaves Result.Signals nil and saves two requests per repo.
	NoSignals bool
	// Now is the time signals are observed at; nil means time.Now. It never
	// affects a card.
	Now func() time.Time
}

// Identity is what the registry stores to notice that a repo changed hands. It is
// not part of the card.
type Identity struct {
	Owner  string `json:"owner"`
	NodeID string `json:"repo_node_id"`
}

// Result is a built card and what was learned along the way.
type Result struct {
	Card     *card.Card
	Identity Identity
	// Signals is nil when the card was suspended, and with NoSignals.
	Signals *Signals
	// Suspended says why Refresh suspended the card, or is empty.
	Suspended string
	// PreviousID is the card's old id if the repo was renamed.
	PreviousID string
	// Warnings name what was left out of the card, and anything else a person may
	// want to know. They can quote text from the repo, always with %q.
	Warnings []string
}

// finish refuses a card that doesn't validate.
func (r *Result) finish() (*Result, error) {
	if err := validate(r.Card); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Result) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

// Build makes a new card for a public repo's latest version; the package comment
// says which that is. It returns ErrNoRelease, ErrPrivate or ErrNotFound if there is nothing to describe.
func (b *Builder) Build(ctx context.Context, owner, name string) (*Result, error) {
	return b.build(ctx, owner, name, "")
}

// BuildTag is Build for one tag, chosen by an operator. The tag need not be a
// published release: then the card has no notes URL, and its date is the
// annotated tag's or the commit's.
func (b *Builder) BuildTag(ctx context.Context, owner, name, tag string) (*Result, error) {
	if tag == "" {
		return nil, errors.New("ingest: no tag given")
	}
	return b.build(ctx, owner, name, tag)
}

func (b *Builder) build(ctx context.Context, owner, name, tag string) (*Result, error) {
	repo, err := b.repo(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	res := &Result{Identity: Identity{repo.Owner, repo.NodeID}}
	if !strings.EqualFold(repo.Owner+"/"+repo.Name, owner+"/"+name) {
		res.warn("the repo is now %s/%s", repo.Owner, repo.Name)
	}
	h, err := b.history(ctx, repo, res)
	if err != nil {
		return nil, err
	}
	var rel *card.Release
	if tag != "" {
		rel, err = b.taggedRelease(ctx, h, tag, res)
	} else if len(h.rels) == 0 {
		return nil, noRelease(h)
	} else {
		rel, err = b.release(ctx, h, h.rels[0])
	}
	if err != nil {
		return nil, err
	}
	if rel.Previous, err = b.previous(ctx, h, rel, res); err != nil {
		return nil, err
	}

	c := &card.Card{
		Schema:    card.SchemaVersion,
		PackageID: packageID(repo),
		Name:      repo.Name,
		Repo:      webURL + repo.Owner + "/" + repo.Name,
		License:   repo.License,
		Status:    card.StatusActive,
		Release:   rel,
	}
	res.Card = c
	if repo.License == "" {
		res.warn("the forge recognizes no license")
	}
	c.Summary = b.summary(c, repo, res)
	if err := b.languages(ctx, repo, c); err != nil {
		return nil, err
	}
	b.keywords(repo, c)
	if err := b.releaseFiles(ctx, h, res); err != nil {
		return nil, err
	}
	if err := b.guidance(ctx, repo, res); err != nil {
		return nil, err
	}
	if !b.NoSignals {
		if res.Signals, err = b.signals(ctx, h, c.Release); err != nil {
			return nil, err
		}
	}
	return res.finish()
}

// Refresh brings a card up to date with its repo. prev is not modified.
//
// It changes only what comes from the repo: release facts, with the current
// release moved to previous, and the license, documents and Go and Swift install
// commands. Guidance is replaced only if the repo publishes its own or Reviewed has
// some; everything else was edited by people or evaluators and stays. A release
// that is not newer than the card's changes no release facts, unless the card's
// own version was retracted.
//
// stored is the identity recorded when the card was built. If the repo's owner or
// node id differs, the result is prev with status suspended and nothing else
// changed. A new name with the same owner and node id only renames the card. A
// card that is suspended, yanked or removed is returned unchanged; Refresh never
// lifts a suspension.
func (b *Builder) Refresh(ctx context.Context, prev *card.Card, stored Identity) (*Result, error) {
	if stored.Owner == "" || stored.NodeID == "" {
		return nil, errors.New("ingest: refresh needs the stored owner and node id")
	}
	if err := validate(prev); err != nil {
		return nil, err
	}
	id, err := card.ParseID(prev.PackageID)
	if err != nil || id.Kind != card.KindPackage || id.Company != "" || !strings.HasPrefix(prev.Repo, webURL) {
		return nil, errors.New("ingest: only a public GitHub package can be refreshed")
	}
	owner, name, err := ParseRepo(strings.TrimPrefix(prev.Repo, webURL))
	if err != nil {
		return nil, err
	}
	c, err := clone(prev)
	if err != nil {
		return nil, err
	}
	repo, err := b.Forge.Repo(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	res := &Result{Card: c, Identity: stored}
	switch {
	case repo.NodeID != stored.NodeID:
		res.Suspended = "the repo's node id changed"
	case !strings.EqualFold(repo.Owner, stored.Owner):
		res.Suspended = "the repo's owner changed"
	}
	switch c.Status {
	case card.StatusSuspended, card.StatusYanked, card.StatusRemoved:
		res.warn("the card is %s and was not refreshed", c.Status)
		return res, nil
	}
	if res.Suspended != "" {
		c.Status = card.StatusSuspended
		return res.finish()
	}
	if repo.Private {
		return nil, ErrPrivate
	}
	if newID := packageID(repo); newID != c.PackageID {
		res.PreviousID = c.PackageID
		c.PackageID, c.Name = newID, repo.Name
	}
	c.Repo = webURL + repo.Owner + "/" + repo.Name

	h, err := b.history(ctx, repo, res)
	if err != nil {
		return nil, err
	}
	rels := h.rels
	curDate, _ := time.Parse(timeLayout, c.Release.Date)
	newer := len(rels) > 0 && rels[0].Tag != c.Release.Tag &&
		Newer(rels[0].Tag, rels[0].PublishedAt, c.Release.Tag, curDate)

	back := !newer && len(rels) > 0 && h.withdrawn(c.Release.Tag)

	if err := b.checkTag(ctx, h, c.Release, newer || back, res); err != nil {
		return nil, err
	}
	if newer || back {
		rel, err := b.release(ctx, h, rels[0])
		if err != nil {
			return nil, err
		}
		if back {
			res.warn("version %q was retracted; the card went back to %q", c.Release.Tag, rel.Tag)
			rel.Previous, err = b.previous(ctx, h, rel, res)
			if err != nil {
				return nil, err
			}
		} else {
			rel.Previous = rotate(c.Release, rel.Tag)
		}
		c.Release = rel
	} else if i := slices.IndexFunc(rels, func(r described) bool { return r.Tag == c.Release.Tag }); i >= 0 && rels[i].published && c.Release.NotesURL == "" {
		// The card was built from a tag, and its release was published since.
		c.Release.Date, c.Release.NotesURL = formatTime(rels[i].PublishedAt), notesURL(repo, c.Release.Tag)
	} else if res.PreviousID != "" && c.Release.NotesURL != "" {
		c.Release.NotesURL = notesURL(repo, c.Release.Tag)
	}
	// Install commands name the repo, and a retraction can come after the card.
	if newer || back || res.PreviousID != "" || h.refused[c.Release.Tag] == whyRetracted {
		if err := b.releaseFiles(ctx, h, res); err != nil {
			return nil, err
		}
	}
	c.License = repo.License
	if err := b.guidance(ctx, repo, res); err != nil {
		return nil, err
	}
	if !b.NoSignals {
		if res.Signals, err = b.signals(ctx, h, c.Release); err != nil {
			return nil, err
		}
	}
	return res.finish()
}

// checkTag compares the card's current release tag with the forge.
func (b *Builder) checkTag(ctx context.Context, h *history, rel *card.Release, newer bool, res *Result) error {
	commit, err := b.commit(ctx, h, rel.Tag)
	switch {
	case errors.Is(err, ErrNotFound):
		res.warn("the tag of the card's release %q is gone", rel.Tag)
		return nil
	case err != nil:
		return err
	case commit == rel.Commit:
		return nil
	}
	moved := &RetaggedError{Tag: rel.Tag, Was: rel.Commit, Now: commit}
	if !newer {
		return moved
	}
	// The newer release stands on its own; previous keeps the recorded commit.
	res.warn("release tag %q moved from commit %s to %s", moved.Tag, moved.Was, moved.Now)
	return nil
}

// rotate returns the previous list for a card whose release cur is replaced.
func rotate(cur *card.Release, newTag string) []card.PreviousRelease {
	prev := []card.PreviousRelease{{Tag: cur.Tag, Commit: cur.Commit, Date: cur.Date}}
	for _, p := range cur.Previous {
		if p.Tag != newTag && p.Tag != cur.Tag {
			prev = append(prev, p)
		}
	}
	return prev[:min(len(prev), card.MaxPrevious)]
}

func (b *Builder) repo(ctx context.Context, owner, name string) (*Repo, error) {
	repo, err := b.Forge.Repo(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	if repo.Private {
		return nil, ErrPrivate
	}
	return repo, nil
}

func packageID(repo *Repo) string { return strings.ToLower(repo.Owner + "/" + repo.Name) }

// history is what a repo has released.
type history struct {
	repo *Repo
	all  []Release // as the forge reports them
	// rels are what a card can describe, newest first. Unless they are the repo's
	// releases, there are at most maxHistory+1.
	rels []described
	// rule is set if rels were picked by the rule for tags, and tagsOnly if they are
	// the version tags of a repo that publishes no releases.
	rule     *tagRule
	tagsOnly bool
	refused  map[string]string // tag to why the rule for tags refused it, also if rule is nil
	commits  map[string]string // tag to commit
}

// history reads the releases and tags, and picks what a card can describe.
func (b *Builder) history(ctx context.Context, repo *Repo, res *Result) (*history, error) {
	h := &history{repo: repo, commits: map[string]string{}}
	var err error
	if h.all, err = b.Forge.Releases(ctx, repo.Owner, repo.Name); err != nil {
		return nil, err
	}
	tags, complete, err := b.Forge.Tags(ctx, repo.Owner, repo.Name)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		h.commits[t.Name] = t.Commit
	}
	stable := stableTags(tags)
	if ok, err := b.tagHistory(ctx, h, stable, complete, res); ok || err != nil {
		return h, err
	}
	for _, r := range eligible(h.all) {
		h.rels = append(h.rels, described{r, true})
	}
	if slices.ContainsFunc(h.all, func(r Release) bool { return !r.Draft }) {
		if len(h.rels) > 0 && len(stable) > 0 {
			latest, ok := parseVersion(h.rels[0].Tag)
			if tag, _ := parseVersion(stable[0].Name); ok && tag.compare(latest) > 0 {
				res.warn("tag %q is newer than the latest release, %q", stable[0].Name, h.rels[0].Tag)
			}
		}
		return h, nil
	}
	h.tagsOnly = true
	if len(stable) == 0 {
		return h, nil
	}
	res.warn("the repo publishes no releases; the card describes version tags and has no notes URL")
	if !complete {
		res.warn("the repo has more tags than were read; a higher version may be missing")
	}
	h.rels, err = b.dated(ctx, h, stable[:min(len(stable), maxHistory+1)])
	return h, err
}

// tagDate is when an annotated tag was made, or its commit.
func (b *Builder) tagDate(ctx context.Context, repo *Repo, tag, commit string) (time.Time, error) {
	t, err := b.Forge.Tag(ctx, repo.Owner, repo.Name, tag)
	if err != nil {
		return time.Time{}, fmt.Errorf("resolve tag %q: %w", tag, err)
	}
	if t.Commit != commit {
		return time.Time{}, fmt.Errorf("tag %q moved while it was read", tag)
	}
	return b.tagTime(ctx, repo, t)
}

// commit resolves a tag, without a request if the tag list had it.
func (b *Builder) commit(ctx context.Context, h *history, tag string) (string, error) {
	if c, ok := h.commits[tag]; ok {
		return c, nil
	}
	t, err := b.Forge.Tag(ctx, h.repo.Owner, h.repo.Name, tag)
	if err != nil {
		return "", err
	}
	return t.Commit, nil
}

// previous lists the releases before rel, newest first.
func (b *Builder) previous(ctx context.Context, h *history, rel *card.Release, res *Result) ([]card.PreviousRelease, error) {
	var prev []card.PreviousRelease
	relDate, _ := time.Parse(timeLayout, rel.Date)
	for _, r := range h.rels {
		if len(prev) == card.MaxPrevious {
			break
		}
		if r.Tag == rel.Tag || !Newer(rel.Tag, relDate, r.Tag, r.PublishedAt) {
			continue
		}
		old, err := b.release(ctx, h, r)
		if errors.Is(err, ErrNotFound) {
			res.warn("previous release %q was left out: its tag is gone", r.Tag)
			continue
		} else if errors.Is(err, ErrInvalidCard) {
			res.warn("previous release %q was left out: %s", r.Tag, err)
			continue
		} else if err != nil {
			return nil, err
		}
		prev = append(prev, card.PreviousRelease{Tag: old.Tag, Commit: old.Commit, Date: old.Date})
	}
	return prev, nil
}

func noRelease(h *history) error {
	why := "it has no release and no stable version tag"
	if !h.tagsOnly {
		why = fmt.Sprintf("its %d most recent releases are drafts, pre-releases or Go submodule releases", len(h.all))
	}
	return fmt.Errorf("%s/%s: %w; %s", h.repo.Owner, h.repo.Name, ErrNoRelease, why)
}

func (b *Builder) release(ctx context.Context, h *history, r described) (*card.Release, error) {
	commit, err := b.commit(ctx, h, r.Tag)
	if err != nil {
		return nil, fmt.Errorf("resolve the tag of release %q: %w", r.Tag, err)
	}
	rel := &card.Release{Tag: r.Tag, Commit: commit, Date: formatTime(r.PublishedAt)}
	if r.published {
		rel.NotesURL = notesURL(h.repo, r.Tag)
	}
	return rel, checkReleaseText(h.repo, rel)
}

// checkReleaseText runs the content checks on a release. Git allows almost any text
// in a tag, and the author chooses it.
func checkReleaseText(repo *Repo, rel *card.Release) error {
	probe := &card.Card{Repo: webURL + repo.Owner + "/" + repo.Name, Release: rel}
	return problemsError(probe.Check(card.Policy{}))
}

// taggedRelease describes the tag an operator asked for.
func (b *Builder) taggedRelease(ctx context.Context, h *history, tag string, res *Result) (*card.Release, error) {
	if isPrereleaseTag(tag) || isSubmoduleTag(tag) {
		return nil, fmt.Errorf("tag %q names a pre-release or a Go submodule: %w", tag, ErrNoRelease)
	}
	for _, r := range h.all {
		if r.Tag != tag {
			continue
		}
		if len(eligible([]Release{r})) == 0 {
			return nil, fmt.Errorf("release %q is a draft or a pre-release: %w", tag, ErrNoRelease)
		}
		return b.release(ctx, h, described{r, true})
	}
	commit, err := b.commit(ctx, h, tag)
	if err != nil {
		return nil, fmt.Errorf("resolve tag %q: %w", tag, err)
	}
	date, err := b.tagDate(ctx, h.repo, tag, commit)
	if err != nil {
		return nil, err
	}
	res.warn("tag %q has no published release among the most recent ones; its date comes from git and the card has no notes URL", tag)
	rel := &card.Release{Tag: tag, Commit: commit, Date: formatTime(date)}
	return rel, checkReleaseText(h.repo, rel)
}

func notesURL(repo *Repo, tag string) string {
	return webURL + repo.Owner + "/" + repo.Name + "/releases/tag/" + escapePath(tag)
}

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

var linkRE = regexp.MustCompile(`(?i)\(?\b(?:[a-z][a-z0-9+.-]*://|www\.)\S*`)

// summary turns the repo's description into one that passes the content checks,
// which refuse links to other hosts.
func (b *Builder) summary(c *card.Card, repo *Repo, res *Result) string {
	s := clean(linkRE.ReplaceAllString(repo.Description, " "))
	s = strings.TrimRight(s, " :-–—|")
	if utf8.RuneCountInString(s) > maxSummary {
		s = strings.TrimSpace(string([]rune(s)[:maxSummary-1])) + "…"
	}
	if s == "" {
		res.warn("the repo has no usable description; the summary is a placeholder")
		return "No description on GitHub."
	}
	check := func(s string) []card.Problem {
		return (&card.Card{Repo: c.Repo, Summary: s}).Check(card.Policy{})
	}
	ps := check(s)
	if len(ps) == 0 {
		return s
	}
	var kept string
	for sentence := range strings.SplitAfterSeq(s, ". ") {
		if len(check(kept+sentence)) > 0 {
			break
		}
		kept += sentence
	}
	if kept = strings.TrimSpace(kept); kept != "" {
		res.warn("the repo's description was refused (%s); the summary has only its beginning", ps[0].Message)
		return kept
	}
	res.warn("the repo's description was refused (%s); the summary is a placeholder", ps[0].Message)
	return "No usable description on GitHub."
}

// clean removes characters a card refuses and puts text on one line.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r == utf8.RuneError, unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point),
			unicode.Is(unicode.Variation_Selector, r) && r != 0xFE0F:
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

var tagNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_.+#-]*$`)

func (b *Builder) languages(ctx context.Context, repo *Repo, c *card.Card) error {
	sizes, err := b.Forge.Languages(ctx, repo.Owner, repo.Name)
	if err != nil {
		return err
	}
	var total float64 // a float can't overflow
	var names []string
	for n, size := range sizes {
		total += math.Max(0, float64(size))
		names = append(names, n)
	}
	slices.SortFunc(names, func(x, y string) int {
		return cmp.Or(cmp.Compare(sizes[y], sizes[x]), strings.Compare(x, y))
	})
	var langs []string
	for _, n := range names {
		slug := strings.ReplaceAll(strings.ToLower(n), " ", "-")
		if len(langs) < maxLanguages && sizes[n] > 0 && float64(sizes[n])*100 >= total*minLanguage &&
			tagNameRE.MatchString(slug) && !slices.Contains(langs, slug) {
			langs = append(langs, slug)
		}
	}
	if len(langs) > 0 {
		c.Tags = &card.Tags{Lang: langs}
	}
	return nil
}

func (b *Builder) keywords(repo *Repo, c *card.Card) {
	if b.Keyword == nil {
		return
	}
	for _, t := range repo.Topics {
		if k, ok := b.Keyword(t); ok && len(c.Keywords) < card.MaxKeywords && !slices.Contains(c.Keywords, k) {
			c.Keywords = append(c.Keywords, k)
		}
	}
}

// releaseFiles sets docs and install from the files at the release's commit.
func (b *Builder) releaseFiles(ctx context.Context, h *history, res *Result) error {
	c, repo := res.Card, h.repo
	files, err := b.Forge.RootFiles(ctx, repo.Owner, repo.Name, c.Release.Commit)
	if err != nil {
		return fmt.Errorf("list the files of release %q: %w", c.Release.Tag, err)
	}
	docs := card.Docs{Readme: findReadme(files)}
	if slices.Contains(files, "AGENTS.md") {
		docs.Agents = "AGENTS.md"
	}
	c.Docs = nil
	if docs != (card.Docs{}) {
		c.Docs = &docs
	}

	// Commands for other ecosystems were not written here; keep them.
	old := c.Install
	c.Install = nil
	var langs, platforms []string
	if slices.Contains(files, "go.mod") {
		langs, platforms = []string{"go"}, goPlatforms
		var in card.Install
		mod, err := b.Forge.File(ctx, repo.Owner, repo.Name, c.Release.Commit, "go.mod")
		if err == nil {
			if in, err = goInstall(repo, c.Release.Tag, mod); err == nil {
				var why string
				if why, err = b.wrongModule(ctx, h, in, c.Release); err != nil {
					return err
				} else if why != "" {
					err = errors.New(why)
				}
			}
		} else if !errors.Is(err, ErrUnusable) {
			return err
		}
		if err != nil {
			res.warn("no Go install command: %s", err)
		} else {
			b.addInstall(res, in)
		}
	}
	if slices.Contains(files, "Package.swift") {
		manifest, err := b.Forge.File(ctx, repo.Owner, repo.Name, c.Release.Commit, "Package.swift")
		if err != nil && !errors.Is(err, ErrUnusable) {
			return err
		}
		declared, ok := swiftPlatforms(string(manifest))
		if !ok || err != nil {
			res.warn("Package.swift declares its platforms in a way that can't be read")
		}
		langs = append(langs, "swift")
		for _, p := range declared {
			if !slices.Contains(platforms, p) {
				platforms = append(platforms[:len(platforms):len(platforms)], p)
			}
		}
		if v, ok := parseVersion(c.Release.Tag); !ok || !v.patch {
			res.warn("no Swift install command: tag %q is not a full version", c.Release.Tag)
		} else {
			b.addInstall(res, card.Install{
				Ecosystem: "swift",
				Command:   "swift package add-dependency " + c.Repo + " --from " + strings.TrimPrefix(c.Release.Tag, "v"),
			})
		}
	}
	addTags(c, langs, platforms)
	for _, in := range old {
		if in.Ecosystem != "go" && in.Ecosystem != "swift" {
			c.Install = append(c.Install, in)
		}
	}
	return nil
}

// goPlatforms are the platforms of a Go module. A module declares none, and the
// toolchain builds for all of them, so this is a default and not a fact. It is
// wrong for a module that wraps one system's API; edit such a card.
var goPlatforms = []string{"linux", "macos", "windows"}

// addTags makes sure a card is tagged with the languages it can be used from, and
// fills in platforms if it has none. Tags that are there may have been edited.
func addTags(c *card.Card, langs, platforms []string) {
	if len(langs)+len(platforms) == 0 {
		return
	}
	if c.Tags == nil {
		c.Tags = &card.Tags{}
	}
	for _, l := range langs {
		if !slices.Contains(c.Tags.Lang, l) {
			c.Tags.Lang = append(c.Tags.Lang, l)
		}
	}
	if len(c.Tags.Platform) == 0 {
		c.Tags.Platform = slices.Sorted(slices.Values(platforms))
	}
}

var (
	swiftCommentRE   = regexp.MustCompile(`(?m)(^|\s)//.*$|(?s:/\*.*?\*/)`)
	swiftStringRE    = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`)
	swiftPackageRE   = regexp.MustCompile(`\bPackage\s*\(`)
	swiftPlatformsRE = regexp.MustCompile(`^platforms\s*:\s*(\[[^\]]*\])?`)
	swiftPlatformRE  = regexp.MustCompile(`\.(\w+)\(`)
	swiftNames       = map[string][]string{ // as the tags of Apple's built-in cards
		"macOS": {"macos"}, "iOS": {"ios", "ipados"}, "tvOS": {"tvos"},
		"watchOS": {"watchos"}, "visionOS": {"visionos"}, "linux": {"linux"},
	}
)

// swiftPlatforms reads the platforms list of a Package.swift, without running it.
// A package without the list supports every Apple platform, by SwiftPM's rules.
// The list says nothing about Linux, so neither does the result. It returns false
// if there is no Package(...) or its list is not written out in place.
func swiftPlatforms(manifest string) ([]string, bool) {
	// Strings go first, because a URL in one looks like a comment.
	code := swiftCommentRE.ReplaceAllString(swiftStringRE.ReplaceAllString(manifest, `""`), "")
	start := swiftPackageRE.FindStringIndex(code)
	if start == nil {
		return nil, false
	}
	// Only the call's own argument counts: conditions deeper inside, such as
	// .when(platforms: [.linux]), have the same label.
	depth, word := 0, false
	for i := start[1]; i < len(code) && depth >= 0; i++ {
		switch c := code[i]; {
		case strings.IndexByte("([{", c) >= 0:
			depth++
		case strings.IndexByte(")]}", c) >= 0:
			depth--
		case depth == 0 && !word && c == 'p':
			if m := swiftPlatformsRE.FindStringSubmatch(code[i:]); m != nil {
				out := swiftPlatformTags(m[1])
				return out, len(out) > 0
			}
		}
		word = code[i] == '_' || code[i] >= '0' && code[i] <= '9' || code[i]|0x20 >= 'a' && code[i]|0x20 <= 'z'
	}
	return []string{"ios", "ipados", "macos", "tvos", "visionos", "watchos"}, true
}

func swiftPlatformTags(list string) []string {
	var out []string
	for _, p := range swiftPlatformRE.FindAllStringSubmatch(list, -1) {
		for _, tag := range swiftNames[p[1]] {
			if !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	return out
}

// addInstall adds a command only if it passes the checks clients run again.
func (b *Builder) addInstall(res *Result, in card.Install) {
	probe := &card.Card{Repo: res.Card.Repo, Release: res.Card.Release, Install: []card.Install{in}}
	if ps := probe.CheckInstall(nil); len(ps) > 0 {
		res.warn("no %s install command: it %s", in.Ecosystem, ps[0].Message)
		return
	}
	res.Card.Install = append(res.Card.Install, in)
}

func findReadme(files []string) string {
	rank := func(f string) int {
		return slices.Index([]string{"readme.md", "readme.markdown", "readme.rst", "readme.adoc", "readme.txt", "readme"}, strings.ToLower(f))
	}
	best := ""
	for _, f := range slices.Sorted(slices.Values(files)) {
		if r := rank(f); r >= 0 && (best == "" || r < rank(best)) {
			best = f
		}
	}
	return best
}

var (
	goModuleRE = regexp.MustCompile(`^module[ \t]+("[^"]*"|` + "`[^`]*`" + `|[^\s"` + "`" + `(]+)$`)
	goPathRE   = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)*$`)
	goMajorRE  = regexp.MustCompile(`/v([0-9]+)$`)
	gopkgRE    = regexp.MustCompile(`^gopkg\.in/.+\.v([0-9]+)$`)
)

// goInstall reads the module path from go.mod and checks that "go get" of it at
// the release's tag can work. A path on github.com must be this repo's: another
// one is a fork's, or an old name of the repo, which someone else could take, so
// card.CheckInstall refuses it. A Module on any other host is only what the
// author wrote, and the caller must prove it.
func goInstall(repo *Repo, tag string, goMod []byte) (in card.Install, err error) {
	module := goModulePath(string(goMod))
	if !goPathRE.MatchString(module) {
		return in, errors.New("go.mod has no usable module path")
	}
	v, ok := parseVersion(tag)
	if !ok || !v.patch || !isGoVersion(tag) {
		return in, fmt.Errorf("tag %q is not a Go version", tag)
	}
	base, fits := fitsMajor(module, v)
	if !fits {
		return in, fmt.Errorf("module path %q does not fit version %q", module, tag)
	}
	own := "github.com/" + repo.Owner + "/" + repo.Name
	if strings.HasPrefix(module, "github.com/") && !strings.EqualFold(base, own) {
		return in, fmt.Errorf("go.mod names another repo's module, %q", module)
	}
	in = card.Install{Ecosystem: "go", Command: "go get " + module + "@" + tag}
	if module != own {
		in.Module = module
	}
	return in, nil
}

// sameCommit reports whether "go get" of a module at the release's tag fetches the
// release's commit. That is stronger than comparing repo URLs, and it holds where
// they differ: golang.org/x/net comes from another host than its mirror on GitHub.
func (b *Builder) sameCommit(ctx context.Context, module string, rel *card.Release) (bool, error) {
	if b.Modules == nil {
		return false, nil
	}
	commit, err := b.Modules.Commit(ctx, module, rel.Tag)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoOrigin) {
		return false, nil
	}
	return err == nil && commit == rel.Commit, err
}

// wrongModule says why a command from goInstall must not be on the card, or returns
// "". The rule for tags may have refused the release, and the card describes it only
// because the repo has nothing better. And the module proxy keeps the first commit
// it saw for a version, so after a tag moved "go get" fetches other code than the
// card names.
func (b *Builder) wrongModule(ctx context.Context, h *history, in card.Install, rel *card.Release) (string, error) {
	if why := h.refused[rel.Tag]; why != "" {
		return why, nil
	}
	if in.Module != "" && !strings.HasPrefix(in.Module, "github.com/") {
		same, err := b.sameCommit(ctx, in.Module, rel)
		if err == nil && !same {
			return fmt.Sprintf("nothing proves that module %q is this repo's", in.Module), nil
		}
		return "", err
	}
	if b.Modules == nil {
		return "", nil
	}
	module := cmp.Or(in.Module, "github.com/"+h.repo.Owner+"/"+h.repo.Name)
	commit, err := b.Modules.Commit(ctx, module, rel.Tag)
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrNoOrigin):
		return "", nil // nothing speaks against the repo's own path
	case err != nil:
		return "", err
	case commit != rel.Commit:
		return whyMoved, nil
	}
	return "", nil
}

func goModulePath(mod string) string {
	block := false
	for line := range strings.SplitSeq(mod, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case block:
			line = "module " + line
		case strings.HasPrefix(line, "module") && strings.TrimSpace(strings.TrimPrefix(line, "module")) == "(":
			block = true
			continue
		}
		if m := goModuleRE.FindStringSubmatch(line); m != nil {
			return strings.Trim(m[1], "\"`")
		}
		if block {
			return ""
		}
	}
	return ""
}

// guidance sets the card's guidance: the repo's own if it publishes some that
// passes the checks, else the registry's reviewed guidance, else what the card had.
func (b *Builder) guidance(ctx context.Context, repo *Repo, res *Result) error {
	if own, err := b.repoGuidance(ctx, repo, res); own || err != nil || b.Reviewed == nil {
		return err
	}
	g, err := b.Reviewed(res.Card.PackageID)
	if err != nil || g == nil {
		return err
	}
	if err := checkGuidance(res.Card, g); err != nil {
		return fmt.Errorf("the reviewed guidance for %s was refused: %w", res.Card.PackageID, err)
	}
	res.Card.Guidance = g
	return nil
}

// repoGuidance copies .otto/guidance.yaml from the default branch. It reports
// false if the file is missing or fails a check.
func (b *Builder) repoGuidance(ctx context.Context, repo *Repo, res *Result) (bool, error) {
	data, err := b.Forge.File(ctx, repo.Owner, repo.Name, "", guidancePath)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil && !errors.Is(err, ErrUnusable) {
		return false, err
	}
	var g *card.Guidance
	if err == nil {
		g, err = ParseGuidance(data)
	}
	if err == nil {
		g.Source = card.SourceRepo
		err = checkGuidance(res.Card, g)
	}
	if err != nil {
		res.warn("%s was refused: %s", path.Base(guidancePath), err)
		return false, nil
	}
	res.Card.Guidance = g
	return true, nil
}

func clone(c *card.Card) (*card.Card, error) {
	data, err := c.Canonical()
	if err != nil {
		return nil, err
	}
	return card.Decode(data)
}

func validate(c *card.Card) error {
	return problemsError(c.Validate())
}

func problemsError(ps []card.Problem) error {
	if len(ps) == 0 {
		return nil
	}
	msgs := make([]string, len(ps))
	for i, p := range ps {
		msgs[i] = p.String()
	}
	return fmt.Errorf("%w: %s", ErrInvalidCard, strings.Join(msgs, "; "))
}
