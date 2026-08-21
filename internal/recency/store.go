// Package recency holds the store that both public cache packages are built
// from. One implementation serves both: the generic package instantiates it at
// the caller's key and value types, and the interface-typed package
// instantiates it at any.
//
// Nothing here is reachable from outside the module. What is exported is
// exported for the two public packages and for this package's own tests.
package recency

import (
	"errors"
	"sync"
)

// errNonPositiveCapacity is returned by [NewStore] for a capacity that is not
// positive. It is a single package-level value returned by reference, so two
// failures of this condition compare equal under == and a caller holding two
// errors can tell "same condition" from "different condition" without reading
// the text. It stays unexported outside this module, so it never becomes a
// sentinel a caller can name.
var errNonPositiveCapacity = errors.New("cache capacity must be a positive number of entries")

// EvictFunc is called with an entry that is leaving the store.
type EvictFunc[K comparable, V any] func(key K, value V)

// Store holds at most a fixed number of entries, discarding the least recently
// used one to make room. It is safe for concurrent use.
//
// At this stage it is a plain map with no recency ordering and no capacity
// eviction: links-licensing-c0ce.18 layers those on. The capacity is
// nonetheless validated and kept from construction, because rejecting a bad
// capacity is this constructor's job whether or not anything enforces the
// bound yet.
type Store[K comparable, V any] struct {
	mu       sync.Mutex
	capacity int
	onEvict  EvictFunc[K, V]
	entries  map[K]V
}

// NewStore returns a store holding at most capacity entries, calling onEvict
// for each entry that leaves it. A nil onEvict is accepted and means nobody is
// watching.
//
// [LAW:parse-dont-validate] This is the border checkpoint for a cache
// capacity, and *Store is the stamp: no capacity that failed this check can be
// inside one, so nothing downstream re-asks. There is deliberately no
// half-built store to hand back alongside the error — a caller who ignores the
// error gets a nil pointer and crashes at first use, which is louder than an
// object that looks constructed.
func NewStore[K comparable, V any](capacity int, onEvict EvictFunc[K, V]) (*Store[K, V], error) {
	if capacity <= 0 {
		return nil, errNonPositiveCapacity
	}
	return &Store[K, V]{
		capacity: capacity,
		onEvict:  onEvict,
		entries:  make(map[K]V, capacity),
	}, nil
}

// Every method below defers its unlock, without exception.
//
// That is not style. An unhashable key raises a runtime panic from inside the
// map operation, and a method that unlocked only on its success path would
// leave the mutex held — so a caller who recovered from the panic, which Go
// permits, would hold a cache that hangs the next goroutine to touch it.
// Recovering would not recover the cache. Deferring makes "a panic leaves the
// instance usable" true by construction rather than by remembering.

// Add stores value under key. The evicted result is always false at this
// stage; links-licensing-c0ce.18 owns the capacity bound that can make it true.
func (s *Store[K, V]) Add(key K, value V) (evicted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries[key] = value
	return false
}

// Get returns the value stored under key.
func (s *Store[K, V]) Get(key K) (V, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value, ok := s.entries[key]
	return value, ok
}

// Contains reports whether key is present.
func (s *Store[K, V]) Contains(key K) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.entries[key]
	return ok
}

// Peek returns the value stored under key. It is distinct from Get only once
// recency exists to disturb; links-licensing-c0ce.18 is where the two part
// ways.
func (s *Store[K, V]) Peek(key K) (V, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value, ok := s.entries[key]
	return value, ok
}

// ContainsOrAdd stores value under key only if key is absent. It reports
// whether key was already present and whether storing displaced another entry.
func (s *Store[K, V]) ContainsOrAdd(key K, value V) (ok, evicted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, present := s.entries[key]; present {
		return true, false
	}
	s.entries[key] = value
	return false, false
}

// PeekOrAdd stores value under key only if key is absent, returning whatever
// value was already held there.
func (s *Store[K, V]) PeekOrAdd(key K, value V) (previous V, ok, evicted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, present := s.entries[key]; present {
		return existing, true, false
	}
	s.entries[key] = value

	var zero V
	return zero, false, false
}

// Remove discards the entry under key and reports whether one was there.
func (s *Store[K, V]) Remove(key K) (present bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// The lookup and the delete both run every time. Skipping the delete when
	// the key is absent would be a branch that changes nothing — deleting an
	// absent key is already a no-op — and the branch would be one more path a
	// reader has to walk.
	//
	// [LAW:dataflow-not-control-flow]
	_, present = s.entries[key]
	delete(s.entries, key)
	return present
}
