// Command runjobs runs the jobs described in a JSON file, side by side and in dependency order.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

type job struct {
	Name    string            `json:"name"`
	Command []string          `json:"command"`
	Dir     string            `json:"dir"`
	Env     map[string]string `json:"env"`
	Timeout string            `json:"timeout"`
	After   []string          `json:"after"`

	limit  time.Duration
	done   chan struct{}
	result string
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func load(path string) ([]*job, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var jobs []*job
	if err := json.Unmarshal(b, &jobs); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	byName := map[string]*job{}
	fold := map[string]bool{}
	for i, j := range jobs {
		if j == nil || !namePattern.MatchString(j.Name) {
			return nil, fmt.Errorf("job %d: the name must be letters, digits, - and _", i+1)
		}
		if byName[j.Name] != nil {
			return nil, fmt.Errorf("two jobs are called %q", j.Name)
		}
		if fold[strings.ToLower(j.Name)] {
			return nil, fmt.Errorf("job %q: another name differs only in capitals, so their logs would collide", j.Name)
		}
		fold[strings.ToLower(j.Name)] = true
		byName[j.Name] = j
		if len(j.Command) == 0 || j.Command[0] == "" {
			return nil, fmt.Errorf("job %q has no command", j.Name)
		}
		if j.Timeout != "" {
			if j.limit, err = time.ParseDuration(j.Timeout); err != nil || j.limit <= 0 {
				return nil, fmt.Errorf("job %q: bad timeout %q", j.Name, j.Timeout)
			}
		}
		j.done = make(chan struct{})
	}
	state := map[*job]int{}
	var visit func(j *job) error
	visit = func(j *job) error {
		switch state[j] {
		case 1:
			return fmt.Errorf("job %q waits for itself in a circle", j.Name)
		case 2:
			return nil
		}
		state[j] = 1
		for _, n := range j.After {
			dep := byName[n]
			if dep == nil {
				return fmt.Errorf("job %q waits for %q, which isn't there", j.Name, n)
			}
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[j] = 2
		return nil
	}
	for _, j := range jobs {
		if err := visit(j); err != nil {
			return nil, err
		}
	}
	return jobs, nil
}

// run executes one job in its own process group and returns its result line.
func (j *job) run(ctx context.Context, base, logs string) string {
	log, err := os.Create(filepath.Join(logs, j.Name+".log"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "runjobs:", err)
		return "failed (could not start)"
	}
	defer log.Close()
	dir := base
	if filepath.IsAbs(j.Dir) {
		dir = j.Dir
	} else if j.Dir != "" {
		dir = filepath.Join(base, j.Dir)
	}
	cmd := exec.Command(j.Command[0], j.Command[1:]...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	for k, v := range j.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	// A file, not a pipe: Wait then doesn't depend on background helpers.
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "runjobs: %s: %v\n", j.Name, err)
		return "failed (could not start)"
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	var expired <-chan time.Time
	if j.limit > 0 {
		t := time.NewTimer(j.limit)
		defer t.Stop()
		expired = t.C
	}
	stop := func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		// Give the group a moment to tidy up, then make sure.
		for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if syscall.Kill(-cmd.Process.Pid, 0) == syscall.ESRCH {
				break
			}
		}
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-wait
	}
	select {
	case err = <-wait:
	case <-expired:
		stop()
		return "timed out"
	case <-ctx.Done():
		stop()
		return "failed (killed)"
	}
	var ee *exec.ExitError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &ee) && ee.ExitCode() >= 0:
		return fmt.Sprintf("failed (exit %d)", ee.ExitCode())
	default:
		return "failed (killed)"
	}
}

func main() {
	n := flag.Int("j", 4, "most jobs at once")
	logs := flag.String("logs", "logs", "folder for the logs")
	flag.Parse()
	die := func(v ...any) {
		fmt.Fprintln(os.Stderr, append([]any{"runjobs:"}, v...)...)
		os.Exit(2)
	}
	if flag.NArg() != 1 || *n < 1 {
		die("usage: runjobs [-j N] [-logs DIR] jobs.json")
	}
	jobs, err := load(flag.Arg(0))
	if err != nil {
		die(err)
	}
	base, err := filepath.Abs(filepath.Dir(flag.Arg(0)))
	if err != nil {
		die(err)
	}
	if err := os.MkdirAll(*logs, 0o755); err != nil {
		die(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	byName := map[string]*job{}
	for _, j := range jobs {
		byName[j.Name] = j
	}
	slots := make(chan struct{}, *n)
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Go(func() {
			defer close(j.done)
			for _, a := range j.After {
				<-byName[a].done
				if byName[a].result != "ok" {
					j.result = "skipped"
					return
				}
			}
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
			}
			if ctx.Err() != nil {
				j.result = "skipped"
				return
			}
			defer func() { <-slots }()
			j.result = j.run(ctx, base, *logs)
		})
	}
	wg.Wait()
	code := 0
	for _, j := range jobs {
		fmt.Printf("%s: %s\n", j.Name, j.result)
		if j.result != "ok" {
			code = 1
		}
	}
	if ctx.Err() != nil {
		code = 130
	}
	os.Exit(code)
}
