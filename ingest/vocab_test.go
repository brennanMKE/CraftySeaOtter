package ingest

import (
	"os"
	"slices"
	"testing"
)

func TestVocabulary(t *testing.T) {
	v, err := ParseVocabulary([]byte("schema: 1\nkeywords:\n  - { keyword: auth, meaning: x, synonyms: [login] }\n  - { keyword: oidc, meaning: x, parent: auth }\n"))
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{"auth": "auth", "Login": "auth", "oidc": "oidc", "golang": ""} {
		if got, ok := v.Resolve(in); got != want || ok != (want != "") {
			t.Errorf("%s: %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "schema: 2\nkeywords: [{keyword: a}]", "schema: 1\nkeywords: [{keyword: a}, {keyword: b, synonyms: [a]}]", "schema: 1\nother: x"} {
		if _, err := ParseVocabulary([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestTopicKeywords(t *testing.T) {
	v, err := ParseVocabulary([]byte(`schema: 1
keywords:
  - { keyword: auth, meaning: x }
  - { keyword: authorization, parent: auth, meaning: x, synonyms: [rbac] }
  - { keyword: oidc, parent: auth, meaning: x }
  - { keyword: structured-logging, meaning: x, synonyms: [json-logs] }
  - { keyword: layout, meaning: x, synonyms: [constraints] }
`))
	if err != nil {
		t.Fatal(err)
	}
	topics := []string{"oidc", "rbac", "json-logs", "golang", "constraints", "authorization"}
	got := v.TopicKeywords(topics, "Casbin. Models like ACL, RBAC. JSON log, structured. Unconstrained")
	if want := []string{"authorization", "structured-logging"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if !v.Covers([]string{"layout", "oidc"}, "auth") || v.Covers([]string{"auth"}, "auth") {
		t.Error("Covers is wrong")
	}
}

// TestLedgerData reads the repo's own vocabulary and seed lists.
func TestLedgerData(t *testing.T) {
	data, err := os.ReadFile("../ledger/vocab/keywords.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ParseVocabulary(data); err != nil || len(v.Keywords) < 100 {
		t.Errorf("vocabulary: %v", err)
	}
	for _, eco := range []string{"go", "swift"} {
		data, err := os.ReadFile("../ledger/seeds/" + eco + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		if got, seeds, err := ParseSeeds(data); err != nil || got != eco || len(seeds) < 50 || seeds[0].LatestDate == "" {
			t.Errorf("%s: %d seeds, %v", eco, len(seeds), err)
		}
	}
	for _, bad := range []string{"schema: 1\necosystem: npm", "schema: 1\necosystem: go\nseeds: [{repo: ../x, repo_id: 1}]", "schema: 1\necosystem: go\nseeds: [{repo: a/b}]", "schema: 1\necosystem: go\nseeds: [{repo: a/b, repo_id: 1}, {repo: A/b, repo_id: 2}]"} {
		if _, _, err := ParseSeeds([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
