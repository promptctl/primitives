package recency

// entry is one stored key and value, together with its place in the recency
// order. The links are in the entry itself rather than in separate nodes, so
// finding an entry by key and repositioning it costs one map lookup and a few
// pointer writes, with nothing allocated per access.
type entry[K comparable, V any] struct {
	key   K
	value V

	older, newer *entry[K, V]
}

// order is a doubly-linked list of entries from least to most recently used.
//
// It is circular around a sentinel that is never a real entry: root.newer is
// the oldest entry, root.older is the newest, and an empty list is the sentinel
// pointing at itself. That arrangement is the whole reason the two operations
// below have no branches in them — with nil ends, every insertion and removal
// would need to ask whether it was at the head, at the tail, or both, and each
// of those questions is a place to be wrong about a cache's eviction order.
//
// [LAW:dataflow-not-control-flow]
type order[K comparable, V any] struct {
	root entry[K, V]
}

// reset empties the list. It is also what initialises one: a zero order has nil
// links, and every operation here assumes the circle is closed.
func (o *order[K, V]) reset() {
	o.root.older = &o.root
	o.root.newer = &o.root
}

// remove unlinks e. The cleared links matter: an entry that has left the cache
// must not keep its neighbours alive through the garbage collector, and a stale
// link is the kind of thing that reads as working until a cache is large enough
// to notice.
func (o *order[K, V]) remove(e *entry[K, V]) {
	e.older.newer = e.newer
	e.newer.older = e.older
	e.older, e.newer = nil, nil
}

// markNewest puts e at the most-recently-used end. e must not currently be
// linked.
func (o *order[K, V]) markNewest(e *entry[K, V]) {
	previousNewest := o.root.older
	e.older, e.newer = previousNewest, &o.root
	previousNewest.newer = e
	o.root.older = e
}

// touch moves an already-linked entry to the most-recently-used end.
func (o *order[K, V]) touch(e *entry[K, V]) {
	o.remove(e)
	o.markNewest(e)
}

// oldest returns the least recently used entry. The list cannot report its own
// emptiness — an empty one yields the sentinel, which is not an entry — so the
// caller establishes that the cache is non-empty from the map, which is the
// authority on how many entries exist.
func (o *order[K, V]) oldest() *entry[K, V] {
	return o.root.newer
}

// each walks the entries from least to most recently used.
func (o *order[K, V]) each(visit func(e *entry[K, V])) {
	for e := o.root.newer; e != &o.root; e = e.newer {
		visit(e)
	}
}
