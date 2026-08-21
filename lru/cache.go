// Package lru provides fixed-capacity caches keyed and valued by type
// parameters: a least-recently-used cache and a two-queue cache built over it.
// Every type in this package is safe for concurrent use by multiple
// goroutines.
//
// Package lruany is this package's counterpart for callers that predate
// generics; the two carry the same method sets and behave identically, and
// differ only in that lruany's keys and values are interface{}.
package lru

import "github.com/promptctl/primitives/internal/recency"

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
// methods cannot produce. The zero value has a nil store, which is why every
// method on it panics rather than quietly answering as an empty cache.
type Cache[K comparable, V any] struct {
	store *recency.Store[K, V]
}

// New returns a cache holding at most size entries.
func New[K comparable, V any](size int) (*Cache[K, V], error) {
	return NewWithEvict[K, V](size, nil)
}

// NewWithEvict returns a cache holding at most size entries, calling onEvict
// for each entry that leaves it. A nil onEvict is accepted and means nobody is
// watching.
//
// A rejected size yields a nil cache alongside the error, never a pointer to
// something half-built. A caller who checks the error skips cleanly; a caller
// who ignores it crashes on the nil pointer at the first method call, which is
// as loud as this module can be about a mistake it cannot prevent.
func NewWithEvict[K comparable, V any](size int, onEvict func(key K, value V)) (*Cache[K, V], error) {
	store, err := recency.NewStore[K, V](size, onEvict)
	if err != nil {
		return nil, err
	}
	return &Cache[K, V]{store: store}, nil
}

// Add stores value under key and reports whether making room for it displaced
// another entry.
func (c *Cache[K, V]) Add(key K, value V) (evicted bool) {
	return c.store.Add(key, value)
}

// Get returns the value stored under key and marks the entry most recently
// used.
func (c *Cache[K, V]) Get(key K) (value V, ok bool) {
	return c.store.Get(key)
}

// Contains reports whether key is present without disturbing recency.
func (c *Cache[K, V]) Contains(key K) bool {
	return c.store.Contains(key)
}

// Peek returns the value stored under key without disturbing recency.
func (c *Cache[K, V]) Peek(key K) (value V, ok bool) {
	return c.store.Peek(key)
}

// ContainsOrAdd stores value under key only if key is absent, reporting
// whether it was already present and whether the store displaced an entry.
func (c *Cache[K, V]) ContainsOrAdd(key K, value V) (ok, evicted bool) {
	return c.store.ContainsOrAdd(key, value)
}

// PeekOrAdd stores value under key only if key is absent, returning any value
// already held there.
func (c *Cache[K, V]) PeekOrAdd(key K, value V) (previous V, ok, evicted bool) {
	return c.store.PeekOrAdd(key, value)
}

// Remove discards the entry under key and reports whether one was there.
func (c *Cache[K, V]) Remove(key K) (present bool) {
	return c.store.Remove(key)
}

// RemoveOldest discards the least recently used entry and returns it.
func (c *Cache[K, V]) RemoveOldest() (key K, value V, ok bool) {
	panic(unimplemented("Cache.RemoveOldest", "links-licensing-c0ce.18"))
}

// GetOldest returns the least recently used entry without discarding it.
func (c *Cache[K, V]) GetOldest() (key K, value V, ok bool) {
	panic(unimplemented("Cache.GetOldest", "links-licensing-c0ce.18"))
}

// Keys returns the keys the cache holds, oldest first.
func (c *Cache[K, V]) Keys() []K {
	panic(unimplemented("Cache.Keys", "links-licensing-c0ce.18"))
}

// Values returns the values the cache holds, oldest first.
func (c *Cache[K, V]) Values() []V {
	panic(unimplemented("Cache.Values", "links-licensing-c0ce.18"))
}

// Len returns how many entries the cache holds.
func (c *Cache[K, V]) Len() int {
	panic(unimplemented("Cache.Len", "links-licensing-c0ce.18"))
}

// Purge discards every entry.
func (c *Cache[K, V]) Purge() {
	panic(unimplemented("Cache.Purge", "links-licensing-c0ce.18"))
}

// Resize sets the capacity to size and returns how many entries the call
// removed to get there.
func (c *Cache[K, V]) Resize(size int) int {
	panic(unimplemented("Cache.Resize", "links-licensing-c0ce.19"))
}
