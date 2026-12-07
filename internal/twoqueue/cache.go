package twoqueue

import (
	"sync"

	"github.com/promptctl/primitives/internal/order"
)

// Cache is the two-queue cache both public packages are built from.
//
// It implements the 2Q admission policy of Johnson and Shasha (VLDB 1994),
// whose caller-visible point is that a burst of keys touched exactly once
// cannot flush the entries a caller keeps coming back to. Entries referenced
// twice or more are held in one queue and entries referenced once in another,
// and pressure falls on the second queue first.
//
// It is safe for concurrent use.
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

	// ghostRatio is accepted at construction and read by nothing.
	//
	// Nothing measured of the replaced library distinguished any effect of it
	// beyond which arguments the constructor accepts: designed experiments
	// varying it across capacities and intervening traffic found no difference
	// in what survives, in ordering, or in how a readmitted key behaves. Its
	// exported constant carries a name suggesting it sizes something. The name
	// is part of the surface this module ships and not a description of
	// anything it builds.
	ghostRatio float64

	// frequent holds entries referenced twice or more since admission; recent
	// holds entries referenced exactly once.
	frequent order.List[K, V]
	recent   order.List[K, V]

	entries map[K]placement[K, V]
}

// placement is where one entry currently lives.
//
// Carrying the list makes "which queue is this entry in" unaskable rather than
// merely answered: a lookup cannot hand back an entry without also handing back
// the queue holding it, so no code path has to infer the group, and promotion
// and refresh become the same two operations rather than two branches.
//
// [LAW:types-are-the-program]
type placement[K comparable, V any] struct {
	entry *order.Entry[K, V]
	list  *order.List[K, V]
}

// NewCache returns a two-queue cache built from arguments that have passed
// [ParseParams]. Taking a Params rather than three numbers is what makes
// unchecked arguments unable to reach this type.
func NewCache[K comparable, V any](params Params) *Cache[K, V] {
	cache := &Cache[K, V]{
		capacity:    params.Capacity(),
		recentRatio: params.RecentRatio(),
		ghostRatio:  params.GhostRatio(),
		// [LAW:carrying-cost] No size hint. A capacity is a ceiling, not a
		// forecast: presized, an empty cache costs its full capacity every
		// time one is built. Grown with use, the table is paid for only by
		// caches that fill.
		entries: make(map[K]placement[K, V]),
	}
	cache.frequent.Reset()
	cache.recent.Reset()
	return cache
}

// Every method defers its unlock, without exception, for the reason the
// least-recently-used store defers its own: an unhashable key panics from
// inside the map operation, and a method that unlocked only on its success path
// would leave a caller who recovered holding a cache that hangs the next
// goroutine to touch it.
//
// Helpers whose names end in Locked assume the caller holds the mutex.

// Add stores value under key, and counts as a reference to it.
func (c *Cache[K, V]) Add(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, present := c.entries[key]; present {
		existing.entry.Value = value
		c.promoteLocked(key, existing)
		return
	}

	admitted := &order.Entry[K, V]{Key: key, Value: value}
	c.entries[key] = placement[K, V]{entry: admitted, list: &c.recent}
	c.recent.MarkNewest(admitted)
	c.trimLocked()
}

// Get returns the value stored under key, and counts as a reference to it.
func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	found, present := c.entries[key]
	if !present {
		var zero V
		return zero, false
	}
	c.promoteLocked(key, found)
	return found.entry.Value, true
}

// Contains reports whether key is present. Looking is not referencing: this
// promotes nothing and moves nothing.
func (c *Cache[K, V]) Contains(key K) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, present := c.entries[key]
	return present
}

// Peek returns the value stored under key without counting as a reference.
func (c *Cache[K, V]) Peek(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	found, present := c.entries[key]
	if !present {
		var zero V
		return zero, false
	}
	return found.entry.Value, true
}

// Remove discards the entry under key. A key removed and later added again
// enters as a new entry, referenced once — the same as after an eviction and
// the same as after a purge.
func (c *Cache[K, V]) Remove(key K) {
	c.mu.Lock()
	defer c.mu.Unlock()

	found, present := c.entries[key]
	if !present {
		return
	}
	c.dropLocked(key, found)
}

// Keys returns the keys the cache holds: those referenced twice or more first,
// then those referenced once, each group least recently referenced first.
//
// The slice is freshly allocated and shares nothing with the cache or with any
// slice a previous call returned. On an empty cache it is length zero and not
// nil.
func (c *Cache[K, V]) Keys() []K {
	c.mu.Lock()
	defer c.mu.Unlock()

	keys := make([]K, 0, c.lenLocked())
	collect := func(e *order.Entry[K, V]) { keys = append(keys, e.Key) }
	c.frequent.Each(collect)
	c.recent.Each(collect)
	return keys
}

