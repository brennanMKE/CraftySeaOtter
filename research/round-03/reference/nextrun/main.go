// Command nextrun lists the next runs of a wall-clock schedule in a time zone.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

type schedule struct {
	hour, min int
	on        func(y int, m time.Month, d int) bool
}

var (
	weekday  = map[string]time.Weekday{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}
	ordinals = map[string]int{"first": 0, "second": 1, "third": 2, "fourth": 3, "last": -1}
	clock    = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)
)

func dayOfWeek(y int, m time.Month, d int) time.Weekday {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Weekday()
}

func daysIn(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }

func parse(text string) (s schedule, err error) {
	bad := fmt.Errorf("can't read the schedule %q", text)
	f := strings.Fields(strings.ToLower(text))
	n := len(f)
	if n < 3 || f[n-2] != "at" {
		return s, bad
	}
	c := clock.FindStringSubmatch(f[n-1])
	if c == nil {
		return s, fmt.Errorf("%q is not a time between 00:00 and 23:59", f[n-1])
	}
	s.hour, _ = strconv.Atoi(c[1])
	s.min, _ = strconv.Atoi(c[2])
	f = f[:n-2]
	switch {
	case len(f) == 1 && f[0] == "daily":
		s.on = func(int, time.Month, int) bool { return true }
	case len(f) == 1 && f[0] == "weekdays":
		s.on = func(y int, m time.Month, d int) bool {
			w := dayOfWeek(y, m, d)
			return w != time.Saturday && w != time.Sunday
		}
	case len(f) == 1:
		set := map[time.Weekday]bool{}
		for _, name := range strings.Split(f[0], ",") {
			w, ok := weekday[name]
			if !ok {
				return s, bad
			}
			set[w] = true
		}
		s.on = func(y int, m time.Month, d int) bool { return set[dayOfWeek(y, m, d)] }
	case len(f) == 3 && f[0] == "monthly" && f[1] == "on":
		day, err := strconv.Atoi(f[2])
		if err != nil || day < 1 || day > 31 {
			return s, fmt.Errorf("%q is not a day of the month", f[2])
		}
		s.on = func(y int, m time.Month, d int) bool { return d == min(day, daysIn(y, m)) }
	case len(f) == 4 && f[0] == "monthly" && f[1] == "on":
		nth, ok1 := ordinals[f[2]]
		w, ok2 := weekday[f[3]]
		if !ok1 || !ok2 {
			return s, bad
		}
		s.on = func(y int, m time.Month, d int) bool {
			if dayOfWeek(y, m, d) != w {
				return false
			}
			if nth < 0 {
				return d+7 > daysIn(y, m)
			}
			return (d-1)/7 == nth
		}
	default:
		return s, bad
	}
	return s, nil
}

// instant gives the first moment the wall clock in loc shows the given time,
// or the first moment after the gap if it never does. time.Date does not
// promise which side it picks in those cases.
func instant(y int, m time.Month, d, hh, mm int, loc *time.Location) time.Time {
	wall := time.Date(y, m, d, hh, mm, 0, 0, time.UTC)
	offset := func(t time.Time) time.Duration {
		_, o := t.In(loc).Zone()
		return time.Duration(o) * time.Second
	}
	before, after := offset(wall.Add(-24*time.Hour)), offset(wall.Add(24*time.Hour))
	first := wall.Add(-max(before, after))
	second := wall.Add(-min(before, after))
	for _, t := range []time.Time{first, second} {
		if wall.Add(-offset(t)).Equal(t) {
			return t.In(loc)
		}
	}
	start, _ := second.In(loc).ZoneBounds()
	return start
}

func run() error {
	fs := flag.NewFlagSet("nextrun", flag.ContinueOnError)
	tz := fs.String("tz", "", "time zone of the schedule, required")
	fromText := fs.String("from", "", "moment to start from, RFC 3339 (default now)")
	n := fs.Int("n", 5, "number of runs")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New(`usage: nextrun -tz ZONE [-from TIME] [-n COUNT] "SCHEDULE"`)
	}
	if *tz == "" {
		return errors.New("-tz is required")
	}
	loc, err := time.LoadLocation(*tz)
	if err != nil {
		return err
	}
	if *n < 1 {
		return errors.New("-n must be 1 or more")
	}
	from := time.Now()
	if *fromText != "" {
		if from, err = time.Parse(time.RFC3339, *fromText); err != nil {
			return err
		}
	}
	s, err := parse(fs.Arg(0))
	if err != nil {
		return err
	}
	day := from.In(loc)
	y, m, d := day.Date()
	last := from
	for i := -1; *n > 0; i++ {
		yy, mm, dd := time.Date(y, m, d+i, 0, 0, 0, 0, time.UTC).Date()
		if !s.on(yy, mm, dd) {
			continue
		}
		if t := instant(yy, mm, dd, s.hour, s.min, loc); t.After(last) {
			fmt.Println(t.Format(time.RFC3339))
			last = t
			*n--
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "nextrun:", err)
		os.Exit(2)
	}
}
