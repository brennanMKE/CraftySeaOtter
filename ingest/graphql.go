package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// signalsBatch is how many repos one GraphQL request asks for (spec section 3.2).
const signalsBatch = 50

const (
	signalsFragment = `fragment S on Repository {
 id name owner{login} isPrivate isArchived stargazerCount forkCount createdAt pushedAt
 issues(states:OPEN){totalCount}
 releases(first:100,orderBy:{field:CREATED_AT,direction:DESC}){nodes{publishedAt isDraft isPrerelease tagName}}
 defaultBranchRef{target{...on Commit{history(since:$since){totalCount}}}}
}`
	// Sorting tags by date takes GitHub too long for a repo with thousands, so
	// they are asked for only where there are no releases to count.
	tagsFragment = `fragment S on Repository {
 refs(refPrefix:"refs/tags/",first:100,orderBy:{field:TAG_COMMIT_DATE,direction:DESC}){nodes{name target{__typename ...on Commit{committedDate} ...on Tag{tagger{date}}}}}
}`
)

// Signals reads the activity signals of many repos, named owner/name, with one
// GraphQL request per 50, and one more for those that only tag. It needs a token. A repo that is gone or private is
// absent from the result. The keys are the names as given. A batch that GitHub
// can't answer in time is split and asked again.
func (g *GitHub) Signals(ctx context.Context, repos []string) (map[string]*Signals, error) {
	if g.token == "" {
		return nil, errors.New("ingest: GitHub's GraphQL API needs a token")
	}
	now := g.now().UTC()
	vars := map[string]any{"since": now.Truncate(24*time.Hour).AddDate(0, 0, -90).Format(time.RFC3339)}
	found, err := g.queryRepos(ctx, "$since:GitTimestamp!", signalsFragment, vars, repos)
	if err != nil {
		return nil, err
	}
	var tagged []string
	for _, name := range repos {
		if r := found[name]; r != nil && !r.Private && !r.published() {
			tagged = append(tagged, name)
		}
	}
	tags, err := g.queryRepos(ctx, "", tagsFragment, nil, tagged)
	if err != nil {
		return nil, err
	}
	out := map[string]*Signals{}
	for name, r := range found {
		if r.Private {
			continue
		}
		if t := tags[name]; t != nil {
			r.Refs = t.Refs
		}
		out[name] = r.signals(now)
	}
	return out, nil
}

var errServer = errors.New("GitHub could not answer the query")

