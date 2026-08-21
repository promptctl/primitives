package filelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrLocked reports that a non-blocking attempt found the lock held by
// someone else. Callers compare it by identity as well as with errors.Is,
// so it is a package-level singleton, never wrapped by this package.
var ErrLocked = errors.New("filelock: lock is held")

// ErrTimeout reports that a deadline-bounded attempt ran out of time while
// the lock stayed held. Same identity contract as ErrLocked.
var ErrTimeout = errors.New("filelock: timed out waiting for lock")

// pollInterval is how often a blocking or deadline-bounded acquisition
// re-probes a held lock. The kernel makes each probe cheap (LOCK_NB /
// LOCKFILE_FAIL_IMMEDIATELY returns immediately), so the interval only
// bounds handoff latency, not correctness.
const pollInterval = 10 * time.Millisecond

// Lock is a reusable exclusive handle on one lock file: construct it once
// with [New], then take and release the underlying kernel lock as many
// times as the caller's lifecycle needs. It exists for callers structured
// around a lock object with lock/unlock cycles; one-shot callers, and any
// caller wanting shared holds, retry budgets, or context cancellation,
// should use [Acquire].
//
// The kernel-liveness property is the same as Acquire's: each successful
// take holds an open file description the kernel releases on any process
// death, so a held Lock never outlives its holder.
//
// A Lock's fields are goroutine-safe to observe, but the handle models ONE
// holder: concurrent Lock/TryLock calls on the same handle race for the
// same slot and all but one will see it as held. Use one handle per
// prospective holder (or independent handles on the same path — kernel
// locks conflict per open file description, so two handles in one process
// contend exactly like two processes).
type Lock struct {
	path string

	mu   sync.Mutex
	file *os.File // non-nil exactly while this handle holds the lock
}

// New returns a handle on the lock file at path. It performs no I/O; the
// file is created, if absent, by the first acquisition.
func New(path string) *Lock {
	return &Lock{path: path}
}

// TryLock takes the lock without blocking: nil on success, [ErrLocked] if
// anyone else holds it (or this handle already does), any other error as a
// real failure.
func (l *Lock) TryLock() error {
	return l.acquire(func() error { return ErrLocked })
}

// Lock blocks until the lock is acquired, re-probing every pollInterval.
// It returns [ErrLocked] only for the caller bug of locking a handle that
// already holds; contention against other holders is waited out, not
// reported.
func (l *Lock) Lock() error {
	return l.acquire(nil)
}

// LockWithTimeout keeps trying for at most timeout, then returns
// [ErrTimeout] if the lock stayed held. A non-positive timeout is the
// single immediate attempt, with contention reported as ErrTimeout — the
// deadline expired before the call began.
func (l *Lock) LockWithTimeout(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	return l.acquire(func() error {
		if time.Now().Before(deadline) {
			return nil // keep polling
		}
		return ErrTimeout
	})
}

// acquire runs the shared open → probe → poll loop. onBlocked decides what a
// blocked probe means for this surface: nil keeps polling (Lock), a sentinel
// stops with that verdict (TryLock, LockWithTimeout past its deadline). A
// nil onBlocked polls forever. [LAW:dataflow-not-control-flow] The three
// public surfaces differ only in this value; the operations never vary.
func (l *Lock) acquire(onBlocked func() error) error {
	l.mu.Lock()
	alreadyHeld := l.file != nil
	l.mu.Unlock()
	if alreadyHeld {
		// [LAW:no-silent-failure] Re-locking a held handle is a lifecycle
		// bug (a missed Unlock); report it immediately on every surface
		// rather than deadlocking a blocking caller against itself.
		return ErrLocked
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return fmt.Errorf("ensure lock dir: %w", err)
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open lock file: %w", err)
	}
	for {
		err = tryLockFile(file, true)
		if err == nil {
			l.mu.Lock()
			l.file = file
			l.mu.Unlock()
			return nil
		}
		if !errors.Is(err, errWouldBlock) {
			return joinWithClose(fmt.Errorf("lock %s: %w", l.path, err), file)
		}
		if onBlocked != nil {
			if verdict := onBlocked(); verdict != nil {
				return joinWithClose(verdict, file)
			}
		}
		time.Sleep(pollInterval)
	}
}

// Unlock releases the lock and closes its file description. Unlocking a
// handle that holds nothing is an error — the kernel hold either never
// existed or already died with a previous release, and either way the
// caller's lifecycle bookkeeping is wrong. [LAW:no-silent-failure]
func (l *Lock) Unlock() error {
	l.mu.Lock()
	file := l.file
	l.file = nil
	l.mu.Unlock()
	if file == nil {
		return errors.New("filelock: unlock of an unheld lock")
	}
	var unlockErr error
	if e := unlockFile(file); e != nil {
		unlockErr = fmt.Errorf("release file lock: %w", e)
	}
	var closeErr error
	if e := file.Close(); e != nil {
		closeErr = fmt.Errorf("close file lock fd: %w", e)
	}
	return errors.Join(unlockErr, closeErr)
}
