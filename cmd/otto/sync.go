package main

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"errors"
	"flag"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/safetext"
)

// systemDir is a variable so that tests don't depend on this machine's config.
var systemDir = "/etc/otto"

const initHelp = `  --source <url|dir>  Where the datasets are: an https URL or a directory
  --key <file>        The Ed25519 public key that signs them, as PEM or base64.
                      Get it from the registry's owner, not from the source
                      itself. Compare the fingerprint that this command prints
  --name <name>       The source's name (default --prefix, or else public, which is
                      the registry or a relay of it). A company's source has the
                      company's name
  --prefix <prefix>   The prefix of the company's package ids and datasets, if it
                      isn't the source's name. The source may supply only ids that
                      start with it, such as acme:git.example.com/team/auth, and
                      no source can replace another's cards
  --unsigned          In place of --key, for a company's source that doesn't sign.
                      Not for the source public. The source must be an https URL
                      or a directory. Nothing then proves who wrote its cards, so
                      run "{name} verify" on a package before you install it
  --git-host <host>   A place where the company's repos are: a host such as
                      git.acme.example, or on a host that others use too, a host
                      and a path such as github.com/acme. Repeat it for several.
                      Packages and modules anywhere else are refused. --unsigned
                      needs at least one; with --key it is an extra limit
  --priority <n>      Where its packages rank (default 0 for public, else 100)
  --fallback <url>    Another place for the same datasets, used when the source
                      can't be reached or has stopped updating

No public registry is published yet, so there is no default source or key. To
trust one more key for a source you have, give only --name and --key. A source
changes between signed and unsigned only when you edit config.yaml and keys/.
`

const addHelp = `Subscribes to a dataset, such as go-linux, or acme/platform from a company's
source. "{name} sync" then downloads it. The id decides the source: the part before the
slash is the source's prefix, and an id without a slash comes from the source public.

  --source <name>     Fail if the dataset doesn't belong to this source
`

const removeHelp = `Unsubscribes from a dataset and deletes its data.
`

const syncHelp = `Downloads new data for every subscribed dataset, checks its signature and hashes,
and rebuilds the index. One dataset's failure doesn't stop the others, and the
data that was there stays in use.

  --if-older <time>   Do nothing if every dataset was checked this recently,
                      such as 24h

Exit code 4 means that the index was built without some of the data, which is
listed. Exit code 5 means a source couldn't be reached or has expired: try again later.
Exit code 6 means that data was refused, because its signature, serial number or
hash is wrong: tell the person.
`

// netContext ends when the person interrupts the program.
func netContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// lock takes the lock for commands that change the home directory.
func (a *app) lock(ctx context.Context, dir string) (func(), error) {
	return home.Lock(ctx, dir, func() { a.note("waiting for another %s to finish", a.name) })
}

func (a *app) config() (dir string, cfg *home.Config, err error) {
	if dir, err = a.homeDir(); err != nil {
		return "", nil, err
	}
	cfg, err = home.Load(dir, systemDir, os.Getenv("OTTO_SOURCES"))
	return dir, cfg, err
}

