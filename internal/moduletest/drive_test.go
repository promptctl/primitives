package moduletest

import (
	"github.com/promptctl/primitives/lru"
	"github.com/promptctl/primitives/lruany"
)

// This file drives the whole exported surface. S9 and S10 both need "call
// everything once and see what the module did", and they need the same
// everything, so the sweep is written once here and those two conditions
// differ only in what they measure around it.

// The arguments a constructor accepts and the ones it rejects. Both are driven:
// S9 measures the *call*, and a rejecting constructor is as capable of printing
// a complaint as an accepting one is.
const (
	acceptedSize = 8
	rejectedSize = 0
)

// recovered runs fn and discards a panic escaping it.
//
// [LAW:no-silent-failure] exception: at this ticket every body in the module is
// a stub that panics, and an unrecovered panic writes a runtime trace to stderr
// and kills the process — so S9 would fail by construction and S10 would never
// reach its settle. What S9 measures is output the MODULE produces, never a
// trace the runtime prints on the way out. links-licensing-c0ce.22 re-runs both
// conditions with this harness removed, which is where they become statements
// about shipped code rather than about the skeleton.
func recovered(fn func()) {
	defer func() { _ = recover() }()
	fn()
}

// constructed runs a constructor under the recover harness and reports the
// cache it produced, if it produced one. A stub panics and a rejecting
// constructor returns an error; in both cases there is no cache, and "the
// caches that exist" is then a value the sweep iterates rather than a case it
// branches on.
//
// [LAW:dataflow-not-control-flow]
func constructed[T any](construct func() (T, error)) (T, bool) {
	var cache T
	produced := false
	recovered(func() {
		made, err := construct()
		if err == nil {
			cache, produced = made, true
		}
	})
	return cache, produced
}

// driveEverySurface calls every constructor in both versions with accepted and
// with rejected arguments, and every method on each cache that construction
// produced. Nothing here asserts: the callers measure.
func driveEverySurface() {
	driveGenericLRU()
	driveGenericTwoQueue()
	driveAnyLRU()
	driveAnyTwoQueue()
}

func driveGenericLRU() {
	_, _ = constructed(func() (*lru.Cache[string, int], error) { return lru.New[string, int](rejectedSize) })
	_, _ = constructed(func() (*lru.Cache[string, int], error) {
		return lru.NewWithEvict[string, int](rejectedSize, func(string, int) {})
	})
	_, _ = constructed(func() (*lru.Cache[string, int], error) {
		return lru.NewWithEvict[string, int](acceptedSize, func(string, int) {})
	})

	c, ok := constructed(func() (*lru.Cache[string, int], error) { return lru.New[string, int](acceptedSize) })
	if !ok {
		return
	}
	recovered(func() { c.Add("k", 1) })
	recovered(func() { c.Get("k") })
	recovered(func() { c.Contains("k") })
	recovered(func() { c.Peek("k") })
	recovered(func() { c.ContainsOrAdd("k", 2) })
	recovered(func() { c.PeekOrAdd("k", 3) })
	recovered(func() { c.GetOldest() })
	recovered(func() { c.Keys() })
	recovered(func() { c.Values() })
	recovered(func() { c.Len() })
	recovered(func() { c.Remove("k") })
	recovered(func() { c.RemoveOldest() })
	recovered(func() { c.Resize(acceptedSize + 1) })
	recovered(func() { c.Purge() })
}

func driveGenericTwoQueue() {
	_, _ = constructed(func() (*lru.TwoQueueCache[string, int], error) {
		return lru.New2Q[string, int](rejectedSize)
	})
	_, _ = constructed(func() (*lru.TwoQueueCache[string, int], error) {
		return lru.New2QParams[string, int](rejectedSize, lru.Default2QRecentRatio, lru.Default2QGhostEntries)
	})
	_, _ = constructed(func() (*lru.TwoQueueCache[string, int], error) {
		return lru.New2QParams[string, int](acceptedSize, lru.Default2QRecentRatio, lru.Default2QGhostEntries)
	})

	c, ok := constructed(func() (*lru.TwoQueueCache[string, int], error) {
		return lru.New2Q[string, int](acceptedSize)
	})
	if !ok {
		return
	}
	recovered(func() { c.Add("k", 1) })
	recovered(func() { c.Get("k") })
	recovered(func() { c.Contains("k") })
	recovered(func() { c.Peek("k") })
	recovered(func() { c.Keys() })
	recovered(func() { c.Values() })
	recovered(func() { c.Len() })
	recovered(func() { c.Remove("k") })
	recovered(func() { c.Resize(acceptedSize + 1) })
	recovered(func() { c.Purge() })
}

func driveAnyLRU() {
	_, _ = constructed(func() (*lruany.Cache, error) { return lruany.New(rejectedSize) })
	_, _ = constructed(func() (*lruany.Cache, error) {
		return lruany.NewWithEvict(rejectedSize, func(_, _ any) {})
	})
	_, _ = constructed(func() (*lruany.Cache, error) {
		return lruany.NewWithEvict(acceptedSize, func(_, _ any) {})
	})

	c, ok := constructed(func() (*lruany.Cache, error) { return lruany.New(acceptedSize) })
	if !ok {
		return
	}
	recovered(func() { c.Add("k", 1) })
	recovered(func() { c.Get("k") })
	recovered(func() { c.Contains("k") })
	recovered(func() { c.Peek("k") })
	recovered(func() { c.ContainsOrAdd("k", 2) })
	recovered(func() { c.PeekOrAdd("k", 3) })
	recovered(func() { c.GetOldest() })
	recovered(func() { c.Keys() })
	recovered(func() { c.Values() })
	recovered(func() { c.Len() })
	recovered(func() { c.Remove("k") })
	recovered(func() { c.RemoveOldest() })
	recovered(func() { c.Resize(acceptedSize + 1) })
	recovered(func() { c.Purge() })
}

func driveAnyTwoQueue() {
	_, _ = constructed(func() (*lruany.TwoQueueCache, error) { return lruany.New2Q(rejectedSize) })
	_, _ = constructed(func() (*lruany.TwoQueueCache, error) {
		return lruany.New2QParams(rejectedSize, lruany.Default2QRecentRatio, lruany.Default2QGhostEntries)
	})
	_, _ = constructed(func() (*lruany.TwoQueueCache, error) {
		return lruany.New2QParams(acceptedSize, lruany.Default2QRecentRatio, lruany.Default2QGhostEntries)
	})

	c, ok := constructed(func() (*lruany.TwoQueueCache, error) { return lruany.New2Q(acceptedSize) })
	if !ok {
		return
	}
	recovered(func() { c.Add("k", 1) })
	recovered(func() { c.Get("k") })
	recovered(func() { c.Contains("k") })
	recovered(func() { c.Peek("k") })
	recovered(func() { c.Keys() })
	recovered(func() { c.Values() })
	recovered(func() { c.Len() })
	recovered(func() { c.Remove("k") })
	recovered(func() { c.Resize(acceptedSize + 1) })
	recovered(func() { c.Purge() })
}
