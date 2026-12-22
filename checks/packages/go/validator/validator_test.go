// Package validator_test checks the guidance for
// github.com/go-playground/validator/v10.
package validator_test

import (
	"testing"

	"github.com/go-playground/validator/v10"
)

func ok(t *testing.T, what string, v any) {
	t.Helper()
	if err := validator.New(validator.WithRequiredStructEnabled()).Struct(v); err != nil {
		t.Errorf("%s: %v; want it accepted", what, err)
	}
}

func bad(t *testing.T, what string, v any) {
	t.Helper()
	if err := validator.New(validator.WithRequiredStructEnabled()).Struct(v); err == nil {
		t.Errorf("%s: accepted; want an error", what)
	}
}

type item struct {
	Qty int `validate:"min=1"`
}

// Elements of a slice or map are checked only after dive.
func TestDive(t *testing.T) {
	type order struct {
		Items []item `validate:"required"`
	}
	type dived struct {
		Items []item `validate:"required,dive"`
	}
	ok(t, "without dive", order{[]item{{-5}}})
	bad(t, "with dive", dived{[]item{{-5}}})
	type tags struct {
		T []string `validate:"max=3"` // the number of tags
	}
	type divedTags struct {
		T []string `validate:"max=3,dive,max=5"`
	}
	ok(t, "a long tag", tags{[]string{"far too long"}})
	bad(t, "a long tag with dive", divedTags{[]string{"far too long"}})
	type nested struct{ Item item }
	bad(t, "a nested struct without any tag", nested{item{-5}})
}

// required refuses 0 and false, and omitempty lets 0 skip the rules after it.
func TestZeroValues(t *testing.T) {
	type req struct {
		Active bool `validate:"required"`
	}
	type ptr struct {
		Active *bool `validate:"required"`
	}
	f := false
	bad(t, "required false", req{false})
	ok(t, "required pointer to false", ptr{&f})
	bad(t, "required nil", ptr{nil})

	type omit struct {
		Qty int `validate:"omitempty,min=1"`
	}
	type omitNil struct {
		Qty *int `validate:"omitnil,min=1"`
	}
	zero := 0
	ok(t, "omitempty,min=1 with 0", omit{0})
	bad(t, "omitnil,min=1 with 0", omitNil{&zero})
	ok(t, "omitnil,min=1 with nil", omitNil{nil})
}

// url and uri accept any scheme.
func TestURL(t *testing.T) {
	type link struct {
		URL string `validate:"url"`
	}
	type web struct {
		URL string `validate:"http_url"`
	}
	for _, u := range []string{"javascript://example.com/%0Aalert(1)", "file:///etc/passwd", "gopher://localhost:6379/"} {
		ok(t, u, link{u})
		bad(t, "http_url "+u, web{u})
	}
	ok(t, "http_url", web{"https://example.com/a"})
	ok(t, "http_url to loopback", web{"http://127.0.0.1/"})
}

// A struct field with required is checked only with WithRequiredStructEnabled.
func TestRequiredStruct(t *testing.T) {
	type addr struct{ City string }
	type user struct {
		Addr addr `validate:"required"`
	}
	bad(t, "an empty struct", user{})
	if err := validator.New().Struct(user{}); err != nil {
		t.Errorf("without the option: %v; the card says it is accepted", err)
	}
}
