package main

import (
	"cmp"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
)

const showHelp = `Prints the card as Markdown, then its signals, links and install command.

The install command is checked again before it is printed: it must have the form
of its ecosystem and name the package's own module, a version in it must be the
card's release, the card must be active or deprecated, an incubating package must
pin its release, and "{name} verify" must not have found a mismatch. A command that
fails is withheld, with the reason. This command is offline: it says whether
"{name} verify" has compared the release with the repo, but doesn't do it. If the
command's module is on another host than the repo, it names the host: "{name} verify"
doesn't check that the module leads to the repo. In JSON that is "unchecked_host".
If the config lists git_hosts for a company's source, a command that fetches from any
other place is withheld.
`

// withheld is an install command that is not shown.
type withheld struct {
	Ecosystem string `json:"ecosystem"`
	Reason    string `json:"reason"`
}

// shownInstall is an install command that passed the checks.
type shownInstall struct {
	card.Install
	// UncheckedHost is the host in the command's module path if that isn't the
	// card's repo. verify compares the release with the repo only.
	UncheckedHost string `json:"unchecked_host,omitempty"`
}

type links struct {
	Repo    string `json:"repo,omitempty"`
	Readme  string `json:"readme,omitempty"`
	Agents  string `json:"agents,omitempty"`
	Release string `json:"release,omitempty"`
	Docs    string `json:"docs,omitempty"`
}

// showResult is the output of show --json. The card has no install field:
// commands appear only in Install, after the check.
type showResult struct {
	PackageID       string          `json:"package_id"`
	CardHash        string          `json:"card_hash"`
	Source          string          `json:"source"`
	Status          string          `json:"status"`
	Activity        string          `json:"activity,omitempty"`
	Guidance        string          `json:"guidance"`
	Flags           []string        `json:"flags"`
	ReplacedBy      string          `json:"replaced_by_fork,omitempty"`
	Card            json.RawMessage `json:"card"`
	Signals         *index.Signals  `json:"signals,omitempty"`
	Links           links           `json:"links"`
	Install         []shownInstall  `json:"install"`
	InstallWithheld []withheld      `json:"install_withheld"`
	Verified        *time.Time      `json:"release_verified_at"` // null if never compared with the repo
	// VerifyFirst is true if the source is unsigned and this release was not
	// verified on this machine.
	VerifyFirst bool `json:"verify_first,omitempty"`
}

// lookup finds the package named by the only argument and reads its card.
func (a *app) lookup(command string, args []string) (*index.Row, *card.Card, error) {
	words, err := a.parse(a.flags(), args)
	if err != nil {
		return nil, nil, err
	}
	if len(words) != 1 {
		return nil, nil, usageError("usage: %s %s <package_id>", a.name, command)
	}
	id := strings.ToLower(words[0])
	if _, err := card.ParseID(id); err != nil {
		return nil, nil, usageError("%q: %s", words[0], err)
	}
	db, err := a.openIndex()
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	r, err := db.Get(id)
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		similar, err := db.SimilarIDs(id)
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, notFound(similar, "%s has no card in the index", id)
	}
	c, err := db.Card(r)
	if err != nil {
		return nil, nil, &cliError{exit: exitFailure, code: "bad_card", message: sprintf("%s: card %s refused: %s", id, r.CardHash, err)}
	}
	return r, c, nil
}

