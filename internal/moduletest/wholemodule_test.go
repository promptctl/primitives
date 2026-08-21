package moduletest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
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

// The independence check that was written here and skipped is now
// TestW2IndependenceIncludingCallbacks. It could not run until evictions were
// real, and re-running the narrow version would have run the narrow version
// forever: independence over contents, counts and orderings, with the callback
// leg — the one a shared package-level anything shows up in most plainly —
// still never exercised. Widening it was the point, so the widened one is the
// one that exists.
