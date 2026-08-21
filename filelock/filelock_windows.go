//go:build windows

package filelock

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// Windows implementation of the lock primitive. LockFileEx / UnlockFileEx
// are the Win32 analogues of POSIX flock(2): shared and exclusive byte-range
// locks enforced by the kernel across processes. We lock the entire address
// space (low=0xFFFFFFFF, high=0xFFFFFFFF) on the lock file so the semantics
// match flock's whole-file model.
//
// LOCKFILE_FAIL_IMMEDIATELY makes contention observable instead of latent —
// the call returns ERROR_LOCK_VIOLATION rather than blocking, matching the
// LOCK_NB shape the platform-neutral acquisition loop expects.
//
// The two procs are bound from kernel32 directly and the flag and errno
// constants declared with their documented Win32 values, rather than
// imported from golang.org/x/sys/windows, keeping this module free of
// dependencies outside the standard library — the std syscall package binds
// neither the procs nor the constants.
//
// [LAW:locality-or-seam] Lives behind the same tryLockFile / unlockFile seam
// as the POSIX implementation; no callsite branches on platform.

const (
	lockfileBytesLockLow  uint32 = 0xFFFFFFFF
	lockfileBytesLockHigh uint32 = 0xFFFFFFFF

	lockfileFailImmediately uint32 = 0x00000001
	lockfileExclusiveLock   uint32 = 0x00000002

	errorLockViolation syscall.Errno = 33
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx = kernel32.NewProc("LockFileEx")
	procUnlockFile = kernel32.NewProc("UnlockFileEx")
)

func lockFileEx(h syscall.Handle, flags uint32, ol *syscall.Overlapped) error {
	// BOOL LockFileEx(HANDLE, DWORD flags, DWORD reserved, DWORD nBytesLow,
	// DWORD nBytesHigh, LPOVERLAPPED): zero return means failure, with the
	// cause in GetLastError (carried by Call's errno return).
	ret, _, err := procLockFileEx.Call(
		uintptr(h),
		uintptr(flags),
		0,
		uintptr(lockfileBytesLockLow),
		uintptr(lockfileBytesLockHigh),
		uintptr(unsafe.Pointer(ol)),
	)
	if ret == 0 {
		return err
	}
	return nil
}

func unlockFileEx(h syscall.Handle, ol *syscall.Overlapped) error {
	// BOOL UnlockFileEx(HANDLE, DWORD reserved, DWORD nBytesLow,
	// DWORD nBytesHigh, LPOVERLAPPED): same failure convention.
	ret, _, err := procUnlockFile.Call(
		uintptr(h),
		0,
		uintptr(lockfileBytesLockLow),
		uintptr(lockfileBytesLockHigh),
		uintptr(unsafe.Pointer(ol)),
	)
	if ret == 0 {
		return err
	}
	return nil
}

func tryLockFile(file *os.File, exclusive bool) error {
	flags := lockfileFailImmediately
	if exclusive {
		flags |= lockfileExclusiveLock
	}
	err := lockFileEx(syscall.Handle(file.Fd()), flags, new(syscall.Overlapped))
	if errors.Is(err, errorLockViolation) {
		return errWouldBlock
	}
	// LOCKFILE_FAIL_IMMEDIATELY makes LockFileEx synchronous: it either
	// acquires the byte range immediately or returns ERROR_LOCK_VIOLATION.
	// ERROR_IO_PENDING would only be possible without FAIL_IMMEDIATELY (the
	// kernel queued an async lock backed by this Overlapped, which the caller
	// must then wait/cancel). Surfacing it as a real error here keeps the
	// invariant honest — a pending lock must never be silently abandoned.
	return err
}

func unlockFile(file *os.File) error {
	return unlockFileEx(syscall.Handle(file.Fd()), new(syscall.Overlapped))
}