func (a *app) init(args []string) error {
	fs := a.flags()
	source := fs.String("source", "", "")
	key := fs.String("key", "", "")
	name := fs.String("name", "", "")
	prefix := fs.String("prefix", "", "")
	unsigned := fs.Bool("unsigned", false, "")
	priority := fs.Int("priority", 0, "")
	fallback := fs.String("fallback", "", "")
	var gitHosts []string
	fs.Func("git-host", "", func(s string) error { gitHosts = append(gitHosts, s); return nil })
	words, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) > 0 {
		return usageError("usage: %s init --source <url|dir> --key <file>", a.name)
	}
	if *name == "" {
		*name = cmp.Or(*prefix, home.PublicSource)
	}
	ownPrefix, err := home.SourcePrefix(*name, *prefix)
	if err != nil {
		return usageError("--name and --prefix: %s", err)
	}
	prioritySet := false
	fs.Visit(func(f *flag.Flag) { prioritySet = prioritySet || f.Name == "priority" })
	if !prioritySet {
		*priority = home.DefaultPriority(*name)
	}
	switch {
	case *unsigned && *name == home.PublicSource:
		return usageError("the source public always needs a key; --unsigned is for a company's source, with --prefix")
	case *unsigned && *key != "":
		return usageError("give --key or --unsigned, not both")
	case *unsigned && *source == "":
		return usageError("--unsigned needs --source <url|dir>")
	case *unsigned && len(gitHosts) == 0:
		return usageError("--unsigned needs --git-host <host> for each place where the company's repos are, such as git.acme.example or github.com/acme; without a key, nothing else says which repos are the company's")
	case len(gitHosts) > 0 && *name == home.PublicSource:
		return usageError("--git-host is for a company's source, with --prefix; public ids name no host")
	}
	if gitHosts, err = home.ParseGitHosts(gitHosts); err != nil {
		return usageError("--git-host: %s", err)
	}
	if *source == "" && *key == "" {
		return usageError("no public registry is published yet, so there is no default source; give --source <url|dir> and --key <file>")
	}
	if *source != "" {
		if *source, err = sourceURL(*source); err != nil {
			return usageError("--source: %s", err)
		}
	}
	if *fallback != "" {
		if *fallback, err = sourceURL(*fallback); err != nil {
			return usageError("--fallback: %s", err)
		}
	}
	var keys []ed25519.PublicKey
	if *unsigned {
		for _, u := range []string{*source, *fallback} {
			if err := home.CheckUnsignedURL(u); u != "" && err != nil {
				return usageError("%s", err)
			}
		}
	} else {
		if *key == "" {
			return usageError("give --key <file> with the public key that signs the datasets; nothing is trusted without one")
		}
		data, err := os.ReadFile(*key)
		if err != nil {
			return usageError("--key: %s", err)
		}
		if keys, err = home.ParseKeys(data); err != nil {
			return usageError("--key: %s", err)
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
	_, cfg, err := a.config()
	if err != nil {
		return err
	}
	have := cfg.Source(*name)
	switch {
	case *source == "" && have == nil:
		return usageError("there is no source named %s; give --source too", *name)
	case *source != "" && have != nil && have.URL != *source:
		return &cliError{exit: exitFailure, code: "source_exists", message: sprintf("the source %s already points to %s; edit config.yaml in %s to change it", *name, have.URL, dir)}
	case *prefix != "" && have != nil && have.Prefix != ownPrefix:
		return &cliError{exit: exitFailure, code: "source_exists", message: sprintf("the source %s has the prefix %s; edit config.yaml in %s to change it", *name, have.Prefix, dir)}
	case have != nil && have.Unsigned != *unsigned:
		now, how := "signed", sprintf("delete its key file in keys/ and add `unsigned: true` and `git_hosts` to it in config.yaml in %s", dir)
		if have.Unsigned {
			now, how = "unsigned", sprintf("delete `unsigned: true` from it in config.yaml in %s, then run this again", dir)
		}
		return &cliError{exit: exitFailure, code: "source_exists", message: sprintf("the source %s is %s; to change that, %s", *name, now, how)}
	case len(gitHosts) > 0 && have != nil && !slices.Equal(have.GitHosts, gitHosts):
		return &cliError{exit: exitFailure, code: "source_exists", message: sprintf("the source %s has other git hosts (%s); to change them, edit its git_hosts in config.yaml in %s", *name, orNone(strings.Join(have.GitHosts, ", ")), dir)}
	case have == nil:
		if old, err := cfg.Keys(&home.Source{Name: *name}); err != nil {
			return err
		} else if *unsigned && len(old) > 0 {
			return &cliError{exit: exitFailure, code: "source_exists", message: sprintf("a key is trusted for the source %s; delete keys/%[1]s.pub in %s first if the source really is unsigned", *name, dir)}
		}
		for _, s := range cfg.Sources {
			if s.Prefix == ownPrefix || s.Name == ownPrefix || s.Prefix == *name {
				return &cliError{exit: exitFailure, code: "prefix_taken", message: sprintf("the source %s already claims this prefix, and two sources can't share one", s.Name)}
			}
		}
		// The key goes in first: a source without one can't be used, and a key
		// without a source does nothing.
		if _, err := home.TrustKeys(dir, *name, keys); err != nil {
			return err
		}
		if err := home.AddSource(dir, home.Source{Name: *name, Prefix: ownPrefix, URL: *source, Priority: *priority, Fallback: *fallback, Unsigned: *unsigned, GitHosts: gitHosts}); err != nil {
			return err
		}
	default:
		if _, err := home.TrustKeys(dir, *name, keys); err != nil {
			return err
		}
	}
	if have != nil {
		ownPrefix, gitHosts = have.Prefix, have.GitHosts
	}
	prints := []string{}
	for _, k := range keys {
		prints = append(prints, home.Fingerprint(k))
	}
	if a.json {
		return a.printJSON(map[string]any{"home": dir, "source": *name, "prefix": ownPrefix, "trusted_keys": prints, "unsigned": *unsigned, "git_hosts": append([]string{}, gitHosts...)})
	}
	a.printf("The source %s is set up in %s.\n", *name, safetext.Line(dir))
	for _, p := range prints {
		a.printf("Trusted key: %s\n", p)
	}
	if *unsigned {
		a.printf("It is unsigned: whoever can write to it can write its cards. Run `%s verify <package_id>` before you install a package from it.\n", a.name)
	}
	if ownPrefix != "" {
		a.printf("It may supply only packages that start with %s: and datasets that start with %[1]s/.\n", ownPrefix)
	}
	if len(gitHosts) > 0 {
		a.printf("Their repos and modules must be under: %s.\n", strings.Join(gitHosts, ", "))
	}
	a.printf("Next: `%s add <dataset>`, then `%[1]s sync`.\n", a.name)
	return nil
}

// sourceURL checks a source and makes a directory's path absolute.
func sourceURL(s string) (string, error) {
	if !strings.Contains(s, "://") {
		return filepath.Abs(s)
	}
	s = strings.TrimRight(s, "/")
	return s, home.CheckURL(s)
}

func (a *app) datasetArg(command string, args []string, source *string) (string, error) {
	fs := a.flags()
	if source != nil {
		fs.StringVar(source, "source", "", "")
	}
	words, err := a.parse(fs, args)
	if err != nil {
		return "", err
	}
	if len(words) != 1 {
		return "", usageError("usage: %s %s <dataset>", a.name, command)
	}
	if _, _, err := dataset.ParseID(words[0]); err != nil {
		return "", usageError("%q is not a dataset name, such as go-linux or acme/platform", words[0])
	}
	return words[0], nil
}

func (a *app) add(args []string) error {
	var source string
	id, err := a.datasetArg("add", args, &source)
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
	_, cfg, err := a.config()
	if err != nil {
		return err
	}
	if len(cfg.Sources) == 0 {
		return &cliError{exit: exitFailure, code: "no_source", message: sprintf("no source is set up; run `%s init --source <url|dir> --key <file>` first", a.name)}
	}
	src, err := cfg.SourceOf(home.Subscription{Dataset: id, Source: source})
	if err != nil {
		return usageError("%s", err)
	}
	i := slices.IndexFunc(cfg.Datasets, func(s home.Subscription) bool { return s.Dataset == id })
	if i < 0 {
		if err := home.AddDataset(dir, id, source); err != nil {
			return err
		}
	} else if _, err := cfg.SourceOf(cfg.Datasets[i]); err != nil {
		return &cliError{exit: exitFailure, code: "subscribed", message: sprintf("there is a subscription to %s that can't work: %s; run `%s remove %[1]s` first", id, err, a.name)}
	}
	if a.json {
		return a.printJSON(map[string]string{"dataset": id, "source": src.Name})
	}
	a.printf("Subscribed to %s from the source %s. Run `%s sync` to download it.\n", id, src.Name, a.name)
	return nil
}

func (a *app) remove(args []string) error {
	id, err := a.datasetArg("remove", args, nil)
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
	_, cfg, err := a.config()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cfg.Datasets, func(s home.Subscription) bool { return s.Dataset == id })
	if i >= 0 && cfg.Datasets[i].System {
		return &cliError{exit: exitFailure, code: "locked", message: sprintf("the system config subscribes to %s, so it can't be removed here", id)}
	}
	data := dataset.Path(dir, id)
	if _, err := os.Stat(data); i < 0 && errors.Is(err, fs.ErrNotExist) {
		return notFound(subscribed(cfg), "not subscribed to %s", id)
	}
	if err := home.RemoveDataset(dir, id); err != nil {
		return err
	}
	// The accepted serial stays in state.json, so that subscribing again can't
	// bring back an older dataset.
	if err := os.RemoveAll(data); err != nil {
		return err
	}
	if _, cfg, err = a.config(); err != nil { // without the subscription
		return err
	}
	if _, err := index.Build(ctx, dir, index.Options{Sources: cfg.InstalledSource}); err != nil {
		return err
	}
	a.prune(dir)
	if a.json {
		return a.printJSON(map[string]string{"dataset": id, "removed": data})
	}
	a.printf("Unsubscribed from %s and deleted its data.\n", id)
	return nil
}

