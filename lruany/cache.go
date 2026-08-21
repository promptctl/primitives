// Package lruany provides fixed-capacity caches keyed and valued by any:
// a least-recently-used cache and a two-queue cache built over it. Every type
// in this package is safe for concurrent use by multiple goroutines.
//
// This package exists for callers that predate type parameters. Package lru is
// its counterpart: same method sets, same behaviour, keys and values given as
// type parameters instead of interfaces. New code should prefer lru, which
// catches at compile time the type confusions this package can only discover
// at run time.
package lruany

// DefaultEvictedBufferSize is exported as part of this package's surface for
// callers that reference it. Nothing in this implementation reads it: no
// behaviour here is buffered, batched or otherwise sized by it, and it is not
// a tuning knob that happens to be at its default. It is a constant with a
// value and no consequence.
const DefaultEvictedBufferSize = 16

// Cache is a fixed-capacity cache that discards its least recently used entry
// to make room for a new one. The zero value is not usable; construct one with
// [New] or [NewWithEvict].
//
// [LAW:types-are-the-program] The struct carries no exported fields, so a
// caller cannot reach past the method set and put the cache into a state the
// methods cannot produce. Keys and values are unconstrained, so — unlike
// package lru — a key whose dynamic type is not comparable is a run-time
// panic rather than a compile error; that is the price of the interface
// surface, not a defect in it.
type Cache struct{}

// New returns a cache holding at most size entries.
func New(size int) (*Cache, error) {
	panic(unimplemented("New", "links-licensing-c0ce.17"))
}

// NewWithEvict returns a cache holding at most size entries, calling onEvict
// for each entry that leaves it.
func NewWithEvict(size int, onEvict func(key, value any)) (*Cache, error) {
	panic(unimplemented("NewWithEvict", "links-licensing-c0ce.17"))
}

// Add stores value under key and reports whether making room for it displaced
// another entry.
func (c *Cache) Add(key, value any) (evicted bool) {
	panic(unimplemented("Cache.Add", "links-licensing-c0ce.17"))
}

// Get returns the value stored under key and marks the entry most recently
// used.
func (c *Cache) Get(key any) (value any, ok bool) {
	panic(unimplemented("Cache.Get", "links-licensing-c0ce.17"))
}

// Contains reports whether key is present without disturbing recency.
func (c *Cache) Contains(key any) bool {
	panic(unimplemented("Cache.Contains", "links-licensing-c0ce.17"))
}

// Peek returns the value stored under key without disturbing recency.
func (c *Cache) Peek(key any) (value any, ok bool) {
	panic(unimplemented("Cache.Peek", "links-licensing-c0ce.17"))
}

// ContainsOrAdd stores value under key only if key is absent, reporting
// whether it was already present and whether the store displaced an entry.
func (c *Cache) ContainsOrAdd(key, value any) (ok, evicted bool) {
	panic(unimplemented("Cache.ContainsOrAdd", "links-licensing-c0ce.17"))
}

// PeekOrAdd stores value under key only if key is absent, returning any value
// already held there.
func (c *Cache) PeekOrAdd(key, value any) (previous any, ok, evicted bool) {
	panic(unimplemented("Cache.PeekOrAdd", "links-licensing-c0ce.17"))
}

// Remove discards the entry under key and reports whether one was there.
func (c *Cache) Remove(key any) (present bool) {
	panic(unimplemented("Cache.Remove", "links-licensing-c0ce.17"))
}

// RemoveOldest discards the least recently used entry and returns it.
func (c *Cache) RemoveOldest() (key, value any, ok bool) {
	panic(unimplemented("Cache.RemoveOldest", "links-licensing-c0ce.18"))
}

// GetOldest returns the least recently used entry without discarding it.
func (c *Cache) GetOldest() (key, value any, ok bool) {
	panic(unimplemented("Cache.GetOldest", "links-licensing-c0ce.18"))
}

// Keys returns the keys the cache holds, oldest first.
func (c *Cache) Keys() []any {
	panic(unimplemented("Cache.Keys", "links-licensing-c0ce.18"))
}

// Values returns the values the cache holds, oldest first.
func (c *Cache) Values() []any {
	panic(unimplemented("Cache.Values", "links-licensing-c0ce.18"))
}

// Len returns how many entries the cache holds.
func (c *Cache) Len() int {
	panic(unimplemented("Cache.Len", "links-licensing-c0ce.18"))
}

// Purge discards every entry.
func (c *Cache) Purge() {
	panic(unimplemented("Cache.Purge", "links-licensing-c0ce.18"))
}

// Resize sets the capacity to size and returns how many entries the call
// removed to get there.
func (c *Cache) Resize(size int) int {
	panic(unimplemented("Cache.Resize", "links-licensing-c0ce.19"))
}
