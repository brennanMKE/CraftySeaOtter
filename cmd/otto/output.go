package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/internal/safetext"
)

// The ANSI roles of docs/design-system.md section 2.5. Only the CLI's own words
// and checked values are styled, never text from a card.
const (
	styleBold    = "1"
	styleRed     = "31"
	styleGreen   = "32"
	styleYellow  = "33"
	styleBlue    = "34"
	styleMagenta = "35"
	styleCyan    = "36"
	styleDim     = "90"
)

func colorAllowed(f *os.File, getenv func(string) string) bool {
	if getenv("NO_COLOR") != "" || getenv("TERM") == "dumb" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (a *app) style(code, s string) string {
	if !a.color || code == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// wordStyle returns the style of a status, activity, kind or marker.
func wordStyle(word string) string {
	switch word {
	case "active":
		return styleGreen
	case "deprecated", "quiet", "guidance_stale", "overlay", "incubating", "older_copy", "unsigned":
		return styleYellow
	case "yanked", "suspended":
		return styleRed
	case "platform":
		return styleBlue
	case "stdlib":
		return styleMagenta
	case "stale", "archived", "removed":
		return styleDim
	}
	return ""
}

func (a *app) word(w string) string { return a.style(wordStyle(w), w) }

func (a *app) printf(format string, args ...any) { fmt.Fprintf(a.out, format, args...) }

func (a *app) heading(s string) { a.printf("\n%s\n\n", a.style(styleBold, "## "+s)) }

// block prints untrusted lines inside a fence they can't close.
func (a *app) block(lines []string) { a.out.WriteString(safetext.Block(lines)) }

func (a *app) printJSON(v any) error {
	b, err := safetext.JSON(v)
	if err != nil {
		return err
	}
	a.out.Write(b)
	return a.out.WriteByte('\n')
}

// note prints a remark for a person or an agent on standard error, where it
// can't be mistaken for a result.
func (a *app) note(format string, args ...any) {
	fmt.Fprintf(a.errOut, "%s: %s\n", a.name, safetext.Line(fmt.Sprintf(format, args...)))
}

func (a *app) printError(e *cliError) {
	if a.json {
		type jsonError struct {
			Code    string   `json:"code"`
			Message string   `json:"message"`
			Similar []string `json:"similar,omitempty"`
		}
		if b, err := safetext.JSON(map[string]jsonError{"error": {e.code, e.message, e.similar}}); err == nil {
			fmt.Fprintf(a.errOut, "%s\n", b)
			return
		}
	}
	a.note("%s", e.message)
	if len(e.similar) > 0 {
		a.note("close matches: %s", strings.Join(e.similar, ", "))
	}
}

// fields collects "name: value" lines and leaves out empty values.
type fields []string

func (f *fields) add(name, value string) {
	if value != "" {
		*f = append(*f, name+": "+value)
	}
}

func (f *fields) list(name string, values []string) { f.add(name, strings.Join(values, ", ")) }

func (f *fields) items(name string, values []string) {
	if len(values) > 0 {
		*f = append(*f, name+":")
		for _, v := range values {
			*f = append(*f, "  - "+v)
		}
	}
}

func (f *fields) count(name string, n *int64) {
	if n != nil {
		f.add(name, strconv.FormatInt(*n, 10))
	}
}
