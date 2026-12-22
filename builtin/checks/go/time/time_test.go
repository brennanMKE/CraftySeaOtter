// Package time_test checks the guidance for time.
package time_test

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAddDateOverflows(t *testing.T) {
	jan := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	if got := jan.AddDate(0, 1, 0).Format(time.DateOnly); got != "2026-03-03" {
		t.Errorf("Jan 31 plus a month is %s", got)
	}
	// Day 0 of the month after the target is the target's last day.
	last := time.Date(2026, 1+2, 0, 0, 0, 0, 0, time.UTC).Day()
	if got := time.Date(2026, 1+1, min(31, last), 9, 0, 0, 0, time.UTC).Format(time.DateOnly); got != "2026-02-28" {
		t.Errorf("clamped: %s", got)
	}
}

func TestParseInventsZones(t *testing.T) {
	old := time.Local
	time.Local = time.UTC // the result depends on the machine's zone
	defer func() { time.Local = old }()
	want := time.Date(2026, 1, 5, 14, 0, 0, 0, time.UTC)

	got, err := time.Parse(time.RFC1123, "Mon, 05 Jan 2026 09:00:00 EST")
	if err != nil {
		t.Fatal(err)
	}
	name, offset := got.Zone()
	if name != "EST" || offset != 0 || got.Equal(want) {
		t.Errorf("got %v (%s, %d); the card says EST gets offset 0", got, name, offset)
	}
	time.Local = zone(t, "America/New_York")
	if got, err = time.Parse(time.RFC1123, "Mon, 05 Jan 2026 09:00:00 EST"); err != nil || !got.Equal(want) {
		t.Errorf("with a local zone that has EST: %v, %v", got, err)
	}
	time.Local = time.UTC
	got, err = time.ParseInLocation(time.RFC1123, "Mon, 05 Jan 2026 09:00:00 EST", zone(t, "America/New_York"))
	if err != nil || !got.Equal(want) {
		t.Errorf("in New York: %v, %v", got, err)
	}
	got, err = time.Parse(time.RFC1123Z, "Mon, 05 Jan 2026 09:00:00 -0500")
	if err != nil || !got.Equal(want) {
		t.Errorf("numeric: %v, %v", got, err)
	}
}

func TestLiteralZ(t *testing.T) {
	at := time.Date(2026, 7, 1, 9, 0, 0, 0, zone(t, "America/New_York"))
	const layout = "2006-01-02T15:04:05Z"
	if got := at.Format(layout); got != "2026-07-01T09:00:00Z" {
		t.Errorf("got %s; the card says Z is copied without converting", got)
	}
	for _, got := range []string{at.UTC().Format(layout), at.UTC().Format(time.RFC3339)} {
		if got != "2026-07-01T13:00:00Z" {
			t.Errorf("after UTC(): %s", got)
		}
	}
	if got := at.Format(time.RFC3339); got != "2026-07-01T09:00:00-04:00" {
		t.Errorf("RFC3339: %s", got)
	}
}

func TestTruncateDayIsUTC(t *testing.T) {
	ny := zone(t, "America/New_York")
	at := time.Date(2026, 7, 1, 21, 0, 0, 0, ny)
	if got := at.Truncate(24 * time.Hour); !got.Equal(time.Date(2026, 7, 1, 20, 0, 0, 0, ny)) {
		t.Errorf("Truncate: %v", got)
	}
	y, m, d := at.Date()
	if got := time.Date(y, m, d, 0, 0, 0, 0, ny).Format(time.DateTime); got != "2026-07-01 00:00:00" {
		t.Errorf("Date: %v", got)
	}
}

func TestDateInDaylightSavingGap(t *testing.T) {
	for name, want := range map[string]string{
		"America/New_York": "2026-03-08 01:30:00", // an hour early
		"Europe/Berlin":    "2026-03-29 03:30:00",
	} {
		day := 8
		if name == "Europe/Berlin" {
			day = 29
		}
		got := time.Date(2026, 3, day, 2, 30, 0, 0, zone(t, name))
		if got.Format(time.DateTime) != want {
			t.Errorf("02:30 in %s: %v, want %s", name, got, want)
		}
		// The correction for an hour's gap: RFC 5545 wants 03:30 in both.
		if got.Hour() < 2 {
			got = got.Add(time.Hour)
		}
		if got.Hour() != 3 || got.Minute() != 30 {
			t.Errorf("corrected in %s: %v", name, got)
		}
	}
}
