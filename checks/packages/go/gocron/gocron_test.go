// Package gocron_test checks the guidance for github.com/go-co-op/gocron/v2.
package gocron_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
	"github.com/jonboulle/clockwork"
)

func scheduler(t *testing.T, o ...gocron.SchedulerOption) gocron.Scheduler {
	t.Helper()
	s, err := gocron.NewScheduler(o...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Shutdown() })
	return s
}

func add(t *testing.T, s gocron.Scheduler, d gocron.JobDefinition, f any, o ...gocron.JobOption) gocron.Job {
	t.Helper()
	j, err := s.NewJob(d, gocron.NewTask(f), o...)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// A run that takes longer than the interval overlaps the next one.
func TestOverlap(t *testing.T) {
	try := func(o ...gocron.JobOption) int32 {
		var now, most atomic.Int32
		s := scheduler(t)
		add(t, s, gocron.DurationJob(20*time.Millisecond), func() {
			if n := now.Add(1); n > most.Load() {
				most.Store(n)
			}
			time.Sleep(150 * time.Millisecond)
			now.Add(-1)
		}, o...)
		s.Start()
		time.Sleep(400 * time.Millisecond)
		return most.Load()
	}
	if n := try(); n < 2 {
		t.Errorf("%d at once; the card says runs overlap", n)
	}
	if n := try(gocron.WithSingletonMode(gocron.LimitModeReschedule)); n != 1 {
		t.Errorf("singleton: %d at once", n)
	}
}

// A panic in a job ends the program, unless a listener for panics is set.
func TestPanic(t *testing.T) {
	if os.Getenv("GOCRON_PANIC") != "" { // the child process
		s := scheduler(t)
		add(t, s, gocron.OneTimeJob(gocron.OneTimeJobStartImmediately()), func() { panic("boom") })
		s.Start()
		time.Sleep(5 * time.Second)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPanic$")
	cmd.Env = append(os.Environ(), "GOCRON_PANIC=1")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "panic: boom") {
		t.Errorf("%v\n%s; the card says the program ends", err, out)
	}

	s := scheduler(t, gocron.WithGlobalJobOptions(gocron.WithEventListeners(
		gocron.AfterJobRunsWithPanic(func(_ uuid.UUID, _ string, v any) { t.Log("heard", v) }))))
	var runs atomic.Int32
	add(t, s, gocron.DurationJob(30*time.Millisecond), func() { runs.Add(1); panic("boom") })
	s.Start()
	time.Sleep(300 * time.Millisecond)
	if runs.Load() < 2 {
		t.Errorf("%d runs; the card says the job goes on", runs.Load())
	}
}

type log struct{ n atomic.Int32 }

func (l *log) Debug(string, ...any) {}
func (l *log) Info(string, ...any)  {}
func (l *log) Warn(string, ...any)  { l.n.Add(1) }
func (l *log) Error(string, ...any) { l.n.Add(1) }

// An error that a job returns reaches a listener and not the logger.
func TestErrorsAreSilent(t *testing.T) {
	var l log
	s := scheduler(t, gocron.WithLogger(&l))
	errs := make(chan error, 9)
	fail := func() error { return errors.New("failed") }
	once := gocron.OneTimeJob(gocron.OneTimeJobStartImmediately())
	add(t, s, once, fail)
	add(t, s, once, fail, gocron.WithEventListeners(
		gocron.AfterJobRunsWithError(func(_ uuid.UUID, _ string, err error) { errs <- err })))
	s.Start()
	time.Sleep(200 * time.Millisecond)
	if len(errs) != 1 || l.n.Load() != 0 {
		t.Errorf("%d errors heard, %d logged", len(errs), l.n.Load())
	}
}

// The first run comes after one interval.
func TestFirstRun(t *testing.T) {
	s := scheduler(t)
	var a, b atomic.Int32
	add(t, s, gocron.DurationJob(time.Hour), func() { a.Add(1) })
	add(t, s, gocron.DurationJob(time.Hour), func() { b.Add(1) }, gocron.WithStartAt(gocron.WithStartImmediately()))
	s.Start()
	time.Sleep(100 * time.Millisecond)
	if a.Load() != 0 || b.Load() != 1 {
		t.Errorf("%d and %d runs", a.Load(), b.Load())
	}
}

// At 02:30 on the day clocks go forward, a cron job is skipped, and a daily job
// runs an hour early in New York and an hour late in Berlin. A policy settles it.
func TestDaylightSaving(t *testing.T) {
	for _, c := range []struct {
		zone, cron, daily string
		eve               [2]int
	}{
		{"America/New_York", "15 02:30", "14 01:30", [2]int{3, 13}},
		{"Europe/Berlin", "29 02:30", "28 03:30", [2]int{3, 27}},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		clock := clockwork.NewFakeClockAt(time.Date(2027, time.Month(c.eve[0]), c.eve[1], 12, 0, 0, 0, loc))
		s := scheduler(t, gocron.WithLocation(loc), gocron.WithClock(clock))
		cron, daily := gocron.CronJob("30 2 * * *", false), gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(2, 30, 0)))
		after := gocron.WithDaylightSavingsTimePolicy(gocron.DaylightSavingsTimeRunAfterTransition)
		late := fmt.Sprintf("%d 03:30", c.eve[1]+1)
		want := map[string]string{"cron": c.cron, "daily": c.daily, "cron after": late, "daily after": late}
		jobs := map[string]gocron.Job{
			"cron": add(t, s, cron, func() {}), "daily": add(t, s, daily, func() {}),
			"cron after": add(t, s, cron, func() {}, after), "daily after": add(t, s, daily, func() {}, after),
		}
		s.Start()
		for name, j := range jobs {
			next, err := j.NextRun()
			if got := next.In(loc).Format("02 15:04"); err != nil || got != want[name] {
				t.Errorf("%s, %s: next %s, %v; want %s", c.zone, name, got, err, want[name])
			}
		}
	}
}