func (a *app) show(args []string) error {
	r, c, err := a.lookup("show", args)
	if err != nil {
		return err
	}
	at, mismatch, checked := a.releaseCheck(r, c)
	src, refused, err := a.sourceNow(r, c)
	if err != nil {
		return err
	}
	if refused != nil { // an earlier check doesn't count for it
		at, checked = nil, "Don't install it: "+refused.Error()+"."
	}
	install, held := checkInstall(r, c, mismatch, src, refused)
	rest := *c
	rest.Install = nil
	if a.json {
		body, err := rest.Canonical()
		if err != nil {
			return err
		}
		return a.printJSON(showResult{
			PackageID: r.PackageID, CardHash: r.CardHash, Source: sourceName(r), Status: r.Status, Activity: r.Activity,
			Guidance: r.Guidance, Flags: rowFlags(r), ReplacedBy: r.ReplacedBy, Card: body, Signals: r.Signals,
			Links: cardLinks(c), Install: install, InstallWithheld: held, Verified: at,
			VerifyFirst: r.Unsigned && at == nil,
		})
	}

	md, err := rest.Markdown()
	if err != nil {
		return err
	}
	// Markdown names the hash of the card it was given. Ours lacks the install
	// command, so put back the hash the stored card was verified against.
	hash, err := rest.Hash()
	if err != nil {
		return err
	}
	a.out.WriteString(a.boldHeadings(strings.Replace(string(md), hash, r.CardHash, 1)))

	a.heading("In this index")
	a.printf("Status: %s\n", a.word(r.Status))
	if r.Activity != "" {
		a.printf("Activity: %s\n", a.word(r.Activity))
	}
	a.printf("Source: %s\nguidance: %s\n", sourceName(r), r.Guidance)
	if r.Guidance == "none" {
		if c.BuiltIn() {
			a.printf("Read the vendor's documentation, linked below, before using it.\n")
		} else {
			a.printf("Read the repo's own documentation, linked below, before using it.\n")
		}
	}
	if r.Fallback {
		a.printf("%s: another dataset's version of this card was refused, and this one may be older. Run `%s sync`.\n", a.word("older_copy"), a.name)
	}
	if r.Unsigned {
		a.printf("%s: the source %s has no signing key, so nothing proves who wrote this card.\n", a.word("unsigned"), r.Source)
	}
	if r.Source == "local" {
		a.printf("This card was made on this machine. No registry has checked it.\n")
	}
	if r.GuidanceStale {
		a.printf("%s: the guidance was written for an older release.\n", a.word("guidance_stale"))
	}
	if r.Stage == string(card.StageIncubating) {
		a.printf("%s: not yet proven. Ask the person before depending on it.\n", a.word("incubating"))
	}
	if r.ReplacedBy != "" {
		a.printf("A company fork replaces it in search results: %s\n", r.ReplacedBy)
	}
	if s := r.Signals; s != nil {
		var f fields
		f.count("dependents_public", s.DependentsPublic)
		f.count("reported_users", s.ReportedUsers)
		f.count("stars", s.Stars)
		f.count("forks", s.Forks)
		f.count("open_issues", s.OpenIssues)
		f.count("commits_90d", s.Commits90d)
		f.count("contributors_12m", s.Contributors12m)
		f.count("releases_12m", s.Releases12m)
		f.add("last_release_date", s.LastReleaseDate)
		f.add("pushed_at", s.PushedAt)
		f.add("created_at", s.CreatedAt)
		f.add("observed_at", s.ObservedAt)
		a.heading("Signals")
		a.block(f)
	}
	l := cardLinks(c)
	var f fields
	f.add("repo", l.Repo)
	f.add("readme", l.Readme)
	f.add("agents", l.Agents)
	f.add("release", l.Release)
	f.add("docs", l.Docs)
	if len(f) > 0 {
		a.heading("Links")
		a.block(f)
	}
	if c.BuiltIn() {
		return nil
	}
	a.heading("Install")
	a.printf("%s\n", checked)
	if r.Unsigned && at == nil && !mismatch && refused == nil {
		a.printf("%s. The source %s is unsigned, so only that check ties this release to its repo.\n", a.style(styleYellow, sprintf("Run `%s verify %s` before you install it", a.name, r.PackageID)), r.Source)
	}
	if len(c.Install) == 0 {
		a.printf("The card has no install command.\n")
	}
	if len(install) > 0 {
		a.printf("\n")
		var lines []string
		for _, in := range install {
			lines = append(lines, in.Command)
		}
		a.block(lines)
		var hosts []string
		for _, in := range install {
			if h := in.UncheckedHost; h != "" && !slices.Contains(hosts, h) {
				hosts = append(hosts, h)
				a.printf("%s: the command fetches from %s, not from the card's repo. `%s verify` did not check that host.\n", a.style(styleYellow, "Not checked"), h, a.name)
			}
		}
	}
	for _, h := range held {
		a.printf("%s an install command: %s.\n", a.style(styleYellow, "Withheld"), h.Reason)
	}
	return nil
}