func subscribed(cfg *home.Config) []string {
	var ids []string
	for _, d := range cfg.Datasets {
		ids = append(ids, d.Dataset)
	}
	return ids
}

// prune deletes cards that nothing uses. It keeps recent ones, which a lookup
// that is running now may still want. Failing is harmless.
func (a *app) prune(dir string) {
	if _, err := dataset.Prune(dir, time.Now().Add(-24*time.Hour)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		a.note("unused cards were not deleted: %s", err)
	}
}

// The outcomes of syncing one dataset.
const (
	syncUpdated     = "updated"
	syncCurrent     = "current"
	syncUnreachable = "unreachable"
	syncExpired     = "expired"
	syncRefused     = "refused"
	syncFailed      = "failed"
)

type datasetResult struct {
	Dataset  string     `json:"dataset"`
	Source   string     `json:"source,omitempty"`
	Result   string     `json:"result"`
	Message  string     `json:"message,omitempty"`
	Fallback bool       `json:"used_fallback,omitempty"`
	Unsigned bool       `json:"unsigned,omitempty"` // the config says that the source has no key
	Bytes    int64      `json:"downloaded_bytes"`
	Data     *dataState `json:"data"` // what is installed now; null if nothing is
}

// dataState describes an installed dataset.
type dataState struct {
	Serial    int64     `json:"serial"`
	Cards     int       `json:"cards"`
	Generated time.Time `json:"generated_at"`
	Expires   time.Time `json:"expires_at"`
	Expired   bool      `json:"expired"`
}

