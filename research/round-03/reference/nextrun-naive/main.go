package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var names = map[string]time.Weekday{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}
var nth = map[string]int{"first": 1, "second": 2, "third": 3, "fourth": 4, "last": 5}

func die(v ...any) {
	fmt.Fprintln(os.Stderr, v...)
	os.Exit(2)
}

func main() {
	tz := flag.String("tz", "", "")
	from := flag.String("from", "", "")
	n := flag.Int("n", 5, "")
	flag.Parse()
	if *tz == "" || *n < 1 || flag.NArg() != 1 {
		die("usage: nextrun -tz ZONE [-from TIME] [-n N] SCHEDULE")
	}
	loc, err := time.LoadLocation(*tz)
	if err != nil {
		die(err)
	}
	start := time.Now()
	if *from != "" {
		if start, err = time.Parse(time.RFC3339, *from); err != nil {
			die(err)
		}
	}
	start = start.In(loc)
	parts := strings.Split(strings.ToLower(flag.Arg(0)), " at ")
	if len(parts) != 2 {
		die("bad schedule")
	}
	at, err := time.Parse("15:04", parts[1])
	if err != nil {
		die(err)
	}
	w := strings.Fields(parts[0])
	var on func(t time.Time) bool
	switch {
	case parts[0] == "daily":
		on = func(time.Time) bool { return true }
	case parts[0] == "weekdays":
		on = func(t time.Time) bool { return t.Weekday() >= 1 && t.Weekday() <= 5 }
	case len(w) == 3 && w[0] == "monthly":
		d, err := strconv.Atoi(w[2])
		if err != nil || d < 1 || d > 31 {
			die("bad day")
		}
		on = func(t time.Time) bool {
			last := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, loc).Day()
			return t.Day() == d || (d > last && t.Day() == last)
		}
	case len(w) == 4 && w[0] == "monthly":
		k, ok := nth[w[2]]
		wd, ok2 := names[w[3]]
		if !ok || !ok2 {
			die("bad schedule")
		}
		on = func(t time.Time) bool {
			if t.Weekday() != wd {
				return false
			}
			if k == 5 {
				return t.AddDate(0, 0, 7).Month() != t.Month()
			}
			return (t.Day()-1)/7+1 == k
		}
	default:
		set := map[time.Weekday]bool{}
		for _, s := range strings.Split(parts[0], ",") {
			d, ok := names[s]
			if !ok {
				die("bad day", s)
			}
			set[d] = true
		}
		on = func(t time.Time) bool { return set[t.Weekday()] }
	}
	t := time.Date(start.Year(), start.Month(), start.Day(), at.Hour(), at.Minute(), 0, 0, loc)
	for c := 0; c < *n; t = t.Add(24 * time.Hour) {
		if t.After(start) && on(t) {
			fmt.Println(t.Format(time.RFC3339))
			c++
		}
	}
}