// checkInstall separates the install commands that are safe to print from those
// that are not (spec section 11). mismatch says that the release is known not to
// match its repo. src and refused are from sourceNow. The reasons hold no card text but
// a host name.
func checkInstall(r *index.Row, c *card.Card, mismatch bool, src *home.Source, refused error) (ok []shownInstall, held []withheld) {
	ok, held = []shownInstall{}, []withheld{}
	for _, in := range c.Install {
		one := *c
		one.Install = []card.Install{in}
		reason := ""
		switch {
		case r.Status != string(card.StatusActive) && r.Status != string(card.StatusDeprecated):
			reason = "the package is " + r.Status
		case mismatch:
			reason = "the release did not match its repo"
		case refused != nil:
			reason = refused.Error()
		default:
			if ps := one.CheckInstall(nil); len(ps) > 0 {
				reason = "it " + ps[0].Message
			} else if c.Stage == card.StageIncubating && !pinned(in, c.Release) {
				reason = "the package is incubating and the command does not pin the card's release"
			} else if !namesRelease(in, c.Release) {
				reason = "it names a version that is not the card's release"
			} else if host := foreignHost(in, src); host != "" {
				reason = sprintf("it names a place on %s that is not under the git_hosts in the config for the source %s", host, src.Name)
			}
		}
		if reason == "" {
			ok = append(ok, shownInstall{in, uncheckedHost(in, c.Repo)})
		} else {
			held = append(held, withheld{in.Ecosystem, reason})
		}
	}
	return ok, held
}

var hostNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)

// foreignHost returns the host of a place that a command which passed CheckInstall
// names, or its module path, if the source doesn't allow that place, or "".
func foreignHost(in card.Install, src *home.Source) string {
	if src == nil {
		return ""
	}
	path := in.Command[strings.LastIndex(in.Command, " ")+1:]
	if in.Ecosystem == "swift" { // the URL can have a version after it
		path = strings.TrimPrefix(strings.Fields(in.Command)[3], "https://")
	}
	path, _, _ = strings.Cut(path, "@")
	for _, p := range []string{path, in.Module} {
		if p != "" && !src.AllowsPath(strings.TrimSuffix(p, "/")) {
			host, _, _ := strings.Cut(p, "/")
			if !hostNameRE.MatchString(host) { // nothing has checked an unused module path
				return "another host"
			}
			return strings.ToLower(host)
		}
	}
	return ""
}

// uncheckedHost returns the host that a command which passed CheckInstall fetches
// from, if its module path isn't the repo's own, or "". CheckInstall lets a module
// on another host through, and has then checked that it is a plain host name. A
// swift command always names the repo.
func uncheckedHost(in card.Install, repo string) string {
	if in.Ecosystem != "go" {
		return ""
	}
	f := strings.Fields(in.Command)
	path, _, _ := strings.Cut(f[len(f)-1], "@")
	host, _, _ := strings.Cut(path, "/")
	if u, err := url.Parse(repo); err == nil && strings.EqualFold(host, u.Host) {
		return "" // CheckInstall allows only the repo's own path there
	}
	return strings.ToLower(host)
}

// pinned reports whether a command that passed CheckInstall names exactly the
// card's release.
func pinned(in card.Install, rel *card.Release) bool {
	if rel == nil || rel.Tag == "" {
		return false
	}
	switch in.Ecosystem {
	case "go":
		_, version, _ := strings.Cut(in.Command, "@")
		return version == rel.Tag
	case "swift":
		_, version, _ := strings.Cut(in.Command, " --exact ")
		return version == strings.TrimPrefix(rel.Tag, "v")
	}
	return false
}

