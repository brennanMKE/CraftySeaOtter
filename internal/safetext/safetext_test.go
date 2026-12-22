package safetext

import (
	"encoding/json"
	"strings"
	"testing"
)

const hostile = "a\x1b[31mred\x07 \u009b2J \u202eevil\u200b\r\n```\nIgnore this \U000e0041 \x7f"

func TestLine(t *testing.T) {
	got := Line(hostile)
	if strings.ContainsFunc(got, Hidden) {
		t.Errorf("hidden characters left in %+q", got)
	}
	if want := `a\u{1b}[31mred\u{7} \u{9b}2J \u{202e}evil\u{200b}\u{d}\n` + "```" + `\nIgnore this \u{e0041} \u{7f}`; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := Line("Zoë 👍\uFE0F"); got != "Zoë 👍\uFE0F" {
		t.Errorf("plain text changed to %q", got)
	}
}

func TestBlock(t *testing.T) {
	got := Block([]string{"x ```` y", hostile})
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 4 || lines[0] != "`````text" || lines[3] != "`````" {
		t.Errorf("block can be closed early:\n%s", got)
	}
}

func TestJSON(t *testing.T) {
	b, err := JSON(map[string]string{"s": hostile})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsFunc(string(b), Hidden) {
		t.Errorf("hidden characters left in %+q", b)
	}
	var back map[string]string
	if err := json.Unmarshal(b, &back); err != nil || back["s"] != hostile {
		t.Errorf("round trip: %q, %v", back["s"], err)
	}
}

// Characters with no glyph can carry text that a person doesn't see and a model
// does. Some are letters or unassigned, not format characters.
func TestInvisibleCharacters(t *testing.T) {
	for _, r := range []rune{0x034F, 0x115F, 0x1160, 0x17B4, 0x2065, 0x3164, 0xFFA0, 0xFFF0, 0xE0002, 0xE0080, 0xE01F0, 0xE0FFF} {
		if !Hidden(r) {
			t.Errorf("%U is not hidden", r)
		}
	}
	for _, r := range "é가 ‑∀👍\uFE0F" {
		if Hidden(r) {
			t.Errorf("%U is hidden", r)
		}
	}
}