// The time zone is the machine's unless one is given.
func TestLocation(t *testing.T) {
	local := time.Local
	defer func() { time.Local = local }()
	karachi, err := time.LoadLocation("Asia/Karachi") // UTC+5
	if err != nil {
		t.Fatal(err)
	}
	time.Local = karachi
	clock := clockwork.NewFakeClockAt(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	for _, c := range []struct {
		o    []gocron.SchedulerOption
		want int
	}{{nil, 4}, {[]gocron.SchedulerOption{gocron.WithLocation(time.UTC)}, 9}} {
		s := scheduler(t, append(c.o, gocron.WithClock(clock))...)
		j := add(t, s, gocron.CronJob("0 9 * * *", false), func() {})
		s.Start()
		if n, err := j.NextRun(); err != nil || n.UTC().Hour() != c.want {
			t.Errorf("%v, %v; want %d UTC", n, err, c.want)
		}
	}
}

type locker struct{ taken atomic.Bool }

func (l *locker) Lock(context.Context, string) (gocron.Lock, error) {
	if l.taken.Swap(true) {
		return nil, errors.New("taken")
	}
	return l, nil
}
func (l *locker) Unlock(context.Context) error { return nil }

// Each instance of a service runs every job, unless they share a locker.
func TestReplicas(t *testing.T) {
	try := func(o ...gocron.SchedulerOption) int32 {
		var runs atomic.Int32
		for range 2 {
			s := scheduler(t, o...)
			add(t, s, gocron.OneTimeJob(gocron.OneTimeJobStartImmediately()), func() { runs.Add(1) }, gocron.WithName("bill"))
			s.Start()
		}
		time.Sleep(200 * time.Millisecond)
		return runs.Load()
	}
	if n := try(); n != 2 {
		t.Errorf("%d runs; the card says 2", n)
	}
	if n := try(gocron.WithDistributedLocker(&locker{})); n != 1 {
		t.Errorf("with a locker: %d runs", n)
	}
}