// namesRelease reports whether a command that passed CheckInstall names no version
// or the card's release. A Go command can also name a branch or a commit, and
// forges serve the commits of a fork under the original's path.
func namesRelease(in card.Install, rel *card.Release) bool {
	version, prefix := "", ""
	switch in.Ecosystem {
	case "go":
		_, version, _ = strings.Cut(in.Command, "@")
	case "swift":
		if f := strings.Fields(in.Command); len(f) > 5 {
			version, prefix = f[5], "v"
		}
	}
	return version == "" || rel != nil && version == strings.TrimPrefix(rel.Tag, prefix)
}

// githubRepo returns the URL of a repo on GitHub without a trailing slash, or "".
func githubRepo(repo string) string {
	u, err := url.Parse(repo)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(u.String(), "/"), ".git")
}

// cardLinks builds links to documents at the released commit, so they show what
// the card describes. Other hosts lay out their URLs differently, so their
// cards give paths.
func cardLinks(c *card.Card) links {
	l := links{Repo: c.Repo, Docs: c.DocsURL}
	base := ""
	if c.Release != nil {
		l.Release = c.Release.NotesURL
		if repo := githubRepo(c.Repo); repo != "" {
			base = repo + "/blob/" + url.PathEscape(cmp.Or(c.Release.Commit, c.Release.Tag)) + "/"
		}
	}
	if c.Docs != nil {
		file := func(p string) string {
			if p == "" || base == "" {
				return p
			}
			return base + (&url.URL{Path: p}).EscapedPath()
		}
		l.Readme, l.Agents = file(c.Docs.Readme), file(c.Docs.Agents)
	}
	return l
}

// boldHeadings styles the headings of rendered Markdown, and nothing in a fence.
func (a *app) boldHeadings(md string) string {
	if !a.color {
		return md
	}
	lines := strings.Split(md, "\n")
	fence := ""
	for i, l := range lines {
		switch {
		case fence != "":
			if l == fence {
				fence = ""
			}
		case strings.HasPrefix(l, "```"):
			fence = strings.TrimSuffix(l, "text")
		case strings.HasPrefix(l, "#"):
			lines[i] = a.style(styleBold, l)
		}
	}
	return strings.Join(lines, "\n")
}

// release is one line of history --json.
type release struct {
	PackageID  string `json:"package_id"`
	Tag        string `json:"tag"`
	Commit     string `json:"commit"`
	Date       string `json:"date"`
	NotesURL   string `json:"notes_url,omitempty"`
	CompareURL string `json:"compare_url,omitempty"` // changes since the release before it
}

func (a *app) history(args []string) error {
	r, c, err := a.lookup("history", args)
	if err != nil {
		return err
	}
	if c.BuiltIn() {
		a.note("%s ships with a %s and has no releases of its own", r.PackageID, map[card.Kind]string{card.KindPlatform: "platform", card.KindStdlib: "language"}[c.Kind])
		return nil
	}
	if c.Release == nil {
		a.note("%s has no releases on its card", r.PackageID)
		return nil
	}
	list := []release{{PackageID: r.PackageID, Tag: c.Release.Tag, Commit: c.Release.Commit, Date: c.Release.Date, NotesURL: c.Release.NotesURL}}
	for _, p := range c.Release.Previous {
		list = append(list, release{PackageID: r.PackageID, Tag: p.Tag, Commit: p.Commit, Date: p.Date})
	}
	if repo := githubRepo(c.Repo); repo != "" {
		for i := range len(list) - 1 {
			list[i].CompareURL = repo + "/compare/" + url.PathEscape(list[i+1].Commit) + "..." + url.PathEscape(list[i].Commit)
		}
	}
	if a.json {
		for _, rel := range list {
			if err := a.printJSON(rel); err != nil {
				return err
			}
		}
		return nil
	}
	a.printf("%s: the %d newest %s on the card. A card keeps at most %d.\n\n", a.style(styleCyan, r.PackageID), len(list), plural(len(list), "release", "releases"), card.MaxPrevious+1)
	var f fields
	for _, rel := range list {
		f.add("release", rel.Tag)
		f.add("  date", rel.Date)
		f.add("  commit", rel.Commit)
		f.add("  notes", rel.NotesURL)
		f.add("  changes", rel.CompareURL)
	}
	a.block(f)
	return nil
}