func readData(dir, id string) *dataState {
	st, err := dataset.Status(dir, id, time.Now())
	if err != nil {
		return nil
	}
	m := st.Manifest
	return &dataState{m.Serial, m.CardCount, m.GeneratedAt, m.ExpiresAt, st.Stale}
}

func (a *app) sync(args []string) error {
	fs := a.flags()
	ifOlder := fs.Duration("if-older", 0, "")
	words, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) > 0 {
		return usageError("usage: %s sync [--if-older <time>]; it syncs every subscribed dataset", a.name)
	}
	ctx, stop := netContext()
	defer stop()
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	if _, cfg, err := a.config(); err != nil {
		return err
	} else if len(cfg.Datasets) == 0 {
		return a.noData("") // the data that may be there gets no updates
	}
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	_, cfg, err := a.config() // again, now that nobody else can change it
	if err != nil {
		return err
	}
	for _, w := range cfg.Warnings {
		a.note("%s", w)
	}
	state, err := home.ReadState(dir)
	if err != nil {
		return err
	}
	if *ifOlder > 0 && checkedSince(cfg, state, dir, time.Now().Add(-*ifOlder)) {
		if current, err := index.Current(dir, cfg.InstalledSource); err == nil && current {
			if a.json {
				return a.printJSON(map[string]any{"datasets": []datasetResult{}, "skipped": true})
			}
			a.printf("Every dataset was checked less than %s ago.\n", *ifOlder)
			return nil
		}
	}

	results, changed := []datasetResult{}, false
	for _, sub := range cfg.Datasets {
		r := syncOne(ctx, dir, cfg, state, sub)
		if ctx.Err() != nil {
			return errors.New("interrupted; the data that was there is still in use")
		}
		changed = changed || r.Result == syncUpdated
		results = append(results, r)
	}
	report, err := a.refreshIndex(ctx, dir, cfg, changed)
	if err != nil {
		return err
	}
	if changed {
		a.prune(dir)
	}

	if a.json {
		if err := a.printJSON(struct {
			Datasets []datasetResult `json:"datasets"`
			Index    *index.Report   `json:"index"` // null if it was up to date
		}{results, report}); err != nil {
			return err
		}
	} else {
		for _, r := range results {
			a.printSync(r)
		}
		if report != nil {
			a.printReport(report)
		}
	}
	return syncExit(results, report)
}

