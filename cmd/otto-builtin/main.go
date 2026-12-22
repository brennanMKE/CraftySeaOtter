// Command otto-builtin builds the built-in cards of the ledger from vendor
// indexes. Run it from the root of the ledger's repo:
//
//	otto-builtin go      cards for the Go standard library, from the installed toolchain
//	otto-builtin apple   cards for Apple frameworks, from Apple's documentation index and the installed SDKs
//
// It prints every problem it finds and exits with status 1 if it refused a card.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/builtin"
	"github.com/brennanMKE/CraftySeaOtter/card"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "otto-builtin:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "go" && args[0] != "apple" {
		return errors.New("usage: otto-builtin go|apple [flags]")
	}
	source := args[0]
	fl := flag.NewFlagSet("otto-builtin "+source, flag.ContinueOnError)
	fl.SetOutput(stderr)
	out := fl.String("out", "ledger/builtin", "`directory` to write cards to")

	var build func(*builtin.Seed) ([]*card.Card, []builtin.Issue, error)
	var seedFile *string
	switch source {
	case "go":
		seedFile = fl.String("seed", "ledger/seeds/stdlib/go.yaml", "seed list")
		goroot := fl.String("goroot", "", "toolchain `directory` (default: go env GOROOT)")
		build = func(seed *builtin.Seed) ([]*card.Card, []builtin.Issue, error) {
			if *goroot == "" {
				root, err := output(ctx, "go", "env", "GOROOT")
				if err != nil {
					return nil, nil, err
				}
				*goroot = root
			}
			return builtin.GoCards(*goroot, seed)
		}
	case "apple":
		seedFile = fl.String("seed", "ledger/seeds/platforms/apple.yaml", "seed list")
		docs := &builtin.AppleDocs{}
		fl.StringVar(&docs.Dir, "cache", "", "`directory` for fetched pages (default: in the user's cache directory)")
		fl.BoolVar(&docs.Offline, "offline", false, "use only cached pages")
		fl.BoolVar(&docs.Refresh, "refresh", false, "fetch cached pages again")
		fl.IntVar(&docs.Max, "max-requests", 100, "most requests to send")
		build = func(seed *builtin.Seed) ([]*card.Card, []builtin.Issue, error) {
			if docs.Dir == "" {
				dir, err := os.UserCacheDir()
				if err != nil {
					return nil, nil, err
				}
				docs.Dir = filepath.Join(dir, "otto-builtin", "apple-docs")
			}
			sdks, err := installedSDKs(ctx, stderr)
			if err != nil {
				return nil, nil, err
			}
			defer func() { fmt.Fprintf(stdout, "requests sent: %d\n", docs.Requests()) }()
			return builtin.AppleCards(ctx, docs, sdks, seed)
		}
	}
	if err := fl.Parse(args[1:]); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}

	data, err := os.ReadFile(*seedFile)
	if err != nil {
		return err
	}
	seed, err := builtin.ParseSeed(data)
	if err != nil {
		return fmt.Errorf("%s: %w", *seedFile, err)
	}
	cards, issues, err := build(seed)
	if err != nil {
		return err
	}
	res, more, err := builtin.Write(*out, cards, time.Now())
	if err != nil {
		return err
	}
	refused := 0
	for _, i := range append(issues, more...) {
		fmt.Fprintln(stdout, i)
		if i.Kind == builtin.Refused {
			refused++
		}
	}
	fmt.Fprintf(stdout, "cards: %d written, %d unchanged, %d bytes\n", res.Written, res.Unchanged, res.Bytes)
	if refused > 0 {
		return fmt.Errorf("%d problems refused a card", refused)
	}
	return nil
}

// installedSDKs asks Xcode for its SDKs. Only the macOS SDK is required.
func installedSDKs(ctx context.Context, stderr io.Writer) (builtin.SDKs, error) {
	sdks := builtin.SDKs{}
	for _, s := range []struct{ name, platform string }{
		{"macosx", "macos"}, {"iphoneos", "ios"}, {"appletvos", "tvos"}, {"watchos", "watchos"}, {"xros", "visionos"},
	} {
		dir, err := output(ctx, "xcrun", "--sdk", s.name, "--show-sdk-path")
		if err != nil {
			if s.platform == "macos" {
				return nil, fmt.Errorf("no macOS SDK: %w", err)
			}
			fmt.Fprintf(stderr, "no %s SDK; %s is not checked\n", s.name, s.platform)
			continue
		}
		sdks[s.platform] = builtin.SDK(dir)
	}
	return sdks, nil
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	b, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return strings.TrimSpace(string(b)), nil
}
