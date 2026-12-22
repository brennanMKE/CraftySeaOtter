// Package json_test checks the guidance for encoding/json.
package json_test

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestNamesMatchAnyCaseAndLastDuplicateWins(t *testing.T) {
	var v struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal([]byte(`{"role":"user","ROLE":"admin"}`), &v); err != nil || v.Role != "admin" {
		t.Errorf("got %q, %v; the card says the last of any case wins", v.Role, err)
	}
}

func TestDecodeIgnoresWhatFollows(t *testing.T) {
	const body = `{"id":1} trailing`
	var v struct{ ID int }
	dec := json.NewDecoder(strings.NewReader(body))
	if err := dec.Decode(&v); err != nil || v.ID != 1 {
		t.Errorf("first Decode: %+v, %v", v, err)
	}
	if err := dec.Decode(new(json.RawMessage)); err == nil || err == io.EOF {
		t.Errorf("second Decode after bad input: %v, want a syntax error", err)
	}
	dec = json.NewDecoder(strings.NewReader("{\"id\":1}\n"))
	if err := dec.Decode(&v); err != nil {
		t.Error(err)
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		t.Errorf("second Decode after good input: %v, want io.EOF", err)
	}
}

func TestUnmarshalKeepsOldValues(t *testing.T) {
	type item struct {
		Name  string
		Admin bool
	}
	var one item
	many := []item{{"old", true}}
	m := map[string]int{"old": 1}
	for in, v := range map[string]any{`{"Name":"new"}`: &one, `[{"Name":"new"}]`: &many, `{"new":2}`: &m} {
		one.Admin = true
		if err := json.Unmarshal([]byte(in), v); err != nil {
			t.Fatal(err)
		}
	}
	if one != (item{"new", true}) {
		t.Errorf("struct: %+v", one)
	}
	if len(m) != 2 {
		t.Errorf("map: %v", m)
	}
	if many[0] != (item{"new", true}) {
		t.Errorf("slice element: %+v", many[0])
	}
	var fresh item
	if err := json.Unmarshal([]byte(`{"Name":"new"}`), &fresh); err != nil || fresh.Admin {
		t.Errorf("fresh: %+v, %v", fresh, err)
	}
}