// refreshIndex rebuilds the index if it doesn't match the files, and deletes the
// local cards that a dataset has replaced.
func (a *app) refreshIndex(ctx context.Context, dir string, cfg *home.Config, changed bool) (*index.Report, error) {
	if !changed {
		if current, err := index.Current(dir, cfg.InstalledSource); err != nil || current {
			return nil, err
		}
	}
	report, err := index.Build(ctx, dir, index.Options{Sources: cfg.InstalledSource})
	if err != nil {
		return nil, err
	}
	for _, id := range report.LocalReplaced {
		if err := home.RemoveLocal(dir, id); err != nil {
			return nil, err
		}
	}
	return report, nil
}

// checkedSince reports whether every dataset was checked after t. A check in the
// future doesn't count: the clock was wrong then, and trusting it would stop syncs
// until that day.
func checkedSince(cfg *home.Config, state *home.State, dir string, t time.Time) bool {
	now := time.Now()
	for _, d := range cfg.Datasets {
		src, err := cfg.SourceOf(d)
		if err != nil {
			return false
		}
		if at := state.Datasets[src.Name][d.Dataset].Checked; at.Before(t) || at.After(now) || readData(dir, d.Dataset) == nil {
			return false
		}
	}
	return true
}

func syncOne(ctx context.Context, dir string, cfg *home.Config, state *home.State, sub home.Subscription) datasetResult {
	r := datasetResult{Dataset: sub.Dataset}
	fail := func(result, message string) datasetResult {
		r.Result, r.Message = result, message
		r.Data = readData(dir, sub.Dataset)
		return r
	}
	src, err := cfg.SourceOf(sub)
	if err != nil {
		return fail(syncFailed, err.Error())
	}
	r.Source = src.Name
	keys, err := cfg.Trust(src)
	if err != nil {
		return fail(syncFailed, err.Error())
	}
	r.Unsigned = src.Unsigned
	before, known := state.Datasets[src.Name][sub.Dataset]
	open := home.Open
	if src.Unsigned {
		open = home.OpenUnsigned
	}

	urls := []string{src.URL}
	if f := src.Fallback; f != "" && f != "none" && f != "registry" {
		urls = append(urls, f)
	}
	for i, u := range urls {
		from, err := open(u)
		if err != nil {
			return fail(syncFailed, err.Error())
		}
		var res *dataset.SyncResult
		res, err = dataset.Sync(ctx, dataset.SyncOptions{
			Root: dir, Dataset: sub.Dataset, From: from, Trusted: keys, Unsigned: src.Unsigned,
			Serial: state.Floor(src.Name, sub.Dataset, src.Unsigned),
		})
		if err == nil {
			if err := state.Accept(dir, src.Name, sub.Dataset, res.Manifest.Serial, src.Unsigned, time.Now()); err != nil {
				return fail(syncFailed, err.Error())
			}
			r.Fallback, r.Bytes, r.Result, r.Data = i > 0, res.Downloaded, syncCurrent, readData(dir, sub.Dataset)
			if res.Changed {
				r.Result = syncUpdated
			}
			if known && before.Unsigned != src.Unsigned {
				r.Message = "the source " + src.Name + " is now signed, as the config says; it was not before"
				if src.Unsigned {
					r.Message = "the source " + src.Name + " is now unsigned, as the config says; it was signed before"
				}
			}
			return r
		}
		// Only a source that is down or has stopped updating is worth replacing. A
		// wrong signature is not something to work around.
		message := strings.TrimPrefix(err.Error(), "dataset: ")
		if src.Unsigned && errors.Is(err, dataset.ErrCorrupt) {
			// The error can quote the data, and nobody has signed that.
			message = "a file is damaged, or is not what the manifest lists"
		}
		switch {
		case errors.Is(err, home.ErrUnreachable):
			r = fail(syncUnreachable, message)
			if src.Fallback == "registry" {
				r.Message += "; the fallback, the public registry, is not published yet"
			}
		case errors.Is(err, dataset.ErrExpired):
			r = fail(syncExpired, message)
		case errors.Is(err, dataset.ErrSignature), errors.Is(err, dataset.ErrRollback), errors.Is(err, dataset.ErrCorrupt), errors.Is(err, dataset.ErrWrongDataset), errors.Is(err, dataset.ErrSigned):
			return fail(syncRefused, message)
		default:
			return fail(syncFailed, message)
		}
	}
	return r
}

