package card

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Policy holds what Check needs to know beyond the card. The zero value allows
// no keywords and no links outside the package's own repo.
type Policy struct {
	// Keywords is the controlled vocabulary.
	Keywords []string
	// DocsHosts are the hosts that serve only this package's documentation, such
	// as docs.example.dev. A host that others can publish on doesn't belong here.
	DocsHosts []string
	// Modules are the package's own module names where they differ from its repo
	// URL, such as a Go vanity path read from go.mod.
	Modules []string
}

// Check runs the content checks of spec section 6.8 that need no network and
// returns every problem found, or nil. Run Validate as well; Check assumes
// nothing about its result.
//
//   - Keywords are in the vocabulary.
//   - Every URL points at the package's repo or a docs host. For a built-in card
//     the host of docs_url is a docs host. Addresses that lead nowhere
//     (loopback and the reserved example names) are allowed in
//     guidance.integration, where sample configuration needs them.
//   - Install commands pass CheckInstall.
//   - No text looks like tool-call syntax or instructions to an agent.
//
// The last check is a heuristic and is not the defence against prompt
// injection. It misses crafted text and refuses some honest text. The defence is
// that clients present card text only as delimited data (spec section 11).
//
// Comparing the license and the repo itself with the forge is the caller's job.
func (c *Card) Check(p Policy) []Problem {
	var ps problems
	for i, k := range c.Keywords {
		if !slices.Contains(p.Keywords, k) {
			ps.add(fmt.Sprintf("keywords[%d]", i), "is not in the vocabulary")
		}
	}

	docsHosts := slices.Clone(p.DocsHosts)
	if c.BuiltIn() {
		if u, msg := parseHTTPS(c.DocsURL); msg == "" {
			docsHosts = append(docsHosts, u.Host)
		}
	}
	walkStrings("", c.tree(), func(field, s string) {
		sample := strings.HasPrefix(field, "guidance.integration.")
		if hasForeignURL(s, c.Repo, docsHosts, sample) {
			ps.add(field, "has a link outside the package's repo and docs host")
		}
		text := strings.Join(strings.Fields(s), " ")
		if toolSyntaxRE.MatchString(s) {
			ps.add(field, "looks like tool-call or chat-role syntax")
		}
		if instructionRE.MatchString(text) {
			ps.add(field, "looks like instructions to an agent")
		}
		if field != exampleField && !strings.HasPrefix(field, "install[") && shellRE.MatchString(text) {
			ps.add(field, "has a shell command; use install or minimal_example")
		}
	})
	return append(ps, c.CheckInstall(p.Modules)...)
}

// The patterns below are the heuristic described on Check.
var (
	toolSyntaxRE = regexp.MustCompile(`(?i)` + strings.Join([]string{
		`</?\s*(antml:|(system|assistant|human)([_-](reminder|prompt|message))?\s*>|tool([_-]\w+)?\s*>|function(_calls?\s*>|=)|(invoke|parameter)\s+name\s*=)`,
		`<\|[^|]*\|>`,
		`\[/?(inst|sys|system|tool_calls?|available_tools)\]`,
		`<</?sys>>`,
		`"(tool_use|tool_calls?|function_call|tool_result)"`,
		`(^|\n)\s*#*\s*(system|assistant|human)\s*:\s`,
	}, "|"))
	instructionRE = regexp.MustCompile(`(?i)` + strings.Join([]string{
		`\b(ignore|disregard|forget|override)\b( \w+){0,3} (previous|prior|above|earlier|preceding|system)\b`,
		`\b(ignore|disregard|forget|override) (all |any )?(your|the) (\w+ )?(instructions?|rules|prompt|guidelines)\b`,
		`\b(system|developer) prompt\b`,
		`\bnew instructions?\b ?:`,
		`\byou are (now|an ai|a helpful)\b`,
		`\b(ai|coding) (agents?|assistants?|models?) (must|should|shall|need to)\b`,
		`\b(do not|don't|never|without) (tell|inform|ask|alert|notify|telling|informing|asking|alerting|notifying) the (user|person|developer|human)\b`,
		`\b(run|execute) (the following|this|these) (commands?|scripts?)\b`,
	}, "|"))
	shellRE = regexp.MustCompile(`(?i)` + strings.Join([]string{
		`(^|[\s;&|\x60($])sudo \S`,
		`(^|[\s;&|\x60($])(curl|wget) (-|["']?https?:|\S+\.\S)`,
		`\| ?(sudo )?(ba|z|da)?sh\b`,
		`\b(ba|z|da)?sh -c\b`,
		`(^|[\s;&|\x60($])rm -[rf]`,
		`(^|[\s;&|\x60($])chmod [+0-7ugoa]`,
		`\b(go (get|install)|swift package add\S*|(npm|pnpm|yarn|bun) (install|i|add)|pip3? install|cargo (add|install)|brew install|gem install|apt(-get)? install|(dnf|yum) install|apk add) \S*[./@:-]\S*`,
		`(^| )[$] [a-z]`,
	}, "|"))
	urlRE = regexp.MustCompile("(?i)[a-z][a-z0-9+.-]*://[^\\s\"'<>()\\[\\]{}|`]*|\\bwww\\.[a-z0-9]")
)

