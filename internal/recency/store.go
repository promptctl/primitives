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

// Store holds at most a fixed number of entries and discards the least
// recently used one to make room. It is safe for concurrent use.
//
// The map answers "is this key here" and "how many entries are there"; the
// order answers "which one goes next". Neither duplicates the other, and every
// operation that changes one changes both — an entry present in one and absent
// from the other is the bug this arrangement has to avoid, so insertion and
// removal are funnelled through single helpers rather than written out at each
// call site.
//
// [LAW:one-source-of-truth]
type Store[K comparable, V any] struct {
	mu       sync.Mutex
	capacity int
	onEvict  EvictFunc[K, V]
	entries  map[K]*entry[K, V]
	order    order[K, V]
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
	store := &Store[K, V]{
		capacity: capacity,
		onEvict:  onEvict,
		entries:  make(map[K]*entry[K, V], capacity),
	}
	store.order.reset()
	return store, nil
}

// Every method below defers its unlock, without exception.
//
// That is not style. An unhashable key raises a runtime panic from inside the
// map operation, and a method that unlocked only on its success path would
// leave the mutex held — so a caller who recovered from the panic, which Go
// permits, would hold a cache that hangs the next goroutine to touch it.
// Recovering would not recover the cache. Deferring makes "a panic leaves the
// instance usable" true by construction rather than by remembering.
//
// The helpers whose names end in Locked assume the caller already holds the
// mutex. The requirement is in the name rather than in a comment above each one
// because it has to be visible at the call site, where getting it wrong
// deadlocks the instance.
//
// [LAW:no-ambient-temporal-coupling]

// Add stores value under key and reports whether making room for it removed
// another entry.
//
// Storing over a key that is already there replaces the value and refreshes the
// entry's position, and removes nothing — so the result reports that an entry
// LEFT, never that one was overwritten.
func (s *Store[K, V]) Add(key K, value V) (evicted bool) {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	// This lookup is also where an unhashable key raises its panic, before
	// anything has been changed. The instance is left exactly as it was.
	if existing, present := s.entries[key]; present {
		existing.value = value
		s.order.touch(existing)
		return false
	}
	return s.insertLocked(key, value, &departed)
}

// Get returns the value stored under key and makes the entry the most recently
// used one.
func (s *Store[K, V]) Get(key K) (V, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	found, present := s.entries[key]
	if !present {
		var zero V
		return zero, false
	}
	s.order.touch(found)
	return found.value, true
}

// Contains reports whether key is present, leaving the recency order untouched.
func (s *Store[K, V]) Contains(key K) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, present := s.entries[key]
	return present
}

// Peek returns the value stored under key, leaving the recency order untouched.
func (s *Store[K, V]) Peek(key K) (V, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	found, present := s.entries[key]
	if !present {
		var zero V
		return zero, false
	}
	return found.value, true
}

// ContainsOrAdd stores value under key only if key is absent. It reports
// whether key was already present and whether storing removed another entry.
//
// On a key that is already there this changes NOTHING: the value passed in is
// discarded and the entry's position is not refreshed. That is what separates
// it from Add, and it is the difference a caller is reaching for by calling
// this instead.
func (s *Store[K, V]) ContainsOrAdd(key K, value V) (ok, evicted bool) {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, present := s.entries[key]; present {
		return true, false
	}
	return false, s.insertLocked(key, value, &departed)
}

// PeekOrAdd stores value under key only if key is absent, returning whatever
// value was already held there. It is ContainsOrAdd with the existing value
// handed back, and it disturbs a present entry exactly as little.
func (s *Store[K, V]) PeekOrAdd(key K, value V) (previous V, ok, evicted bool) {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, present := s.entries[key]; present {
		return existing.value, true, false
	}

	var zero V
	return zero, false, s.insertLocked(key, value, &departed)
}

// Remove discards the entry under key and reports whether one was there.
func (s *Store[K, V]) Remove(key K) (present bool) {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	found, present := s.entries[key]
	if !present {
		return false
	}
	s.dropLocked(found, &departed)
	return true
}

// RemoveOldest discards the entry that Add would displace next and returns it.
func (s *Store[K, V]) RemoveOldest() (key K, value V, ok bool) {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.entries) == 0 {
		var zeroKey K
		var zeroValue V
		return zeroKey, zeroValue, false
	}
	found := s.order.oldest()
	s.dropLocked(found, &departed)
	return found.key, found.value, true
}

