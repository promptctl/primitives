package moduletest

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/promptctl/primitives/lru"
)

// silenceChildEnv marks the child process S9 spawns. Seeing it set, the test
// binary drives the surface and exits before the testing framework can print
// its own "PASS" — which would otherwise be the only bytes on stdout and would
// make the condition unmeasurable.
const silenceChildEnv = "PRIMITIVES_MODULETEST_SILENCE_CHILD"

// TestMain is where "this process is the S9 child" is decided. It is the one
// honest place for that decision: the child is a different program with a
// different job, not a mode of the test suite, and the process entry point is
// where a different program begins.
//
// [LAW:effects-at-boundaries]
func TestMain(m *testing.M) {
	if os.Getenv(silenceChildEnv) == "1" {
		driveEverySurface()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestS9Silence asserts the module writes nothing and creates nothing. It is
// the check that catches the debug print added at two in the morning while
// chasing an eviction order, which does not feel like a surface and is one.
func TestS9Silence(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locating the test binary: %v", err)
	}

	dir := t.TempDir()
	cmd := exec.Command(exe)
	cmd.Dir = dir
	// A minimal environment, not the inherited one: an inherited GOCOVERDIR or
	// a debug knob would have the child write files this condition would then
	// blame on the module.
	cmd.Env = []string{
		silenceChildEnv + "=1",
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("driver process failed: %v\nstdout: %q\nstderr: %q", err, stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("module wrote %d bytes to stdout: %q", stdout.Len(), stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("module wrote %d bytes to stderr: %q", stderr.Len(), stderr.String())
	}

	created, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading the driver's working directory: %v", err)
	}
	for _, entry := range created {
		t.Errorf("module created %s in a fresh working directory", filepath.Join(dir, entry.Name()))
	}
}

// TestS10NoGoroutineLeak asserts nothing this module starts outlives the call
// that started it — the check a caller runs against a package it cannot see
// inside.
//
// [LAW:no-ambient-temporal-coupling] The settle is a poll to a deadline, not a
// fixed sleep. A fixed sleep is a bet in both directions: too short and a
// correct module fails while a goroutine is still winding down, too long and
// every run pays for it. Polling passes the moment the count comes back and
// fails only when it genuinely never does.
func TestS10NoGoroutineLeak(t *testing.T) {
	before := runtime.NumGoroutine()
	driveEverySurface()

	deadline := time.Now().Add(2 * time.Second)
	for {
		after := runtime.NumGoroutine()
		if after <= before {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("goroutine count %d before the sweep, %d after a 2s settle: something outlived its call", before, after)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestS11Independence asserts that two separately constructed caches do not
// disturb each other. It is the observable half of "this module holds no
// package-level mutable state": such state is invisible until it reaches a
// caller, and when it does, it arrives as exactly this — one cache's contents,
// counts or ordering moving because of what happened to another.
//
// It cannot run here and it must exist here. Against panicking stubs there are
// no evictions to interleave, and the recover harness that makes S9 and S10
// meaningful would make this one pass while measuring nothing — which is worse
// than not running it, because a shared package-level map would ship green.
func TestS11Independence(t *testing.T) {
	t.Skip("links-licensing-c0ce.22 un-skips this: it needs real evictions, which do not exist until the bodies do")
	// TODO(links-licensing-c0ce.22): add the eviction-callback leg

	const capacity = 3
	const overflow = 6

	first, err := lru.New[string, int](capacity)
	if err != nil {
		t.Fatalf("constructing the first cache: %v", err)
	}
	second, err := lru.New[string, int](capacity)
	if err != nil {
		t.Fatalf("constructing the second cache: %v", err)
	}

	// Interleaved writes, each cache overflowing its capacity twice over.
	for i := range overflow {
		first.Add(fmt.Sprintf("first-%d", i), i)
		second.Add(fmt.Sprintf("second-%d", i), i*10)
	}

	assertHolds := func(label string, cache *lru.Cache[string, int], prefix string, from int) {
		t.Helper()
		if got := cache.Len(); got != capacity {
			t.Errorf("%s holds %d entries, want %d", label, got, capacity)
		}
		keys := cache.Keys()
		if len(keys) != capacity {
			t.Fatalf("%s reports %d keys, want %d", label, len(keys), capacity)
		}
		for offset, key := range keys {
			want := fmt.Sprintf("%s-%d", prefix, from+offset)
			if key != want {
				t.Errorf("%s key %d is %q, want %q (oldest first)", label, offset, key, want)
			}
		}
	}

	assertHolds("first", first, "first", overflow-capacity)
	assertHolds("second", second, "second", overflow-capacity)

	// Neither cache can see the other's keys.
	for i := range overflow {
		if _, ok := first.Get(fmt.Sprintf("second-%d", i)); ok {
			t.Errorf("first cache returned a key only ever written to the second")
		}
		if _, ok := second.Get(fmt.Sprintf("first-%d", i)); ok {
			t.Errorf("second cache returned a key only ever written to the first")
		}
	}

	// A read that reorders one cache leaves the other's order alone.
	oldestOfSecond := fmt.Sprintf("second-%d", overflow-capacity)
	if _, ok := second.Get(oldestOfSecond); !ok {
		t.Fatalf("second cache lost %q", oldestOfSecond)
	}
	assertHolds("first", first, "first", overflow-capacity)

	// Purging one empties only that one.
	first.Purge()
	if got := first.Len(); got != 0 {
		t.Errorf("purged cache holds %d entries, want 0", got)
	}
	if got := second.Len(); got != capacity {
		t.Errorf("purging the first cache changed the second to %d entries, want %d", got, capacity)
	}
}