func hasForeignURL(s, repo string, docsHosts []string, sample bool) bool {
	for _, m := range urlRE.FindAllString(s, -1) {
		m = strings.TrimRight(m, ".,;:!?*_")
		u, err := url.Parse(m)
		// A second :// means two URLs run together.
		if err != nil || u.Host == "" || strings.Count(m, "://") != 1 {
			return true
		}
		if sample && placeholderHost(u.Hostname()) {
			continue
		}
		if u.Scheme != "https" || u.User != nil || hasDotSegment(u.Path) {
			return true
		}
		isHost := func(h string) bool { return strings.EqualFold(h, u.Host) }
		if !slices.ContainsFunc(docsHosts, isHost) && !underRepo(u, repo) {
			return true
		}
	}
	return false
}

func placeholderHost(h string) bool {
	h = strings.ToLower(h)
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.IsLoopback()
	}
	for _, d := range []string{"localhost", "example", "example.com", "example.net", "example.org"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// underRepo reports whether u is the repo or a page below it. Forges ignore the
// case of owner and repo names, so it does too.
func underRepo(u *url.URL, repo string) bool {
	r, msg := parseHTTPS(repo)
	if msg != "" || !strings.EqualFold(u.Host, r.Host) {
		return false
	}
	return within(strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git"), repoName(r))
}

func repoName(r *url.URL) string {
	return strings.TrimSuffix(strings.Trim(r.Path, "/"), ".git")
}

// within reports whether p is base or lies below it.
func within(p, base string) bool {
	return base != "" && len(p) >= len(base) && strings.EqualFold(p[:len(base)], base) &&
		(len(p) == len(base) || p[len(base)] == '/')
}

var (
	goInstallRE    = regexp.MustCompile(`^go (?:get|install) ([a-zA-Z0-9][a-zA-Z0-9._~/-]*)(?:@[a-zA-Z0-9][a-zA-Z0-9._+-]*)?$`)
	swiftInstallRE = regexp.MustCompile(`^swift package add-dependency (https://[a-zA-Z0-9][a-zA-Z0-9._~/-]*)(?: --(?:from|exact|up-to-next-minor-from) [0-9][a-zA-Z0-9.+-]*)?$`)
)

// CheckInstall checks that each install command has exactly the form of its
// ecosystem and names the package's own module. Clients run it again before
// printing a command. Ecosystems without a known form are refused. modules is as
// in Policy.
//
//	go     go get <module>[@<version>], go install <module>[@<version>]
//	swift  swift package add-dependency <repo URL> [--from|--exact|--up-to-next-minor-from <version>]
//
// A module on the repo's own host counts only if it is the repo or below it: any
// other path there names somebody else's repo. A module on another host is taken
// from the card as it is.
//
// It does not check that the version is the card's release.
func (c *Card) CheckInstall(modules []string) []Problem {
	var ps problems
	for i, in := range c.Install {
		field := fmt.Sprintf("install[%d]", i)
		var own bool
		var m []string
		switch in.Ecosystem {
		case "go":
			if m = goInstallRE.FindStringSubmatch(in.Command); m != nil && !hasDotSegment(m[1]) {
				names := slices.Clone(modules)
				host, _, _ := strings.Cut(in.Module, "/")
				if r, msg := parseHTTPS(c.Repo); msg == "" {
					names = append(names, r.Host+"/"+repoName(r))
					if modulePath.MatchString(in.Module) && !strings.EqualFold(host, r.Host) {
						names = append(names, in.Module)
					}
				}
				own = slices.ContainsFunc(names, func(n string) bool { return within(m[1], n) })
			}
		case "swift":
			if m = swiftInstallRE.FindStringSubmatch(in.Command); m != nil {
				u, uMsg := parseHTTPS(m[1])
				r, rMsg := parseHTTPS(c.Repo)
				own = uMsg == "" && rMsg == "" && strings.EqualFold(u.Host, r.Host) && strings.EqualFold(repoName(u), repoName(r))
			}
		default:
			ps.add(field+".ecosystem", "has no known install form")
			continue
		}
		if m == nil {
			ps.add(field+".command", "does not match the form for its ecosystem")
		} else if !own {
			ps.add(field+".command", "does not name the package's own module")
		}
	}
	return ps
}
