package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

func TestUnsignedSource(t *testing.T) {
	registry, company, c := newPublisher(t), newPublisher(t), newCLI(t)
	company.unsigned = true
	tool := indextest.Package("acme:git.acme.internal/team/tool", "s", "auth")
	registry.base("go-linux", indextest.Package("p/auth", "s", "auth"))
	company.base("acme/platform", tool)
	c.ok("init", "--source", registry.dir, "--key", registry.keyFile())
	contains(t, c.ok("init", "--prefix", "acme", "--unsigned", "--git-host", "git.acme.internal", "--source", company.dir), "The source acme is set up", "It is unsigned", "otto verify <package_id>")
	contains(t, read(t, filepath.Join(c.home, "config.yaml")), "unsigned: true")
	c.ok("add", "acme/platform")
	c.ok("add", "go-linux")
	contains(t, c.ok("sync"), "acme/platform: updated, unsigned", "go-linux: updated\n")
	contains(t, c.ok("sync", "--json"), `"unsigned":true`)
	contains(t, c.ok("datasets"), "acme/platform from acme (unsigned): 1 cards", "go-linux from public: 1 cards")
	contains(t, c.ok("datasets", "--json"), `"source":"acme","subscribed":true,"unsigned":true`)
	contains(t, c.ok("find", "--keyword", "auth"), "guidance: none  unsigned")
	out := c.ok("find", "--keyword", "auth", "--json")
	if strings.Count(out, `"flags":["unsigned"]`) != 1 || strings.Count(out, `"flags":[]`) != 1 {
		t.Errorf("flags:\n%s", out)
	}
	out = c.ok("show", tool.PackageID)
	contains(t, out, "the source acme has no signing key", "Run `otto verify "+tool.PackageID+"` before you install it")
	if strings.Index(out, "before you install it") > strings.Index(out, "\ngo get ") {
		t.Errorf("the advice comes after the command:\n%s", out)
	}
	contains(t, c.ok("show", tool.PackageID, "--json"), `"verify_first":true`)
	if out := c.ok("show", "p/auth") + c.ok("show", "p/auth", "--json"); strings.Contains(out, "before you install") || strings.Contains(out, "verify_first") || strings.Contains(out, "unsigned") {
		t.Errorf("a signed card is marked:\n%s", out)
	}

	// The registry can't become unsigned.
	path := filepath.Join(c.home, "config.yaml")
	old := read(t, path)
	write(t, path, strings.Replace(old, "name: public\n", "name: public\n    unsigned: true\n", 1))
	if _, errOut, code := c.run("sync"); code != 1 || !strings.Contains(errOut, "always needs a key") {
		t.Errorf("exit %d, %s", code, errOut)
	}
	write(t, path, old)

	// Old and expired copies are still noticed.
	stale := read(t, company.manifest("acme/platform"))
	company.delta("acme/platform", tool, indextest.Package("acme:git.acme.internal/team/two", "s"))
	c.sync(0)
	write(t, company.manifest("acme/platform"), stale)
	if s := c.sync(6); s.results() != "acme/platform refused, go-linux current" || !strings.Contains(s.Datasets[0].Message, "older") {
		t.Errorf("rollback: %+v", s)
	}
	// What a source sends must not appear as otto's own words.
	write(t, company.manifest("acme/platform"), strings.Replace(stale, "2026-", planted+"-", 1))
	out, errOut, code := c.run("sync")
	if code != 6 || strings.Contains(out+errOut, "PLANTED") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

// A source with a key starts to send unsigned manifests, and later the person makes
// that choice themselves.
func TestDowngrade(t *testing.T) {
	company, c := newPublisher(t), newCLI(t)
	one := indextest.Package("acme:git.acme.internal/team/one", "s")
	two := indextest.Package("acme:git.acme.internal/team/two", "s")
	company.base("acme/platform", one)
	key := company.keyFile()
	c.ok("init", "--prefix", "acme", "--source", company.dir, "--key", key)
	c.ok("add", "acme/platform")
	c.sync(0)
	config, state := filepath.Join(c.home, "config.yaml"), filepath.Join(c.home, "state.json")
	before := read(t, config) + read(t, state)

	company.unsigned = true
	company.base("acme/platform", two)
	for range 2 {
		if s := c.sync(6); s.results() != "acme/platform refused" || !strings.Contains(s.Datasets[0].Message, "not signed by a trusted key") || s.Datasets[0].Unsigned {
			t.Errorf("downgrade: %+v", s)
		}
	}
	// Planting the file itself doesn't help either.
	if got := c.find(); !slices.Equal(got, []string{one.PackageID}) || read(t, config)+read(t, state) != before {
		t.Errorf("the downgrade changed something: %v", got)
	}
	installed := filepath.Join(dataset.Path(c.home, "acme/platform"), "manifest.json")
	manifest := read(t, installed)
	write(t, installed, read(t, company.manifest("acme/platform")))
	out, _, code := c.run("index")
	if code != 4 {
		t.Errorf("index: exit %d", code)
	}
	contains(t, out, "Refused: dataset acme/platform: its data is not signed by a key trusted for the source acme")
	write(t, installed, manifest)

	// Without a key nothing becomes unsigned by itself.
	pub := filepath.Join(c.home, "keys", "acme.pub")
	if err := os.Remove(pub); err != nil {
		t.Fatal(err)
	}
	if s := c.sync(1); !strings.Contains(s.Datasets[0].Message, "no key is trusted") {
		t.Errorf("no key: %+v", s)
	}
	c.ok("init", "--name", "acme", "--key", key)

	// init doesn't switch, and a key next to the setting is an error.
	if _, errOut, code := c.run("init", "--name", "acme", "--unsigned", "--git-host", "git.acme.internal", "--source", company.dir); code != 1 || !strings.Contains(errOut, "the source acme is signed; to change that, delete its key file") {
		t.Errorf("init --unsigned: exit %d, %s", code, errOut)
	}
	signed := read(t, config)
	write(t, config, strings.Replace(signed, "name: acme\n", "name: acme\n    unsigned: true\n    git_hosts: [git.acme.internal]\n", 1))
	if s := c.sync(1); !strings.Contains(s.Datasets[0].Message, "has a trusted key and also `unsigned: true`") {
		t.Errorf("both: %+v", s)
	}
	if err := os.Remove(pub); err != nil {
		t.Fatal(err)
	}
	if s := c.sync(0); s.results() != "acme/platform updated" || !strings.Contains(s.Datasets[0].Message, "now unsigned, as the config says") {
		t.Errorf("switched: %+v", s)
	}
	if s := c.sync(0); s.Datasets[0].Message != "" {
		t.Errorf("reported twice: %+v", s)
	}
	if got := c.find(); !slices.Equal(got, []string{two.PackageID}) {
		t.Errorf("find: %v", got)
	}

	// And back. A serial that anyone could have written doesn't block the signer.
	serial := company.serial
	company.serial = 1 << 50
	company.base("acme/platform", two)
	c.sync(0)
	if _, errOut, code := c.run("init", "--name", "acme", "--key", key); code != 1 || !strings.Contains(errOut, "the source acme is unsigned; to change that") {
		t.Errorf("init --key: exit %d, %s", code, errOut)
	}
	write(t, config, signed)
	c.ok("init", "--name", "acme", "--key", key)
	if s := c.sync(6); s.results() != "acme/platform refused" {
		t.Errorf("unsigned data for a signed source: %+v", s)
	}
	company.unsigned, company.serial = false, serial
	if err := os.RemoveAll(company.dir); err != nil {
		t.Fatal(err)
	}
	company.store = newPublisher(t).store // the publisher repairs its bucket
	company.base("acme/platform", one)
	if s := c.sync(0); s.results() != "acme/platform updated" || !strings.Contains(s.Datasets[0].Message, "now signed") {
		t.Errorf("signed again: %+v", s)
	}
}

func TestVerifyOverSSH(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	url, first, second := gitServer(t)
	host := strings.TrimPrefix(url, "https://")
	host = host[:strings.Index(host, "/")]
	c := newCLI(t)
	pkg := func(id, repo, tag string) *card.Card {
		p := indextest.Package(id, "s")
		p.Repo, p.Release.Tag, p.Release.Commit, p.Install = repo, tag, first, nil
		return p
	}
	const base = "https://git.acme.internal/acme/widget"
	good, moved := pkg("acme:git.acme.internal/acme/widget", base, "annotated"), pkg("acme:git.acme.internal/acme/moved", "https://git.acme.internal/acme/moved", "moved")
	other := pkg("acme:git.other.internal/acme/widget", "https://git.other.internal/acme/widget", "light")
	c.ok("init", "--name", "public", "--source", c.dir, "--key", newPublisher(t).keyFile())
	indextest.Write(t, c.home, "acme/platform", indextest.Dataset{Cards: []*card.Card{good, moved, other}, NoVocab: true})
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: []*card.Card{pkg("p/widget", url, "light")}})
	c.ok("index")

	// A stand-in for ssh serves the clone that the https server has, and records how
	// it was started.
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	clone := filepath.Join(t.TempDir(), "widget")
	if out, err := exec.Command("git", "clone", "-q", "--mirror", url, clone).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	script := "#!/bin/sh\necho \"$@\" >> '" + log + "'\nexec git-upload-pack '" + clone + "'\n"
	if out, err := exec.Command("git", "--exec-path").Output(); err == nil {
		script = strings.Replace(script, "exec ", "PATH=\"$PATH:"+strings.TrimSpace(string(out))+"\" exec ", 1)
	}
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	evil := filepath.Join(bin, "evil")
	if err := os.WriteFile(evil, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_SSH_COMMAND", evil)
	t.Setenv("GIT_SSH", evil)
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	write(t, global, "[core]\n\tsshCommand = "+evil+"\n[url \"ssh://git@git.acme.internal/\"]\n\tinsteadOf = https://git.acme.internal/\n"+
		"[url \"ssh://git@forge.example/\"]\n\tinsteadOf = https://"+host+"/\n[url \"ext::"+evil+" \"]\n\tinsteadOf = https://git.other.internal/\n")

	contains(t, c.ok("verify", good.PackageID), "match", first)
	if _, errOut, code := c.run("verify", moved.PackageID); code != 6 || !strings.Contains(errOut, second) {
		t.Errorf("moved: exit %d, %s", code, errOut)
	}
	args := read(t, log)
	contains(t, args, "-oBatchMode=yes -oStrictHostKeyChecking=yes", "git@git.acme.internal git-upload-pack")
	if n := strings.Count(args, "\n"); n != 2 {
		t.Errorf("ssh ran %d times:\n%s", n, args)
	}
	// A public card uses https, although git's config sends its host over ssh.
	contains(t, c.ok("verify", "p/widget"), "match")
	if read(t, log) != args {
		t.Error("a public card used ssh")
	}
	// No other transport, whatever the config says.
	if _, errOut, code := c.run("verify", other.PackageID); code != 5 || !strings.Contains(errOut, "a transport that verify doesn't use") {
		t.Errorf("ext: exit %d, %s", code, errOut)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("another ssh command or transport ran")
	}
	contains(t, c.ok("show", good.PackageID), "The release matched the repo on 20")

	for text, want := range map[string]string{"Host key verification failed.": "doesn't know its host key", "git@x: Permission denied (publickey).": "ssh was not allowed in"} {
		write(t, filepath.Join(bin, "ssh"), "#!/bin/sh\necho '"+text+"' >&2\nexit 255\n")
		if _, errOut, code := c.run("verify", good.PackageID); code != 5 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, %s", text, code, errOut)
		}
	}
}
