package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

type Job struct {
	Name    string
	Command []string
	Dir     string
	Env     map[string]string
	Timeout string
	After   []string
}

func die(v ...any) {
	fmt.Fprintln(os.Stderr, v...)
	os.Exit(2)
}

func runJob(j Job, base, logs string) string {
	ctx := context.Background()
	if j.Timeout != "" {
		d, _ := time.ParseDuration(j.Timeout)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, j.Command[0], j.Command[1:]...)
	cmd.Dir = filepath.Join(base, j.Dir)
	cmd.Env = os.Environ()
	for k, v := range j.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	os.WriteFile(filepath.Join(logs, j.Name+".log"), out, 0644)
	if ctx.Err() == context.DeadlineExceeded {
		return "timed out"
	}
	if err == nil {
		return "ok"
	}
	if ee, ok := err.(*exec.ExitError); ok {
		if ee.ExitCode() == -1 {
			return "failed (killed)"
		}
		return fmt.Sprintf("failed (exit %d)", ee.ExitCode())
	}
	return "failed (could not start)"
}

func main() {
	n := flag.Int("j", 4, "")
	logs := flag.String("logs", "logs", "")
	flag.Parse()
	b, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		die(err)
	}
	var jobs []Job
	if err := json.Unmarshal(b, &jobs); err != nil {
		die(err)
	}
	idx := map[string]int{}
	for i, j := range jobs {
		if _, dup := idx[j.Name]; dup || !regexp.MustCompile(`^[\w-]+$`).MatchString(j.Name) {
			die("bad or duplicate name", j.Name)
		}
		if len(j.Command) == 0 {
			die("no command for", j.Name)
		}
		if j.Timeout != "" {
			if _, err := time.ParseDuration(j.Timeout); err != nil {
				die(err)
			}
		}
		idx[j.Name] = i
	}
	state := make([]int, len(jobs))
	var visit func(i int)
	visit = func(i int) {
		if state[i] == 1 {
			die("circular dependency")
		}
		if state[i] == 2 {
			return
		}
		state[i] = 1
		for _, a := range jobs[i].After {
			k, ok := idx[a]
			if !ok {
				die("unknown job", a)
			}
			visit(k)
		}
		state[i] = 2
	}
	for i := range jobs {
		visit(i)
	}
	os.MkdirAll(*logs, 0755)
	base := filepath.Dir(flag.Arg(0))
	done := make([]chan struct{}, len(jobs))
	for i := range done {
		done[i] = make(chan struct{})
	}
	results := make([]string, len(jobs))
	sem := make(chan struct{}, *n)
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(done[i])
			for _, a := range j.After {
				<-done[idx[a]]
				if results[idx[a]] != "ok" {
					results[i] = "skipped"
					return
				}
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = runJob(j, base, *logs)
		}()
	}
	wg.Wait()
	code := 0
	for i, j := range jobs {
		fmt.Printf("%s: %s\n", j.Name, results[i])
		if results[i] != "ok" {
			code = 1
		}
	}
	os.Exit(code)
}