// Values returns the values the cache holds, in the same two-group order as
// [Cache.Keys] and index for index with it. Values are handed back as they were
// stored, by identity and never copied.
func (c *Cache[K, V]) Values() []V {
	c.mu.Lock()
	defer c.mu.Unlock()

	values := make([]V, 0, c.lenLocked())
	collect := func(e *order.Entry[K, V]) { values = append(values, e.Value) }
	c.frequent.Each(collect)
	c.recent.Each(collect)
	return values
}

// Len returns how many entries the cache holds. It never exceeds the capacity.
func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.lenLocked()
}

// Purge discards every entry and everything the cache knew about them,
// promotion included: a key that was referenced many times before a purge comes
// back afterwards as a new entry. The cache is immediately reusable.
func (c *Cache[K, V]) Purge() {
	c.mu.Lock()
	defer c.mu.Unlock()

	clear(c.entries)
	c.frequent.Reset()
	c.recent.Reset()
}

// Resize sets the capacity and returns how many entries the call removed.
//
// Shrinking sheds entries by the same policy pressure does, so entries
// referenced once go first and promotion survives for those that stay. A
// capacity of zero or below is accepted in full and leaves a cache that takes
// writes and keeps nothing.
func (c *Cache[K, V]) Resize(capacity int) (removed int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	before := c.lenLocked()
	c.capacity = capacity
	c.trimLocked()
	return before - c.lenLocked()
}

// promoteLocked records a reference to an entry that is already present.
//
// Unlinking from wherever the entry is and relinking it at the newest end of
// the frequent queue is one operation, not two cases: an entry being promoted
// out of the recent queue and an entry already frequent being refreshed differ
// only in which list the first step unlinks from, and the placement already
// carries that.
func (c *Cache[K, V]) promoteLocked(key K, at placement[K, V]) {
	at.list.Remove(at.entry)
	c.frequent.MarkNewest(at.entry)
	c.entries[key] = placement[K, V]{entry: at.entry, list: &c.frequent}
}

// dropLocked removes one entry from its queue and from the lookup map.
//
// Every entry that leaves this cache leaves through here, which is what makes
// the two queues and the map incapable of disagreeing about what is resident.
//
// [LAW:one-source-of-truth]
func (c *Cache[K, V]) dropLocked(key K, at placement[K, V]) {
	at.list.Remove(at.entry)
	delete(c.entries, key)
}

// trimLocked removes entries until the cache fits its capacity.
func (c *Cache[K, V]) trimLocked() {
	// Trimming toward max(capacity, 0) rather than toward capacity is the
	// loop's real termination condition: a negative capacity empties the
	// cache, and "smaller than empty" is not a state to keep removing toward.
	for target := max(c.capacity, 0); c.lenLocked() > target; {
		c.evictOneLocked()
	}
}

// evictOneLocked removes exactly one entry, choosing which queue pays.
//
// The recent queue pays while it is over its share, which is what keeps a flood
// of once-touched keys from reaching the entries a caller keeps returning to.
// Otherwise the frequent queue pays. The second clause is not a special case
// bolted on: when the frequent queue is empty there is nothing else to take,
// and a cache holding only once-referenced entries has to shed one of those
// however small its share is said to be.
func (c *Cache[K, V]) evictOneLocked() {
	if c.recent.Len() > c.recentShareLocked() || c.frequent.Len() == 0 {
		c.dropOldestLocked(&c.recent)
		return
	}
	c.dropOldestLocked(&c.frequent)
}

func (c *Cache[K, V]) dropOldestLocked(from *order.List[K, V]) {
	oldest := from.Oldest()
	c.dropLocked(oldest.Key, placement[K, V]{entry: oldest, list: from})
}

// recentShareLocked is how many once-referenced entries the cache keeps room
// for when it is under pressure.
//
// It is a FLOOR on what survives pressure and not a partition of the capacity:
// nothing here reserves the remaining room for the frequent queue, so a cache
// holding nothing but once-referenced entries holds a full complement of them.
// Reserving the groups rigidly would produce the same numbers under contention
// and the wrong ones everywhere else.
//
// The max(1, ...) is measured rather than decorative: at a recent ratio of zero
// the product is exactly zero under every rounding, and one entry survives, not
// none. The truncation is a ruling — every measured product is either an exact
// integer or one this term settles, so nothing observed chooses between
// truncation, ceiling and nearest — taken because it is what the obvious
// expression computes and because one module should round one way.
func (c *Cache[K, V]) recentShareLocked() int {
	return max(1, int(float64(c.capacity)*c.recentRatio))
}

func (c *Cache[K, V]) lenLocked() int {
	return c.frequent.Len() + c.recent.Len()
}
