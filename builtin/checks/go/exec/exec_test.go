//go:build unix

// Package exec_test checks the guidance for os/exec.
package exec_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The shell starts a child, which inherits the output pipe.
const withChild = "sleep 2 & wait"

func TestTimeoutWaitsForChildren(t *testing.T) {
	run := func(set func(*exec.Cmd)) (time.Duration, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", "-c", withChild)
		set(cmd)
		start := time.Now()
		_, err := cmd.Output()
		return time.Since(start), err
	}
	took, err := run(func(*exec.Cmd) {})
	if took < 1500*time.Millisecond {
		t.Errorf("returned after %v; the card says it waits for the child", took)
	}
	if err == nil || errors.Is(err, context.DeadlineExceeded) || err.Error() != "signal: killed" {
		t.Errorf("err = %v; the card says it isn't DeadlineExceeded", err)
	}
	took, err = run(func(c *exec.Cmd) { c.WaitDelay = 50 * time.Millisecond })
	if took > 1300*time.Millisecond || err == nil {
		t.Errorf("WaitDelay: %v, %v", took, err)
	}
	took, err = run(func(c *exec.Cmd) {
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	})
	if took > 1300*time.Millisecond || err == nil {
		t.Errorf("process group: %v, %v", took, err)
	}
}

func script(t *testing.T, dir, name, out string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho "+out+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestParentPathDecides(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	script(t, a, "otto-check", "a")
	script(t, b, "otto-check", "b")
	t.Setenv("PATH", a+":/usr/bin:/bin")

	cmd := exec.Command("otto-check")
	cmd.Env = append(os.Environ(), "PATH="+b+":/usr/bin:/bin")
	if out, err := cmd.Output(); strings.TrimSpace(string(out)) != "a" {
		t.Errorf("got %q, %v; the card says the parent's PATH decides", out, err)
	}
	cmd = exec.Command(filepath.Join(b, "otto-check"))
	if out, err := cmd.Output(); strings.TrimSpace(string(out)) != "b" {
		t.Errorf("full path: %q, %v", out, err)
	}
}
