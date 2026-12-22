// Package slog_test checks the guidance for log/slog.
package slog_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

type hidden string

func (hidden) LogValue() slog.Value { return slog.StringValue("REDACTED") }

type redacted string

func (redacted) LogValue() slog.Value         { return slog.StringValue("REDACTED") }
func (redacted) String() string               { return "REDACTED" }
func (redacted) MarshalText() ([]byte, error) { return []byte("REDACTED"), nil }

func log(f func(*slog.Logger)) (text, json string) {
	var a, b bytes.Buffer
	f(slog.New(slog.NewTextHandler(&a, nil)))
	f(slog.New(slog.NewJSONHandler(&b, nil)))
	return a.String(), b.String()
}

func TestLogValueInsideStruct(t *testing.T) {
	text, json := log(func(l *slog.Logger) { l.Info("m", "key", hidden("s3cret")) })
	if strings.Contains(text+json, "s3cret") {
		t.Errorf("direct: %s%s", text, json)
	}
	type config struct{ Key hidden }
	text, json = log(func(l *slog.Logger) { l.Info("m", "config", config{"s3cret"}) })
	if !strings.Contains(text, "s3cret") || !strings.Contains(json, "s3cret") {
		t.Errorf("nested: %s%s; the card says LogValue isn't called", text, json)
	}
	type safe struct{ Key redacted }
	text, json = log(func(l *slog.Logger) { l.Info("m", "config", safe{"s3cret"}) })
	if strings.Contains(text+json, "s3cret") {
		t.Errorf("with String and MarshalText: %s%s", text, json)
	}
}

func TestTextHandlerIgnoresJSONTags(t *testing.T) {
	type user struct {
		Name     string
		Password string `json:"-"`
	}
	text, json := log(func(l *slog.Logger) { l.Info("m", "user", user{"otto", "s3cret"}) })
	if !strings.Contains(text, "s3cret") || strings.Contains(json, "s3cret") {
		t.Errorf("%s%s", text, json)
	}
}

type traceKey struct{}

// embedded overrides only Handle, so With returns the inner handler.
type embedded struct{ slog.Handler }

func (h embedded) Handle(ctx context.Context, r slog.Record) error {
	if id, ok := ctx.Value(traceKey{}).(string); ok {
		r.AddAttrs(slog.String("trace", id))
	}
	return h.Handler.Handle(ctx, r)
}

type complete struct{ embedded }

func (h complete) WithAttrs(as []slog.Attr) slog.Handler {
	return complete{embedded{h.Handler.WithAttrs(as)}}
}
func (h complete) WithGroup(name string) slog.Handler {
	return complete{embedded{h.Handler.WithGroup(name)}}
}

func TestEmbeddedHandler(t *testing.T) {
	ctx := context.WithValue(t.Context(), traceKey{}, "abc")
	run := func(wrap func(slog.Handler) slog.Handler, with bool) string {
		var b bytes.Buffer
		l := slog.New(wrap(slog.NewTextHandler(&b, nil)))
		if with {
			l = l.With("a", 1)
		}
		l.InfoContext(ctx, "m")
		return b.String()
	}
	short := func(h slog.Handler) slog.Handler { return embedded{h} }
	full := func(h slog.Handler) slog.Handler { return complete{embedded{h}} }
	if got := run(short, false); !strings.Contains(got, "trace=abc") {
		t.Errorf("without With: %s", got)
	}
	if got := run(short, true); strings.Contains(got, "trace=abc") {
		t.Errorf("after With: %s; the card says the wrapper is gone", got)
	}
	for name, wrap := range map[string]func(slog.Handler) slog.Handler{"short": short, "full": full} {
		var b bytes.Buffer
		slog.New(wrap(slog.NewTextHandler(&b, nil))).WithGroup("g").InfoContext(ctx, "m")
		if got := strings.Contains(b.String(), "trace=abc"); got != (name == "full") {
			t.Errorf("%s, after WithGroup: %s", name, b.String())
		}
	}
	if got := run(full, true); !strings.Contains(got, "trace=abc") {
		t.Errorf("complete, after With: %s", got)
	}
}
