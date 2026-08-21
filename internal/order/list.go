// Package order provides a doubly-linked list of cache entries kept in
// recency order, from least to most recently used.
//
// It exists as its own package because two caches in this module need it and
// need it differently: the least-recently-used store keeps one list, and the
// two-queue cache keeps two and moves entries between them. Neither owns it, so
// neither hosts it.
//
// Nothing here is reachable from outside the module.
package order

// Entry is one stored key and value, together with its place in a list.
//
// The links live in the entry rather than in separate nodes, so finding an
// entry by key and then repositioning it costs a map lookup and a few pointer
// writes, with nothing allocated per access. The key and value are exported
// because the caches that hold entries need to read them back; the links are
// not, because a caller that repositioned an entry by hand would corrupt the
// list's count.
type Entry[K comparable, V any] struct {
	Key   K
	Value V

	older, newer *Entry[K, V]
}

// List is a list of entries from least to most recently used.
//
// It is circular around a sentinel that is never a real entry: root.newer is
// the oldest entry, root.older is the newest, and an empty list is the sentinel
// pointing at itself. That is why the operations below have no branches in
// them — with nil ends, every insertion and removal would first have to ask
// whether it was at the head, at the tail, or both, and each of those questions
// is a place to be wrong about which entry a cache evicts next.
//
// [LAW:dataflow-not-control-flow]
//
// The zero value is not usable. Call [List.Reset] before anything else; a zero
// list has nil links and every operation here assumes the circle is closed.
type List[K comparable, V any] struct {
	root  Entry[K, V]
	count int
}

// Reset empties the list. It is also what initialises one.
func (l *List[K, V]) Reset() {
	l.root.older = &l.root
	l.root.newer = &l.root
	l.count = 0
}

// Len returns how many entries the list holds.
//
// This is the authority on that number for every cache in this module. A cache
// also holds a map for lookup, and taking the count from the map would be a
// second answer to one question — one that can disagree with this one the first
// time an entry reaches one and not the other.
//
// [LAW:one-source-of-truth]
func (l *List[K, V]) Len() int { return l.count }

// Remove unlinks e, which must currently be in this list.
//
// The cleared links matter: an entry that has left must not keep its former
// neighbours reachable, and a stale link reads as working right up until a
// cache is large enough for it to matter.
func (l *List[K, V]) Remove(e *Entry[K, V]) {
	e.older.newer = e.newer
	e.newer.older = e.older
	e.older, e.newer = nil, nil
	l.count--
}

// MarkNewest puts e at the most-recently-used end. e must not currently be
// linked into any list.
func (l *List[K, V]) MarkNewest(e *Entry[K, V]) {
	previousNewest := l.root.older
	e.older, e.newer = previousNewest, &l.root
	previousNewest.newer = e
	l.root.older = e
	l.count++
}

// Oldest returns the least recently used entry, or nil when the list is empty.
func (l *List[K, V]) Oldest() *Entry[K, V] {
	if l.count == 0 {
		return nil
	}
	return l.root.newer
}

// Each walks the entries from least to most recently used.
func (l *List[K, V]) Each(visit func(e *Entry[K, V])) {
	for e := l.root.newer; e != &l.root; e = e.newer {
		visit(e)
	}
}
