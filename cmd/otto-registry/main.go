// Command otto-registry is the registry operator's tool. It builds package cards
// from GitHub, writes them to a ledger on disk, and builds signed datasets into a
// local directory. It never pushes or uploads anything.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/ingest"
	"github.com/brennanMKE/CraftySeaOtter/ledgerrepo"
)

const usage = `Usage:
  otto-registry card build <owner/repo> [flags]
      Print the canonical JSON of a card built from GitHub's data.
      Warnings go to standard error. GITHUB_TOKEN is optional.

      --tag <tag>          Describe this tag instead of the latest release. It may
                           be a tag without a release, if the repo has others.
      --edit <file.yaml>   Set summary, keywords, platform, runtime and guidance.
                           The guidance's source is "evaluator".
      --ledger <dir>       Use the reviewed guidance in <dir>/guidance, if the repo
                           publishes none.
      --previous <card.json> --node-id <id>
                           Refresh this card. The id is the repo_node_id recorded
                           when the card was built.
      --signals <file>     Write the activity signals to this file.

  otto-registry ledger add <card.json> --repo <dir> [flags]
      Write a card to the ledger at <dir>, and commit it if it changed.

      --source <text>         What made the change (default "operator").
      --renamed-from <id>     Remove the card under the package's old id.
      --no-commit             Write the files only.

  otto-registry seed --ledger <dir> [flags]
      Build a card for every seed in <dir>/seeds/go.yaml and swift.yaml, write
      them to <dir>/cards without a commit, and print a report. Seeds that have a
      card are skipped. Answers from GitHub are kept for a day, so a run that
      stopped, for example at the rate limit, goes on where it was.

      --out <dir>      Write the cards below this directory instead.
      --cache <dir>    Where to keep answers; not inside a git working tree.
      --only <repo>    Only this seed.
      --rebuild        Replace cards that exist, edits included. Reviewed guidance
                       is applied again from <dir>/guidance. A suspended, yanked or
                       removed card stays as it is.

  otto-registry signals --ledger <dir>
      Refresh <dir>/signals.jsonl for every package card, and suspend the card of
      a repo whose owner or node id changed. Needs GITHUB_TOKEN.

  otto-registry key new <file>
      Write a new signing key, readable only by you, and print its public key.

  otto-registry dataset build --ledger <dir> --out <dir> --key <file> [flags]
      Build, sign and publish every dataset in <ledger>/datasets to <out>/public.
      The first build makes a base, later ones a delta if anything changed.
      Keep <out>/state.json: without it the serial numbers are lost.

      --compact                 Merge the published base and delta into a new base.
      --only <dataset>          Only this dataset.
      --old-public-key <key>    Also accept manifests signed by this key, for the
                                first build after a new key or the first with
                                --unsigned. The word unsigned allows the first
                                signed build after unsigned ones.
      --unsigned                In place of --key, for a company's private
                                datasets only. Their users must choose an
                                unsigned source: otto init --prefix <company>
                                --unsigned --git-host <host>. Signals and
                                vocabulary are optional.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, environment{
		github: ingest.Options{Token: os.Getenv("GITHUB_TOKEN"), Interval: 500 * time.Millisecond, Reserve: 1000},
		now:    time.Now,
	}))
}

// environment is what the commands need from outside; tests replace it.
type environment struct {
	// github is half a second a request, and leaves 1,000 requests of the hour's
	// 5,000 to whoever else uses the token.
	github ingest.Options
	proxy  ingest.Options // the Go module proxy
	now    func() time.Time
}

var errUsage = errors.New("wrong usage; see otto-registry help")

func run(ctx context.Context, args []string, stdout, stderr io.Writer, env environment) int {
	var err error
	cmd := strings.Join(args[:min(2, len(args))], " ")
	if len(args) > 0 && (args[0] == "seed" || args[0] == "signals") {
		cmd = args[0]
	}
	switch cmd {
	case "seed":
		err = seedCmd(ctx, args[1:], stdout, stderr, env)
	case "signals":
		err = signalsCmd(ctx, args[1:], stdout, env)
	case "card build":
		err = cardBuild(ctx, args[2:], stdout, stderr, env)
	case "ledger add":
		err = ledgerAdd(ctx, args[2:], stdout)
	case "key new":
		err = keyNew(args[2:], stdout)
	case "dataset build":
		err = datasetBuild(ctx, args[2:], stdout, env)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		err = errUsage
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprintln(stderr, "otto-registry:", err)
		return 2
	default:
		fmt.Fprintln(stderr, "otto-registry:", err)
		return 1
	}
}

// parse reads flags before and after the one positional argument.
func parse(fs *flag.FlagSet, args []string) (string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return "", fmt.Errorf("%w: %w", errUsage, err)
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != 1 {
		return "", errUsage
	}
	return pos[0], nil
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}
	if fs.NArg() > 0 {
		return errUsage
	}
	return nil
}

func cardBuild(ctx context.Context, args []string, stdout, stderr io.Writer, env environment) error {
	fs := flag.NewFlagSet("card build", flag.ContinueOnError)
	tag := fs.String("tag", "", "")
	editFile := fs.String("edit", "", "")
	prevFile := fs.String("previous", "", "")
	nodeID := fs.String("node-id", "", "")
	signalsFile := fs.String("signals", "", "")
	ledger := fs.String("ledger", "", "")
	arg, err := parse(fs, args)
	if err != nil {
		return err
	}
	if (*prevFile == "") != (*nodeID == "") || *prevFile != "" && *tag != "" {
		return fmt.Errorf("%w: --previous needs --node-id, and not --tag", errUsage)
	}
	owner, name, err := ingest.ParseRepo(arg)
	if err != nil {
		return err
	}
	var edit *ingest.Edit
	if *editFile != "" {
		data, err := os.ReadFile(*editFile)
		if err != nil {
			return err
		}
		if edit, err = ingest.ParseEdit(data); err != nil {
			return fmt.Errorf("%s: %w", *editFile, err)
		}
	}
	o := env.github
	if o.Token == "" {
		o.Reserve = 0 // the anonymous limit is only 60 an hour
	}
	forge, err := ingest.NewGitHub(o)
	if err != nil {
		return err
	}

	modules, err := ingest.NewGoProxy(env.proxy)
	if err != nil {
		return err
	}
	b := &ingest.Builder{Forge: forge, Modules: modules}
	if *ledger != "" {
		if _, err := os.Stat(*ledger); err != nil {
			return err
		}
		b.Reviewed = reviewed(*ledger)
	}
	var res *ingest.Result
	switch {
	case *prevFile != "":
		var prev *card.Card
		if prev, err = readCard(*prevFile); err != nil {
			return err
		}
		if !strings.EqualFold(prev.PackageID, arg) {
			return fmt.Errorf("%s is not a card for %s", *prevFile, arg)
		}
		// The card's repo names the owner it was built for.
		prevOwner, _, _ := strings.Cut(strings.TrimPrefix(prev.Repo, "https://github.com/"), "/")
		res, err = b.Refresh(ctx, prev, ingest.Identity{Owner: prevOwner, NodeID: *nodeID})
	case *tag != "":
		res, err = b.BuildTag(ctx, owner, name, *tag)
	default:
		res, err = b.Build(ctx, owner, name)
	}
	if err != nil {
		return err
	}
	if res.Suspended != "" {
		res.Warnings = append(res.Warnings, "suspended: "+res.Suspended)
	} else if edit != nil {
		if err := edit.Apply(res.Card, card.SourceEvaluator); err != nil {
			return fmt.Errorf("%s: %w", *editFile, err)
		}
		if len(edit.Keywords) > 0 {
			res.Warnings = append(res.Warnings, "keywords were not checked against the vocabulary")
		}
	}
	if res.PreviousID != "" {
		res.Warnings = append(res.Warnings, "renamed from "+res.PreviousID)
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	if *signalsFile != "" && res.Signals != nil {
		data, err := json.Marshal(res.Signals)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*signalsFile, append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	data, err := res.Card.Canonical()
	if err != nil {
		return err
	}
	// No newline: the output is exactly the bytes whose hash names the card.
	_, err = stdout.Write(data)
	return err
}

func ledgerAdd(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("ledger add", flag.ContinueOnError)
	dir := fs.String("repo", "", "")
	source := fs.String("source", "operator", "")
	renamed := fs.String("renamed-from", "", "")
	noCommit := fs.Bool("no-commit", false, "")
	arg, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("%w: --repo is required", errUsage)
	}
	c, err := readCard(arg)
	if err != nil {
		return err
	}
	repo, err := ledgerrepo.Open(ctx, *dir)
	if err != nil {
		return err
	}
	out, err := repo.Add(ctx, ledgerrepo.Change{Card: c, Source: *source, PreviousID: *renamed, NoCommit: *noCommit})
	if err != nil {
		return err
	}
	switch {
	case !out.Changed:
		fmt.Fprintln(stdout, "unchanged")
	case out.Commit == "":
		fmt.Fprintf(stdout, "wrote %s\n", strings.Join(out.Files, " "))
	default:
		subject, _, _ := strings.Cut(out.Message, "\n")
		fmt.Fprintf(stdout, "%s %s\n", out.Commit, subject)
	}
	return nil
}

func readCard(path string) (*card.Card, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, card.MaxInput+1))
	if err != nil {
		return nil, err
	}
	c, err := card.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if ps := c.Validate(); len(ps) > 0 {
		return nil, fmt.Errorf("%s: %s", path, ps[0])
	}
	return c, nil
}
