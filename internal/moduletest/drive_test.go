package moduletest

import (
	"github.com/promptctl/primitives/lru"
	"github.com/promptctl/primitives/lruany"
)

// This file drives the whole exported surface. The silence check and the
// goroutine check both need "call everything once and see what the module did",
// and they need the same everything, so the sweep is written once here and
// those two conditions differ only in what they measure around it.
//
// THE RECOVER HARNESS IS GONE. While the bodies were stubs that panicked, every
// call here ran inside a recover() wrapper — without it the silence check would
// have failed on the runtime's own panic trace and the goroutine check would
// never have reached its settle. Every body is real now, so nothing here is
// expected to panic, and the wrapper would only hide it if something did. What
// the silence check measures is output the MODULE produces; with the wrapper
// removed it is a statement about the shipped code rather than about a
// skeleton.

// The arguments a constructor accepts and the ones it rejects. Both are driven:
// the silence check measures the CALL, and a rejecting constructor is as
// capable of printing a complaint as an accepting one is.
const (
	acceptedSize = 8
	rejectedSize = 0
)

// constructed runs a constructor and reports the cache it produced, if it
// produced one. A rejecting constructor returns an error and a nil pointer, so
// "the caches that exist" is a value the sweep iterates rather than a case it
// branches on.
//
// [LAW:dataflow-not-control-flow]
func constructed[T any](construct func() (T, error)) (T, bool) {
	cache, err := construct()
	if err != nil {
		var none T
		return none, false
	}
	return cache, true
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
	c.Add("k", 1)
	c.Get("k")
	c.Contains("k")
	c.Peek("k")
	c.ContainsOrAdd("k", 2)
	c.PeekOrAdd("k", 3)
	c.GetOldest()
	c.Keys()
	c.Values()
	c.Len()
	c.Remove("k")
	c.RemoveOldest()
	c.Resize(acceptedSize + 1)
	c.Purge()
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
	c.Add("k", 1)
	c.Get("k")
	c.Contains("k")
	c.Peek("k")
	c.Keys()
	c.Values()
	c.Len()
	c.Remove("k")
	c.Resize(acceptedSize + 1)
	c.Purge()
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
	c.Add("k", 1)
	c.Get("k")
	c.Contains("k")
	c.Peek("k")
	c.ContainsOrAdd("k", 2)
	c.PeekOrAdd("k", 3)
	c.GetOldest()
	c.Keys()
	c.Values()
	c.Len()
	c.Remove("k")
	c.RemoveOldest()
	c.Resize(acceptedSize + 1)
	c.Purge()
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
	c.Add("k", 1)
	c.Get("k")
	c.Contains("k")
	c.Peek("k")
	c.Keys()
	c.Values()
	c.Len()
	c.Remove("k")
	c.Resize(acceptedSize + 1)
	c.Purge()
}
