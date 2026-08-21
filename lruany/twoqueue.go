package lruany

import "github.com/promptctl/primitives/internal/twoqueue"

// Sizing defaults for [New2Q], expressed as fractions of the cache's capacity.
// [New2QParams] takes the same two quantities as arguments.
const (
	// Default2QRecentRatio is the share of capacity held for entries seen
	// exactly once.
	Default2QRecentRatio = 0.25
	// Default2QGhostEntries is the share of capacity held for the keys of
	// entries that have left, expressed against capacity rather than against
	// the recent share.
	Default2QGhostEntries = 0.50
)

// TwoQueueCache is a fixed-capacity cache that separates entries seen once
// from entries seen again, so that a burst of keys touched a single time
// cannot displace the entries a caller keeps coming back to. The zero value is
// not usable; construct one with [New2Q] or [New2QParams].
//
// Unlike [Cache], this type reports nothing back to the caller when an entry
// leaves: [TwoQueueCache.Add] returns nothing, there is no constructor taking
// an eviction callback, and [TwoQueueCache.Remove] returns nothing. The
// eviction is still observable — [TwoQueueCache.Len], [TwoQueueCache.Contains],
// [TwoQueueCache.Keys] and [TwoQueueCache.Values] all report the state after
// it — what is absent is the notification, not the effect.
type TwoQueueCache struct {
	cache *twoqueue.Cache[any, any]
}

// New2Q returns a two-queue cache holding at most size entries, divided by
// [Default2QRecentRatio] and [Default2QGhostEntries].
//
// It is [New2QParams] handed those two constants, and is written as that call
// rather than as its own copy of the checks: two copies of a validation rule
// are two rules that will eventually disagree.
func New2Q(size int) (*TwoQueueCache, error) {
	return New2QParams(size, Default2QRecentRatio, Default2QGhostEntries)
}

// New2QParams returns a two-queue cache holding at most size entries, with the
// share of capacity held for once-seen entries and the share held for the keys
// of departed entries given explicitly.
//
// Size must be at least two: a capacity of one entry is a cache the
// least-recently-used policy can express and this one cannot. A rejected
// argument yields a nil cache alongside the error.
func New2QParams(size int, recentRatio, ghostRatio float64) (*TwoQueueCache, error) {
	params, err := twoqueue.ParseParams(size, recentRatio, ghostRatio)
	if err != nil {
		return nil, err
	}
	return &TwoQueueCache{cache: twoqueue.NewCache[any, any](params)}, nil
}

// Add stores value under key.
func (c *TwoQueueCache) Add(key, value any) {
	c.cache.Add(key, value)
}

// Get returns the value stored under key and marks the entry most recently
// used.
func (c *TwoQueueCache) Get(key any) (value any, ok bool) {
	return c.cache.Get(key)
}

// Contains reports whether key is present without disturbing recency.
func (c *TwoQueueCache) Contains(key any) bool {
	return c.cache.Contains(key)
}

// Peek returns the value stored under key without disturbing recency.
func (c *TwoQueueCache) Peek(key any) (value any, ok bool) {
	return c.cache.Peek(key)
}

// Remove discards the entry under key.
func (c *TwoQueueCache) Remove(key any) {
	c.cache.Remove(key)
}

// Keys returns the keys the cache holds, oldest first.
func (c *TwoQueueCache) Keys() []any {
	return c.cache.Keys()
}

// Values returns the values the cache holds, oldest first.
func (c *TwoQueueCache) Values() []any {
	return c.cache.Values()
}

// Len returns how many entries the cache holds.
func (c *TwoQueueCache) Len() int {
	return c.cache.Len()
}

// Purge discards every entry.
func (c *TwoQueueCache) Purge() {
	c.cache.Purge()
}

// Resize sets the capacity to size and returns how many entries the call
// removed to get there.
func (c *TwoQueueCache) Resize(size int) int {
	return c.cache.Resize(size)
}