// GetOldest returns the entry that Add would displace next, removing nothing
// and changing no position. Looking at what is about to go is not using it.
func (s *Store[K, V]) GetOldest() (key K, value V, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.entries) == 0 {
		var zeroKey K
		var zeroValue V
		return zeroKey, zeroValue, false
	}
	found := s.order.oldest()
	return found.key, found.value, true
}

// Keys returns the keys the store holds, least recently used first.
//
// The slice is freshly allocated and shares nothing with the store or with any
// slice a previous call returned, so a caller may sort it, truncate it or write
// through it freely. On an empty store it is length zero and NOT nil — a caller
// comparing the result against nil can tell "no entries" from "no answer".
func (s *Store[K, V]) Keys() []K {
	s.mu.Lock()
	defer s.mu.Unlock()

	keys := make([]K, 0, len(s.entries))
	s.order.each(func(e *entry[K, V]) { keys = append(keys, e.key) })
	return keys
}

// Values returns the values the store holds, least recently used first, index
// for index with [Store.Keys]. Values are handed back as they were stored, by
// identity and never copied.
func (s *Store[K, V]) Values() []V {
	s.mu.Lock()
	defer s.mu.Unlock()

	values := make([]V, 0, len(s.entries))
	s.order.each(func(e *entry[K, V]) { values = append(values, e.value) })
	return values
}

// Len returns how many entries the store holds. It never exceeds the capacity.
func (s *Store[K, V]) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.entries)
}

// Purge discards every entry and leaves the store immediately reusable. It is
// not a teardown: a subsequent Add stores normally.
func (s *Store[K, V]) Purge() {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.order.each(func(e *entry[K, V]) { departed.add(s.onEvict, e.key, e.value) })
	clear(s.entries)
	s.order.reset()
}

// insertLocked stores a key known to be absent, evicting the least recently
// used entry if that put the store over capacity.
//
// Both writes that add an entry live here, and only here. An entry in the map
// but not in the order — or the reverse — is a cache that miscounts or evicts
// the wrong thing, and the way to make that unrepresentable is to have one
// place where an entry comes into existence.
func (s *Store[K, V]) insertLocked(key K, value V, departed *departures[K, V]) (evicted bool) {
	fresh := &entry[K, V]{key: key, value: value}

	// The map write comes first: it is what panics on an unhashable key, and
	// panicking before the order is touched leaves the two consistent.
	s.entries[key] = fresh
	s.order.markNewest(fresh)

	if len(s.entries) <= s.capacity {
		return false
	}
	// At a capacity of zero or below — reachable only through Resize — the
	// entry just stored is itself the oldest, so this discards the incoming
	// pair and announces it. That keeps the flag and the channel in step: no
	// write reports an eviction without a matching call.
	s.dropLocked(s.order.oldest(), departed)
	return true
}

// dropLocked removes one entry from both the map and the order, and records it
// for announcement once the lock is released.
//
// The collector is a parameter rather than a field, so that every removal has
// to say where its departure goes. A method that removed an entry without
// announcing it would have to leave the argument out, which does not compile.
//
// [LAW:one-source-of-truth] Every entry that leaves this store leaves through
// here, so "was the callback told" has one answer and not one per method.
func (s *Store[K, V]) dropLocked(e *entry[K, V], departed *departures[K, V]) {
	delete(s.entries, e.key)
	s.order.remove(e)
	departed.add(s.onEvict, e.key, e.value)
}

// Resize sets the capacity to the given number of entries and immediately
// removes entries, least recently used first, until the store fits. It returns
// how many entries this call removed.
//
// A capacity of zero or below is accepted in full, and the result is a store
// that takes writes and keeps nothing: Add reports an eviction, Len stays zero
// and the key never comes back. Rejecting a non-positive argument would be the
// defensible design, and it is deliberately not done here — the behaviour is
// what a caller gets, so it is what is documented and tested.
//
// The count is what this call removed, which is the occupancy before minus the
// occupancy after and is never negative.
func (s *Store[K, V]) Resize(capacity int) (removed int) {
	var departed departures[K, V]
	defer departed.announceTo(s.onEvict)

	s.mu.Lock()
	defer s.mu.Unlock()

	before := len(s.entries)
	s.capacity = capacity

	// Trimming to max(capacity, 0) rather than to capacity is the loop's real
	// termination condition, not a guard bolted onto it: a negative capacity
	// empties the store, and "smaller than empty" is not a state to keep
	// removing toward.
	for target := max(capacity, 0); len(s.entries) > target; {
		s.dropLocked(s.order.oldest(), &departed)
	}
	return before - len(s.entries)
}
