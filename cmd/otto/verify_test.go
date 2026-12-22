package main

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// gitServer serves acme/widget over https, with the tags light and annotated on
// its first commit and moved on its second. git trusts the server's certificate.
func gitServer(t *testing.T) (url, first, second string) {
	t.Helper()
	root, work := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		cmd.Dir = work
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "one")
	first = git("rev-parse", "HEAD")
	git("tag", "light")
	git("tag", "-a", "annotated", "-m", "x")
	git("commit", "-q", "--allow-empty", "-m", "two")
	second = git("rev-parse", "HEAD")
	git("tag", "moved")
	bare := filepath.Join(root, "acme", "widget")
	git("clone", "-q", "--bare", work, bare)
	git("-C", bare, "update-server-info")
	srv := httptest.NewTLSServer(http.FileServer(http.Dir(root)))
	t.Cleanup(srv.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	write(t, ca, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})))
	t.Setenv("GIT_SSL_CAINFO", ca)
	return srv.URL + "/acme/widget", first, second
}

func TestVerify(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	url, first, second := gitServer(t)
	c := newCLI(t)
	marker := filepath.Join(t.TempDir(), "pwned")
	pkg := func(name, repo, tag string) *card.Card {
		p := indextest.Package("v/"+name, "s")
		p.Repo, p.Release.Tag, p.Release.Commit = repo, tag, first
		p.Install = []card.Install{{Ecosystem: "go", Command: "go get " + strings.TrimPrefix(repo, "https://") + "@" + tag}}
		return p
	}
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: []*card.Card{
		pkg("light", url, "light"), pkg("annotated", url, "annotated"), pkg("moved", url, "moved"), pkg("missing", url, "v9"),
		pkg("gone", url+"x", "light"),
		pkg("option", "--upload-pack=touch "+marker, "light"),
		pkg("ext", "ext::sh -c touch% "+marker, "light"),
		pkg("file", "file:///etc", "light"),
		pkg("ssh", "ssh://-oProxyCommand=touch "+marker+"/x", "light"),
		pkg("http", strings.Replace(url, "https:", "http:", 1), "light"),
		pkg("user", strings.Replace(url, "https://", "https://u:p@", 1), "light"),
		pkg("dots", url+"/../widget", "light"),
		pkg("glob", url, "l*"), pkg("dash", url, "--exec=x"), pkg("line", url, "light\nx"),
		indextest.Platform("platform:apple/kit", "s", "10"),
	}})
	c.ok("index")

	contains(t, c.ok("show", "v/annotated"), "The release was not compared with the repo; `otto verify v/annotated` does that.")
	for _, id := range []string{"v/light", "v/annotated"} {
		contains(t, c.ok("verify", id), "match", first)
		contains(t, c.ok("show", id, "--json"), `"release_verified_at":"20`)
	}
	contains(t, c.ok("show", "v/annotated"), "The release matched the repo on 20")
	for id, want := range map[string]struct {
		code int
		text string
	}{
		"v/moved": {6, "the card says commit " + first + ", but the repo's tag points to " + second}, "v/missing": {6, "the repo has no such tag"},
		"v/gone": {5, "can't be read"}, "v/option": {6, "not a plain https URL"}, "v/ext": {6, "not a plain https URL"},
		"v/file": {6, "not a plain https URL"}, "v/ssh": {6, "not a plain https URL"}, "v/http": {6, "not a plain https URL"},
		"v/user": {6, "not a plain https URL"}, "v/dots": {6, "not a plain https URL"},
		"v/glob": {6, "unusual characters"}, "v/dash": {6, "unusual characters"}, "v/line": {6, "unusual characters"},
		"platform:apple/kit": {2, "no release to verify"}, "v/none": {3, "no card"},
	} {
		if out, errOut, code := c.run("verify", id); code != want.code || out != "" || !strings.Contains(errOut, want.text) {
			t.Errorf("%s: exit %d, want %d with %q\n%s%s", id, code, want.code, want.text, out, errOut)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a card ran a command")
	}

	// The project's own git config must not steer the check.
	write(t, filepath.Join(c.dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(c.dir, ".git", "config"), "[core]\n\trepositoryformatversion = 0\n[url \"ext::touch "+marker+" \"]\n\tinsteadOf = https://\n")
	for _, d := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(c.dir, ".git", d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c.ok("verify", "v/light")
}
