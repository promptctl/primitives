package twoqueue

import "sync"

// Cache is the two-queue cache both public packages are built from.
//
// links-licensing-c0ce.21 gives it its policy, its storage, and its read and
// write paths. What exists here is the capacity, which Resize changes, and the
// arithmetic that reports what changing it cost.
type Cache[K comparable, V any] struct {
	mu sync.Mutex

	// The live bound, which Resize may set to zero or below. It is a plain int
	// and not the Params it started from, deliberately: a Params is proof that
	// arguments passed construction's checks, and Resize accepts arguments
	// construction would have refused. Writing a resized capacity back into
	// the stamp would make the stamp mean nothing.
	//
	// [LAW:parse-dont-validate]
	capacity int

	recentRatio float64
	ghostRatio  float64
}

// NewCache returns a two-queue cache built from arguments that have passed
// [ParseParams]. Taking a Params rather than three numbers is what makes
// unchecked arguments unable to reach this type.
func NewCache[K comparable, V any](params Params) *Cache[K, V] {
	return &Cache[K, V]{
		capacity:    params.Capacity(),
		recentRatio: params.RecentRatio(),
		ghostRatio:  params.GhostRatio(),
	}
}

// Resize sets the capacity and returns how many entries the call removed.
func (c *Cache[K, V]) Resize(capacity int) (removed int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	before := c.occupancyLocked()
	c.capacity = capacity
	// TODO(links-licensing-c0ce.21): drop single-reference entries first.
	//
	// Which entries a shrink discards is a question about this type's policy,
	// and this type has no policy yet. Trimming by a single recency order —
	// the rule the least-recently-used store uses — would be wrong here and
	// would look finished, which is worse than visibly unwritten: the next
	// agent would have to notice it was wrong before replacing it.
	return before - c.occupancyLocked()
}

// occupancyLocked reports how many entries the cache holds.
//
// It holds none yet, so Resize correctly reports removing nothing. The
// arithmetic above reads the occupancy twice rather than assuming either
// reading, so giving this a real body is the only change that half of Resize
// needs.
func (c *Cache[K, V]) occupancyLocked() int {
	return 0
}