func syncExit(results []datasetResult, report *index.Report) error {
	has := func(kinds ...string) bool {
		return slices.ContainsFunc(results, func(r datasetResult) bool { return slices.Contains(kinds, r.Result) })
	}
	switch {
	case has(syncRefused):
		return exitError(exitRefused)
	case has(syncFailed):
		return exitError(exitFailure)
	case has(syncUnreachable, syncExpired):
		return exitError(exitUnreachable)
	case report != nil && len(report.Refused) > 0:
		return exitError(exitProblems)
	}
	return nil
}

func (a *app) printSync(r datasetResult) {
	style := styleRed
	switch r.Result {
	case syncUpdated, syncCurrent:
		style = styleGreen
	case syncUnreachable, syncExpired:
		style = styleYellow
	}
	line := a.style(styleCyan, safetext.Line(r.Dataset)) + ": " + a.style(style, r.Result)
	if r.Message != "" {
		line += ": " + safetext.Line(r.Message)
	}
	if r.Fallback {
		line += ", from the fallback"
	}
	if r.Unsigned {
		line += ", " + a.word("unsigned")
	}
	a.printf("%s\n", line)
	switch {
	case r.Data == nil:
		a.printf("  No data is installed.\n")
	case r.Result == syncUpdated || r.Result == syncCurrent:
		a.printf("  %d cards, made %s, %d bytes downloaded\n", r.Data.Cards, r.Data.Generated.Format(time.DateOnly), r.Bytes)
	default:
		a.printf("  Still using %d cards made %s.", r.Data.Cards, r.Data.Generated.Format(time.DateOnly))
		if r.Data.Expired {
			a.printf(" They are out of date and may miss withdrawn packages.")
		}
		a.printf("\n")
	}
}

type datasetStatus struct {
	Dataset    string     `json:"dataset"`
	Source     string     `json:"source"`
	Subscribed bool       `json:"subscribed"`
	Unsigned   bool       `json:"unsigned,omitempty"` // the source has no key
	Checked    *time.Time `json:"checked,omitempty"`  // the last successful sync
	Data       *dataState `json:"data"`
}

