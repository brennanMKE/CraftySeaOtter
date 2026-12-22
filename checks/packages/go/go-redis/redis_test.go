// Package redis_test checks the guidance for github.com/redis/go-redis/v9 against
// an in-process server.
package redis_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func client(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	m := miniredis.RunT(t)
	c := redis.NewClient(&redis.Options{Addr: m.Addr()})
	t.Cleanup(func() { c.Close() })
	return c, m
}

// A context deadline does not stop a command that waits for the server, unless
// ContextTimeoutEnabled is set.
func TestContextDeadline(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() { // accepts and never answers
		for {
			if _, err := l.Accept(); err != nil {
				return
			}
		}
	}()
	try := func(enabled bool) time.Duration {
		c := redis.NewClient(&redis.Options{Addr: l.Addr().String(), ReadTimeout: time.Second, MaxRetries: -1, ContextTimeoutEnabled: enabled})
		defer c.Close()
		short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		start := time.Now()
		if err := c.Get(short, "k").Err(); err == nil {
			t.Error("no error")
		}
		return time.Since(start)
	}
	if d := try(false); d < 900*time.Millisecond {
		t.Errorf("default: %v; the card says the read timeout decides", d)
	}
	if d := try(true); d > 700*time.Millisecond {
		t.Errorf("enabled: %v", d)
	}
	c := redis.NewClient(&redis.Options{})
	defer c.Close()
	if o := c.Options(); o.ReadTimeout != 5*time.Second || o.MaxRetries != 3 {
		t.Errorf("defaults: %v, %d retries", o.ReadTimeout, o.MaxRetries)
	}
}

// Exec returns the first command's error, and a missing key counts as one.
func TestPipelineError(t *testing.T) {
	c, _ := client(t)
	var missing *redis.StringCmd
	var set *redis.StatusCmd
	_, err := c.Pipelined(ctx, func(p redis.Pipeliner) error {
		missing = p.Get(ctx, "missing")
		set = p.Set(ctx, "k", "v", 0)
		return nil
	})
	if !errors.Is(err, redis.Nil) {
		t.Errorf("Pipelined: %v; the card says redis.Nil", err)
	}
	if set.Err() != nil || c.Get(ctx, "k").Val() != "v" || !errors.Is(missing.Err(), redis.Nil) {
		t.Errorf("set %v, get %v", set.Err(), missing.Err())
	}
}

// A missing hash is an empty map and an empty struct, not redis.Nil.
func TestMissingHash(t *testing.T) {
	c, _ := client(t)
	cmd := c.HGetAll(ctx, "missing")
	if m, err := cmd.Result(); err != nil || len(m) != 0 {
		t.Errorf("%v, %v; the card says empty without an error", m, err)
	}
	var s struct {
		Name string `redis:"name"`
	}
	if err := cmd.Scan(&s); err != nil {
		t.Errorf("Scan: %v", err)
	}
	if err := c.Get(ctx, "missing").Err(); !errors.Is(err, redis.Nil) {
		t.Errorf("Get: %v", err)
	}
}

var unlock = redis.NewScript(`if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) end return 0`)

// A lock that ran out belongs to somebody else by the time Del runs.
func TestLockRelease(t *testing.T) {
	c, m := client(t)
	take := func(owner string) bool { return c.SetNX(ctx, "lock", owner, time.Minute).Val() }
	if !take("a") {
		t.Fatal("a got no lock")
	}
	m.FastForward(2 * time.Minute)
	if !take("b") {
		t.Fatal("b got no lock")
	}
	if n := unlock.Run(ctx, c, []string{"lock"}, "a").Val(); n != int64(0) || c.Get(ctx, "lock").Val() != "b" {
		t.Errorf("the script released b's lock: %v", n)
	}
	if c.Del(ctx, "lock").Val() != 1 {
		t.Error("the card says Del removes b's lock")
	}
}

// A plain number is nanoseconds and is raised to the smallest expiry.
func TestExpiryUnit(t *testing.T) {
	c, _ := client(t)
	c.Set(ctx, "k", "v", 60)
	if d := c.PTTL(ctx, "k").Val(); d > time.Millisecond {
		t.Errorf("ttl %v; the card says at most a millisecond", d)
	}
}
