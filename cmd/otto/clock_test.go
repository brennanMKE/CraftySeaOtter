package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

func TestClockSetBack(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	p.base("go-linux", indextest.Package("a/one", "s"))
	c.ok("init", "--source", p.dir, "--key", p.keyFile())
	c.ok("add", "go-linux")
	c.sync(0)
	s, err := home.ReadState(c.home)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Accept(c.home, "public", "go-linux", 1, false, time.Now().AddDate(3, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if c.sync(0, "--if-older", "24h").Skipped {
		t.Error("a check in the future stops syncs until then")
	}

	newFakeGitHub(t)
	if out, errOut, code := c.inProcess("card", "new", "acme/widget"); code != 0 {
		t.Fatal(out, errOut)
	}
	l, err := home.ReadLocal(c.home, "acme/widget")
	if err != nil {
		t.Fatal(err)
	}
	l.Signals = json.RawMessage(`{"observed_at":"2099-01-01T00:00:00Z"}`)
	if err := home.WriteLocal(c.home, l); err != nil {
		t.Fatal(err)
	}
	if out, errOut, _ := c.inProcess("card", "refresh"); !strings.Contains(out, "acme/widget: refreshed") {
		t.Errorf("a card from the future is never refreshed: %s%s", out, errOut)
	}
}