// datasets shows what is installed, without the network.
func (a *app) datasets(args []string) error {
	if _, err := a.optionalArg("datasets", "", args); err != nil {
		return err
	}
	dir, cfg, err := a.config()
	if err != nil {
		return err
	}
	state, err := home.ReadState(dir)
	if err != nil {
		return err
	}
	var list []datasetStatus
	for _, d := range cfg.Datasets {
		s := datasetStatus{Dataset: d.Dataset, Subscribed: true, Data: readData(dir, d.Dataset)}
		if src, err := cfg.SourceOf(d); err == nil {
			s.Source, s.Unsigned = src.Name, src.Unsigned
			if at := state.Datasets[src.Name][d.Dataset].Checked; !at.IsZero() {
				s.Checked = &at
			}
		}
		list = append(list, s)
	}
	installed, err := dataset.Installed(dir)
	if err != nil {
		return err
	}
	for _, id := range installed {
		if !slices.Contains(subscribed(cfg), id) {
			list = append(list, datasetStatus{Dataset: id, Data: readData(dir, id)})
		}
	}
	if len(list) == 0 {
		return a.noData(dir)
	}
	if a.json {
		return printList(a, list)
	}
	for _, s := range list {
		line := a.style(styleCyan, safetext.Line(s.Dataset))
		if s.Subscribed {
			line += " from " + orNone(s.Source)
			if s.Unsigned {
				line += " (" + a.word("unsigned") + ")"
			}
		} else {
			line += ": " + a.style(styleYellow, "not subscribed") + ", so it gets no updates"
		}
		if d := s.Data; d == nil {
			line += ": no data"
		} else {
			line += sprintf(": %d cards, made %s", d.Cards, d.Generated.Format(time.DateOnly))
			if d.Expired {
				line += ", " + a.style(styleYellow, "expired "+d.Expires.Format(time.DateOnly))
			}
		}
		if s.Checked != nil {
			line += ", checked " + s.Checked.Format("2006-01-02 15:04Z")
		}
		a.printf("%s\n", line)
	}
	return nil
}

// noData is the error for a home without usable data. It names the next step. An
// empty dir skips looking for data that only needs an index.
func (a *app) noData(dir string) error {
	here := dir
	if here == "" {
		here, _ = a.homeDir()
	}
	next := sprintf("set up a source with `%s init --source <url|dir> --key <file>`, then use `%[1]s add` and `%[1]s sync`", a.name)
	if found, _ := dataset.Installed(dir); dir != "" && len(found) > 0 {
		next = sprintf("run `%s index` to build the index", a.name)
	} else if _, cfg, err := a.config(); err == nil && len(cfg.Datasets) > 0 {
		next = sprintf("run `%s sync` to download the datasets", a.name)
	} else if err == nil && len(cfg.Sources) > 0 {
		next = sprintf("choose a dataset with `%s add <dataset>`, then run `%[1]s sync`", a.name)
	}
	return &cliError{exit: exitFailure, code: "no_data", message: sprintf("there is no usable data in %s; %s", here, next)}
}

// warnExpired says on standard error when a lookup uses data that no longer gets
// updates. It reads only local files.
func (a *app) warnExpired(dir string) {
	ids, _ := dataset.Installed(dir)
	for _, id := range ids {
		if d := readData(dir, id); d != nil && d.Expired {
			a.note("the dataset %s expired on %s and may miss withdrawn packages; run `%s sync`", id, d.Expires.Format(time.DateOnly), a.name)
		}
	}
}

// warnSources says on standard error when the config or the trusted keys changed
// after the index was built, so results may hold cards that a new index refuses.
func (a *app) warnSources(db *index.DB) {
	_, cfg, err := a.config()
	if err != nil {
		return // the commands that need the config report it
	}
	if same, err := db.SameSources(cfg.InstalledSource); err == nil && !same {
		a.note("the sources, keys or datasets changed after the index was built; run `%s index` to apply that", a.name)
	}
}
