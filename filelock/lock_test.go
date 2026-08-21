package filelock

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// TestLock_TryLockContentionIsTheSentinelByIdentity pins the handle's
// non-blocking contract: a second handle's TryLock against a live holder
// returns ErrLocked as the very value — callers compare it with == as well
// as errors.Is — and acquires once the holder releases.
func TestLock_TryLockContentionIsTheSentinelByIdentity(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.lock")
	holder := New(path)
	if err := holder.TryLock(); err != nil {
		t.Fatalf("first TryLock on a free lock: %v", err)
	}

	rival := New(path)
	err := rival.TryLock()
	if err != ErrLocked {
		t.Fatalf("rival TryLock = %v; want ErrLocked by identity", err)
	}

	if err := holder.Unlock(); err != nil {
		t.Fatalf("holder Unlock: %v", err)
	}
	if err := rival.TryLock(); err != nil {
		t.Fatalf("rival TryLock after release: %v", err)
	}
	if err := rival.Unlock(); err != nil {
		t.Fatalf("rival Unlock: %v", err)
	}
}

// TestLock_LockWithTimeoutExpiryIsErrTimeout pins the deadline surface: a
// bounded wait against a live holder ends in ErrTimeout (identity and
// errors.Is), a zero timeout reports contention immediately, and a free
// lock is taken well inside any budget.
func TestLock_LockWithTimeoutExpiryIsErrTimeout(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.lock")
	holder := New(path)
	if err := holder.TryLock(); err != nil {
		t.Fatalf("holder TryLock: %v", err)
	}
	defer func() {
		if err := holder.Unlock(); err != nil {
			t.Errorf("holder Unlock: %v", err)
		}
	}()

	rival := New(path)
	start := time.Now()
	err := rival.LockWithTimeout(80 * time.Millisecond)
	if err != ErrTimeout || !errors.Is(err, ErrTimeout) {
		t.Fatalf("bounded wait against holder = %v; want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed < 80*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("bounded wait lasted %v; want ~the 80ms budget", elapsed)
	}

	if err := rival.LockWithTimeout(0); err != ErrTimeout {
		t.Fatalf("zero-timeout attempt against holder = %v; want immediate ErrTimeout", err)
	}

	free := New(filepath.Join(t.TempDir(), "free.lock"))
	if err := free.LockWithTimeout(25 * time.Millisecond); err != nil {
		t.Fatalf("bounded take of a free lock: %v", err)
	}
	if err := free.Unlock(); err != nil {
		t.Fatalf("free Unlock: %v", err)
	}
}

// TestLock_LockBlocksUntilHandoff pins the unbounded surface: Lock waits out
// a live holder and acquires when the holder releases, rather than erroring.
func TestLock_LockBlocksUntilHandoff(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.lock")
	holder := New(path)
	if err := holder.TryLock(); err != nil {
		t.Fatalf("holder TryLock: %v", err)
	}
	release := time.AfterFunc(60*time.Millisecond, func() {
		if err := holder.Unlock(); err != nil {
			t.Errorf("holder Unlock: %v", err)
		}
	})
	defer release.Stop()

	waiter := New(path)
	if err := waiter.Lock(); err != nil {
		t.Fatalf("Lock across a handoff: %v", err)
	}
	if err := waiter.Unlock(); err != nil {
		t.Fatalf("waiter Unlock: %v", err)
	}
}

// TestLock_HandleIsReusableAcrossCycles pins the lifecycle callers lean on:
// one handle takes and releases the same lock repeatedly (a manifest updater
// locking around every update), and each release genuinely frees the kernel
// lock for other handles.
func TestLock_HandleIsReusableAcrossCycles(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.lock")
	handle := New(path)
	observer := New(path)
	for cycle := 0; cycle < 3; cycle++ {
		if err := handle.LockWithTimeout(100 * time.Millisecond); err != nil {
			t.Fatalf("cycle %d take: %v", cycle, err)
		}
		if err := observer.TryLock(); err != ErrLocked {
			t.Fatalf("cycle %d: observer saw %v while handle held; want ErrLocked", cycle, err)
		}
		if err := handle.Unlock(); err != nil {
			t.Fatalf("cycle %d release: %v", cycle, err)
		}
	}
	if err := observer.TryLock(); err != nil {
		t.Fatalf("observer take after final release: %v", err)
	}
	if err := observer.Unlock(); err != nil {
		t.Fatalf("observer Unlock: %v", err)
	}
}

// TestLock_LifecycleBugsAreLoud pins the two misuse arms: re-locking a
// handle that already holds reports ErrLocked immediately on every surface
// (never a self-deadlock), and unlocking an unheld handle is an error, not a
// silent no-op.
func TestLock_LifecycleBugsAreLoud(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.lock")
	handle := New(path)
	if err := handle.TryLock(); err != nil {
		t.Fatalf("TryLock: %v", err)
	}
	if err := handle.TryLock(); err != ErrLocked {
		t.Fatalf("self re-TryLock = %v; want ErrLocked", err)
	}
	if err := handle.Lock(); err != ErrLocked {
		t.Fatalf("self re-Lock = %v; want immediate ErrLocked, not a self-deadlock", err)
	}
	if err := handle.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if err := handle.Unlock(); err == nil {
		t.Fatal("second Unlock reported success on an unheld handle")
	}
}

// TestLock_SharesTheKernelLockWithAcquire pins that the two surfaces guard
// one lock: a handle's hold blocks an Acquire probe, and an Acquire hold
// blocks a handle — which is what lets one process coordinate through
// Acquire while another coordinates through a handle on the same file.
func TestLock_SharesTheKernelLockWithAcquire(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.lock")

	handle := New(path)
	if err := handle.TryLock(); err != nil {
		t.Fatalf("handle TryLock: %v", err)
	}
	_, acquired, err := Acquire(context.Background(), path, true, 1, 0)
	if err != nil || acquired {
		t.Fatalf("Acquire against a handle hold: acquired=%v err=%v; want clean contention", acquired, err)
	}
	if err := handle.Unlock(); err != nil {
		t.Fatalf("handle Unlock: %v", err)
	}

	release, acquired, err := Acquire(context.Background(), path, true, 1, 0)
	if err != nil || !acquired {
		t.Fatalf("Acquire after handle release: acquired=%v err=%v", acquired, err)
	}
	if err := handle.TryLock(); err != ErrLocked {
		t.Fatalf("handle TryLock against an Acquire hold = %v; want ErrLocked", err)
	}
	if err := release(); err != nil {
		t.Fatalf("release Acquire hold: %v", err)
	}
	if err := handle.TryLock(); err != nil {
		t.Fatalf("handle TryLock after Acquire release: %v", err)
	}
	if err := handle.Unlock(); err != nil {
		t.Fatalf("handle Unlock: %v", err)
	}
}
