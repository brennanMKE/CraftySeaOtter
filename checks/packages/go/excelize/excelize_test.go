// Package excelize_test checks the guidance for github.com/xuri/excelize/v2.
package excelize_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

const sheet = "Sheet1"

func set(t *testing.T, f *excelize.File, cells map[string]any) {
	t.Helper()
	for c, v := range cells {
		if err := f.SetCellValue(sheet, c, v); err != nil {
			t.Fatal(err)
		}
	}
}

func cell(t *testing.T, f *excelize.File, c string, o ...excelize.Options) string {
	t.Helper()
	s, err := f.GetCellValue(sheet, c, o...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Rows have no trailing empty cells, so their lengths differ.
func TestShortRows(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	set(t, f, map[string]any{"A1": "name", "B1": "mail", "C1": "note", "A2": "ann"})
	rows, err := f.GetRows(sheet)
	if err != nil || len(rows) != 2 || len(rows[0]) != 3 || len(rows[1]) != 1 {
		t.Errorf("%q, %v; the card says the second row has one cell", rows, err)
	}
}

// Reading gives the text as displayed, not the stored value.
func TestFormattedValue(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	style, err := f.NewStyle(&excelize.Style{NumFmt: 4}) // #,##0.00
	if err != nil {
		t.Fatal(err)
	}
	set(t, f, map[string]any{"A1": 1234.5678})
	if err := f.SetCellStyle(sheet, "A1", "A1", style); err != nil {
		t.Fatal(err)
	}
	if s := cell(t, f, "A1"); s != "1,234.57" {
		t.Errorf("%q; the card says 1,234.57", s)
	}
	if s := cell(t, f, "A1", excelize.Options{RawCellValue: true}); s != "1234.5678" {
		t.Errorf("raw: %q", s)
	}
}

// A formula written by the package has no value until it is calculated.
func TestFormula(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	set(t, f, map[string]any{"A1": 2, "A2": 3})
	if err := f.SetCellFormula(sheet, "A3", "SUM(A1:A2)"); err != nil {
		t.Fatal(err)
	}
	if s := cell(t, f, "A3"); s != "" {
		t.Errorf("%q; the card says it is empty", s)
	}
	if s, err := f.CalcCellValue(sheet, "A3"); err != nil || s != "5" {
		t.Errorf("%q, %v", s, err)
	}
	// After a change the old value would stay, so calculate again.
	set(t, f, map[string]any{"B1": "=1+1"})
	if s, _ := f.GetCellFormula(sheet, "B1"); s != "" {
		t.Errorf("SetCellValue made the formula %q", s)
	}
}

// The default limit on unpacked size is over 16 GB.
func TestUnzipLimit(t *testing.T) {
	if excelize.UnzipSizeLimit < 16_000_000_000 {
		t.Errorf("limit %d", excelize.UnzipSizeLimit)
	}
	f := excelize.NewFile()
	defer f.Close()
	set(t, f, map[string]any{"A1": strings.Repeat("a", 30000), "A2": strings.Repeat("b", 30000), "A3": strings.Repeat("c", 30000)})
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	if b.Len() > 20000 {
		t.Fatalf("%d bytes packed", b.Len())
	}
	if _, err := excelize.OpenReader(bytes.NewReader(b.Bytes()), excelize.Options{UnzipSizeLimit: 50000, UnzipXMLSizeLimit: 50000}); err == nil {
		t.Error("a file over the limit was opened")
	}
	g, err := excelize.OpenReader(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	g.Close()
}

// Without Flush the file is written without an error and can't be opened.
func TestStreamFlush(t *testing.T) {
	try := func(flush bool) error {
		f := excelize.NewFile()
		defer f.Close()
		w, err := f.NewStreamWriter(sheet)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.SetRow("A1", []any{"x"}); err != nil {
			t.Fatal(err)
		}
		if flush {
			if err := w.Flush(); err != nil {
				t.Fatal(err)
			}
		}
		var b bytes.Buffer
		if err := f.Write(&b); err != nil {
			t.Fatalf("%v; the card says writing succeeds", err)
		}
		g, err := excelize.OpenReader(&b)
		if err != nil {
			return err
		}
		defer g.Close()
		_, err = g.GetCellValue(sheet, "A1")
		return err
	}
	if err := try(false); err == nil {
		t.Error("without Flush: the file can be read")
	}
	if err := try(true); err != nil {
		t.Errorf("with Flush: %v", err)
	}
}

// Numbers keep 15 digits, as in Excel; long ids must be text.
func TestLongNumbers(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	const id = "12345678901234567890"
	set(t, f, map[string]any{"A1": uint64(12345678901234567890), "A2": id})
	if s := cell(t, f, "A1", excelize.Options{RawCellValue: true}); s != id {
		t.Errorf("raw: %s", s)
	}
	if s := cell(t, f, "A1"); s != "1.23456789012346E+19" {
		t.Errorf("number: %s; the card says it is rounded", s)
	}
	if s := cell(t, f, "A2"); s != id {
		t.Errorf("text: %s", s)
	}
}
