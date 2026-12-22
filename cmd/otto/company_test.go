package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

func TestCompanySource(t *testing.T) {
	registry, company, c := newPublisher(t), newPublisher(t), newCLI(t)
	auth := indextest.Package("p/auth", "Public sign-in.", "auth")
	internal := indextest.Package("acme:git.acme.internal/team/auth", "Internal sign-in.", "auth")
	registry.base("go-linux", auth)
	company.base("acme/platform", internal)
	company.base("go-linux", indextest.Package("p/auth", "Planted.", "auth"))

	c.ok("init", "--source", registry.dir, "--key", registry.keyFile())
	contains(t, c.ok("init", "--name", "corp", "--prefix", "acme", "--source", company.dir, "--key", company.keyFile()), "start with acme: and datasets that start with acme/")
	contains(t, c.ok("init", "--name", "corp", "--key", company.keyFile(), "--json"), `"prefix":"acme"`)
	for args, want := range map[string]string{
		"init --name acme --source /x":                "already claims this prefix",
		"init --name other --prefix acme --source /x": "already claims this prefix",
		"init --name other --prefix corp --source /x": "already claims this prefix",
		"init --name corp --prefix beta":              "has the prefix acme",
	} {
		if _, errOut, code := c.run(append(strings.Fields(args), "--key", company.keyFile())...); code != 1 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, %s", args, code, errOut)
		}
	}
	for args, want := range map[string]string{
		"add beta/tools":                    "no source has the prefix beta",
		"add corp/tools":                    "no source has the prefix corp",
		"add acme/platform --source public": "only datasets without a slash",
		"add go-linux --source corp":        "only datasets that start with acme/",
		"add acme/../go-linux":              "not a dataset name",
		"remove acme/../../x":               "not a dataset name",
	} {
		if _, errOut, code := c.run(strings.Fields(args)...); code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, %s", args, code, errOut)
		}
	}
	contains(t, c.ok("add", "acme/platform"), "from the source corp")
	contains(t, c.ok("add", "go-linux"), "from the source public")
	contains(t, c.ok("add", "go-linux"), "from the source public") // again
	if s := c.sync(0); s.results() != "acme/platform updated, go-linux updated" || s.Index.Cards != 2 {
		t.Errorf("sync: %+v", s)
	}
	contains(t, c.ok("datasets"), "acme/platform from corp: 1 cards", "go-linux from public: 1 cards")
	contains(t, c.ok("find", "--keyword", "auth"), "## Packages from corp", internal.PackageID+"  corp  active", "p/auth  public  active", "Public sign-in.")
	contains(t, c.ok("show", internal.PackageID, "--json"), `"source":"corp"`)

	// A config that changed after the sync: lookups say so, and a sync applies it
	// although the data is current.
	path := filepath.Join(c.home, "config.yaml")
	old := read(t, path)
	write(t, path, strings.Replace(old, "prefix: acme", "prefix: beta", 1))
	if _, errOut, code := c.run("find", "--keyword", "auth"); code != 0 || !strings.Contains(errOut, "changed after the index was built; run `otto index`") {
		t.Errorf("find: exit %d, %s", code, errOut)
	}
	if s := c.sync(1); s.results() != "acme/platform failed, go-linux current" || s.Index == nil || s.Index.Cards != 1 {
		t.Errorf("sync: %+v", s)
	}
	if got := c.find(); !slices.Equal(got, []string{"p/auth"}) {
		t.Errorf("find: %v", got)
	}
	out, _, code := c.run("index")
	contains(t, out, "Refused: dataset acme/platform: no source has the prefix acme")
	if code != 4 {
		t.Errorf("index: exit %d", code)
	}
	write(t, path, old)
	c.ok("index")
	if got := c.find(); len(got) != 2 {
		t.Errorf("find: %v", got)
	}

	contains(t, c.ok("remove", "acme/platform"), "Unsubscribed from acme/platform")
	if _, err := os.Stat(dataset.Path(c.home, "acme/platform")); !os.IsNotExist(err) {
		t.Errorf("data is left: %v", err)
	}
	if got := c.find(); !slices.Equal(got, []string{"p/auth"}) {
		t.Errorf("find: %v", got)
	}
}

// A subscription from before the rule names a company's source for a public id.
func TestOldSubscription(t *testing.T) {
	registry, company, c := newPublisher(t), newPublisher(t), newCLI(t)
	registry.base("tools", indextest.Package("p/tool", "s"))
	company.base("tools", indextest.Package("p/planted", "s"))
	c.ok("init", "--source", registry.dir, "--key", registry.keyFile())
	c.ok("init", "--name", "acme", "--source", company.dir, "--key", company.keyFile())
	path := filepath.Join(c.home, "config.yaml")
	write(t, path, read(t, path)+"datasets:\n  - { id: tools, source: acme }\n")
	if s := c.sync(1); s.results() != "tools failed" || !strings.Contains(s.Datasets[0].Message, "the source acme can't supply tools") {
		t.Errorf("sync: %+v", s)
	}
	if _, errOut, code := c.run("add", "tools"); code != 1 || !strings.Contains(errOut, "run `otto remove tools` first") {
		t.Errorf("add: exit %d, %s", code, errOut)
	}
	if out, errOut, code := c.run("remove", "tools"); code != 0 {
		t.Errorf("remove: exit %d, %s%s", code, out, errOut)
	}
	c.ok("add", "tools")
	c.sync(0)
	if got := c.find(); !slices.Equal(got, []string{"p/tool"}) {
		t.Errorf("find: %v", got)
	}
}
