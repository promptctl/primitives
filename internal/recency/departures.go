package recency

// departed is one entry that has left a store, kept as a plain pair rather than
// as the node it came from: the node is unlinked and reusable the moment it
// leaves, and holding it would keep its neighbours reachable.
type departed[K comparable, V any] struct {
	key   K
	value V
}

// departures is what one operation removed, collected while the store's lock is
// held so it can be announced after the lock is released.
//
// [LAW:effects-at-boundaries] The critical section computes a DESCRIPTION of
// what left; calling the caller's code is the effect, and it happens at the
// edge with nothing locked. That split is not a preference here — it is the
// only arrangement that satisfies both halves of what the callback must do.
// The removal has to be complete before the callback sees it, so the callback
// cannot run early; and the callback may call straight back into the same
// cache, which Go's non-reentrant mutex makes impossible if it runs under the
// lock. Collect, unlock, announce.
//
// The window between unlocking and announcing is harmless by construction: the
// store is already in its final post-removal state before anyone else can
// observe it, so a concurrent caller sees a finished operation, never a
// half-applied one.
type departures[K comparable, V any] []departed[K, V]

// add records a departure, unless nobody is watching.
//
// The nil check is here and nowhere else, and it is about cost rather than
// safety: with no callback the pair would be collected only to be discarded,
// and a Purge of a full cache would allocate a list of every entry in it for no
// reader. Keeping the check at the single point of collection is also what lets
// announceTo have none — the list is empty whenever there is no callback, so
// there is never a nil to call.
func (d *departures[K, V]) add(onEvict EvictFunc[K, V], key K, value V) {
	if onEvict == nil {
		return
	}
	*d = append(*d, departed[K, V]{key: key, value: value})
}

// announceTo invokes onEvict once per collected entry, in the order they were
// removed.
//
// It is meant to be deferred BEFORE the deferred unlock. Deferred calls run
// last-registered-first, so registering this one first makes it run after the
// unlock — which means the announcement cannot happen under the lock even if a
// panic unwinds the method. The receiver is a pointer so that deferring it
// captures the slice's address rather than its value at the time of the defer,
// which is always empty.
func (d *departures[K, V]) announceTo(onEvict EvictFunc[K, V]) {
	for _, entry := range *d {
		onEvict(entry.key, entry.value)
	}
}