// queryRepos asks for a fragment S of each repo, in batches.
func (g *GitHub) queryRepos(ctx context.Context, decl, fragment string, vars map[string]any, repos []string) (map[string]*signalsRepo, error) {
	out := map[string]*signalsRepo{}
	var batch func(repos []string) error
	batch = func(repos []string) error {
		err := g.queryBatch(ctx, decl, fragment, vars, repos, out)
		if !errors.Is(err, errServer) {
			return err
		}
		if len(repos) == 1 {
			return fmt.Errorf("%s: %w", repos[0], err)
		}
		half := len(repos) / 2
		if err := batch(repos[:half]); err != nil {
			return err
		}
		return batch(repos[half:])
	}
	for b := range slices.Chunk(repos, signalsBatch) {
		if err := batch(b); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (g *GitHub) queryBatch(ctx context.Context, decl, fragment string, common map[string]any, repos []string, out map[string]*signalsRepo) error {
	vars := map[string]any{}
	maps.Copy(vars, common)
	decls := []string{}
	if decl != "" {
		decls = append(decls, decl)
	}
	var body strings.Builder
	for i, r := range repos {
		owner, name, err := ParseRepo(r)
		if err != nil {
			return fmt.Errorf("%q: %w", r, err)
		}
		// Names go in as variables, never into the query's text.
		vars[fmt.Sprintf("o%d", i)], vars[fmt.Sprintf("n%d", i)] = owner, name
		decls = append(decls, fmt.Sprintf("$o%d:String!,$n%d:String!", i, i))
		fmt.Fprintf(&body, " r%d:repository(owner:$o%d,name:$n%d){...S}\n", i, i, i)
	}
	query := "query(" + strings.Join(decls, ",") + "){\n" + body.String() + "}\n" + fragment
	var data map[string]*signalsRepo
	if err := g.graphQL(ctx, query, vars, &data); err != nil {
		return err
	}
	for i, r := range repos {
		if s := data[fmt.Sprintf("r%d", i)]; s != nil {
			out[r] = s
		}
	}
	return nil
}

type signalsRepo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner struct {
		Login string `json:"login"`
	} `json:"owner"`
	Private  bool      `json:"isPrivate"`
	Archived bool      `json:"isArchived"`
	Stars    int       `json:"stargazerCount"`
	Forks    int       `json:"forkCount"`
	Created  time.Time `json:"createdAt"`
	Pushed   time.Time `json:"pushedAt"`
	Issues   struct {
		Total int `json:"totalCount"`
	} `json:"issues"`
	Releases struct {
		Nodes []struct {
			Published  time.Time `json:"publishedAt"`
			Draft      bool      `json:"isDraft"`
			Prerelease bool      `json:"isPrerelease"`
			Tag        string    `json:"tagName"`
		} `json:"nodes"`
	} `json:"releases"`
	Refs struct {
		Nodes []struct {
			Name   string `json:"name"`
			Target struct {
				Committed time.Time `json:"committedDate"`
				Tagger    struct {
					Date time.Time `json:"date"`
				} `json:"tagger"`
			} `json:"target"`
		} `json:"nodes"`
	} `json:"refs"`
	Default *struct {
		Target struct {
			History struct {
				Total int `json:"totalCount"`
			} `json:"history"`
		} `json:"target"`
	} `json:"defaultBranchRef"`
}

func (r *signalsRepo) published() bool {
	for _, rel := range r.Releases.Nodes {
		if !rel.Draft {
			return true
		}
	}
	return false
}

func (r *signalsRepo) signals(now time.Time) *Signals {
	s := &Signals{
		PackageID:  strings.ToLower(r.Owner.Login + "/" + r.Name),
		Stars:      r.Stars,
		Forks:      r.Forks,
		OpenIssues: r.Issues.Total,
		CreatedAt:  r.Created.UTC().Format(time.DateOnly),
		PushedAt:   r.Pushed.UTC().Format(time.DateOnly),
		Owner:      r.Owner.Login,
		RepoNodeID: r.ID,
		Archived:   r.Archived,
		ObservedAt: formatTime(now),
	}
	if r.Default != nil {
		s.Commits90d = r.Default.Target.History.Total
	}
	yearAgo := now.Truncate(24*time.Hour).AddDate(-1, 0, 0)
	var last time.Time
	count := func(t time.Time) {
		if t.After(yearAgo) {
			s.Releases12m++
		}
		if t.After(last) {
			last = t
		}
	}
	for _, rel := range r.Releases.Nodes {
		if !rel.Draft && !rel.Prerelease && !isPrereleaseTag(rel.Tag) {
			count(rel.Published)
		}
	}
	if !r.published() {
		for _, ref := range r.Refs.Nodes {
			if v, ok := parseVersion(ref.Name); !ok || !v.patch || v.pre != "" {
				continue
			}
			if d := ref.Target.Tagger.Date; !d.IsZero() {
				count(d)
			} else if d := ref.Target.Committed; !d.IsZero() {
				count(d)
			}
		}
	}
	if !last.IsZero() {
		s.LastReleaseDate = last.UTC().Format(time.DateOnly)
	}
	return s
}

// graphQL posts a query. GitHub reports a missing repo as an error beside the
// data of the others; that is not a failure here.
func (g *GitHub) graphQL(ctx context.Context, query string, vars map[string]any, data any) error {
	payload, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	if err := g.admit(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base.String()+"/graphql", bytes.NewReader(payload))
	if err != nil {
		return errors.New("GitHub GraphQL: invalid request")
	}
	g.setHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub GraphQL: %w", err)
	}
	defer resp.Body.Close()
	// GraphQL has a limit of its own, so reaching it doesn't block REST requests,
	// and the reserve is for REST.
	if wait, limited := rateLimit(resp, g.now(), 0); limited && resp.StatusCode != http.StatusOK {
		return &RateLimitError{wait}
	}
	if resp.StatusCode >= 500 {
		return fmt.Errorf("%w: status %d", errServer, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub GraphQL: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleases+1))
	if err != nil {
		return fmt.Errorf("GitHub GraphQL: %w", err)
	}
	if len(body) > maxReleases {
		return fmt.Errorf("GitHub GraphQL: %w", ErrUnusable)
	}
	var r struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Type string `json:"type"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &r) != nil {
		return errors.New("GitHub GraphQL: unexpected response")
	}
	for _, e := range r.Errors {
		switch e.Type {
		case "NOT_FOUND", "FORBIDDEN":
		case "RATE_LIMITED":
			until := g.now().Add(time.Hour)
			if t, ok := rateLimit(resp, g.now(), 0); ok {
				until = t
			}
			return &RateLimitError{until}
		default:
			return fmt.Errorf("%w: %.40q", errServer, e.Type)
		}
	}
	if len(r.Data) == 0 || json.Unmarshal(r.Data, data) != nil {
		return errors.New("GitHub GraphQL: unexpected response")
	}
	return nil
}
