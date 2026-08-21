package moduletest

import (
	"fmt"
	"testing"
)

// newCacheOfSize builds a cache or fails the test. Every condition below needs
// one and none of them is testing construction, which .17 already did.
func newCacheOfSize(t *testing.T, v version, size int) cacheUnderTest {
	t.Helper()
	built := v.newCache(size)
	if built.err != nil {
		t.Fatalf("%s: constructing a cache of size %d: %v", v.name, size, built.err)
	}
	return built.cache
}

// assertKeys checks the whole recency order at once, least recently used first.
// Asserting the order rather than the membership is the point: a cache holding
// the right entries in the wrong order evicts the wrong one next.
func assertKeys(t *testing.T, label string, cache cacheUnderTest, want ...any) {
	t.Helper()
	got := cache.Keys()
	if len(got) != len(want) {
		t.Errorf("%s: keys are %v, want %v", label, got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s: keys are %v, want %v", label, got, want)
			return
		}
	}
}

// TestR1Reads walks the reads table on a fresh cache and a populated one.
func TestR1Reads(t *testing.T) {
	for _, v := range versions() {
		fresh := newCacheOfSize(t, v, 8)
		if value, ok := fresh.Get("nothing"); ok || value != nil {
			t.Errorf("%s: Get on a fresh cache returned (%v, %v), want (nil, false)", v.name, value, ok)
		}
		if value, ok := fresh.Peek("nothing"); ok || value != nil {
			t.Errorf("%s: Peek on a fresh cache returned (%v, %v), want (nil, false)", v.name, value, ok)
		}
		if fresh.Contains("nothing") {
			t.Errorf("%s: Contains on a fresh cache reported a key present", v.name)
		}

		populated := newCacheOfSize(t, v, 8)
		populated.Add("a", 1)
		populated.Add("b", 2)

		if value, ok := populated.Get("a"); !ok || value != 1 {
			t.Errorf("%s: Get(a) = (%v, %v), want (1, true)", v.name, value, ok)
		}
		// Get moved a to the most-recent end; Peek and Contains must not move
		// it back or anywhere else.
		assertKeys(t, v.name+" after Get(a)", populated, "b", "a")

		if value, ok := populated.Peek("b"); !ok || value != 2 {
			t.Errorf("%s: Peek(b) = (%v, %v), want (2, true)", v.name, value, ok)
		}
		assertKeys(t, v.name+" after Peek(b)", populated, "b", "a")

		if !populated.Contains("b") {
			t.Errorf("%s: Contains(b) reported the key absent", v.name)
		}
		assertKeys(t, v.name+" after Contains(b)", populated, "b", "a")
	}
}

// TestR2AbsentReadsCreateNothing asserts that reading a key that was never
// stored leaves no trace — no placeholder entry, no eviction, nothing counted.
func TestR2AbsentReadsCreateNothing(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)
		for i := range 32 {
			key := fmt.Sprintf("never-stored-%d", i)
			cache.Get(key)
			cache.Peek(key)
			cache.Contains(key)
		}
		if got := cache.Len(); got != 0 {
			t.Errorf("%s: Len is %d after reads of absent keys only, want 0", v.name, got)
		}
		if keys := cache.Keys(); len(keys) != 0 {
			t.Errorf("%s: keys are %v after reads of absent keys only, want empty", v.name, keys)
		}
	}
}

// TestR3StoredNilIsPresent asserts that presence is the boolean and never the
// value.
//
// A cache that treated a nil value as absence would be observably different and
// would look right on every test that stores something non-nil. It is worth its
// own condition because "the value came back empty, so there was nothing there"
// is a reasonable-sounding shortcut that quietly loses entries.
func TestR3StoredNilIsPresent(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)
		cache.Add("holds-nil", nil)

		if value, ok := cache.Get("holds-nil"); !ok || value != nil {
			t.Errorf("%s: Get of a stored nil returned (%v, %v), want (nil, true)", v.name, value, ok)
		}
		if !cache.Contains("holds-nil") {
			t.Errorf("%s: Contains reported a stored nil absent", v.name)
		}
		if got := cache.Len(); got != 1 {
			t.Errorf("%s: Len is %d with one stored nil, want 1", v.name, got)
		}
		assertKeys(t, v.name+" holding a nil value", cache, "holds-nil")
	}
}

// TestR4Add walks the Add table, and the sequence at the end is the one worth
// reading: into a cache of size two, the third distinct key evicts and storing
// over an existing key does not.
func TestR4Add(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 2)

		if cache.Add("a", 1) {
			t.Errorf("%s: Add(a) into an empty size-2 cache reported an eviction", v.name)
		}
		if cache.Add("b", 2) {
			t.Errorf("%s: Add(b) into a half-full size-2 cache reported an eviction", v.name)
		}
		if !cache.Add("c", 3) {
			t.Errorf("%s: Add(c) at capacity reported no eviction", v.name)
		}
		if cache.Add("c", 4) {
			t.Errorf("%s: Add(c) over an existing key reported an eviction; overwriting is not evicting", v.name)
		}

		// The overwrite replaced the value and refreshed the position.
		if value, ok := cache.Peek("c"); !ok || value != 4 {
			t.Errorf("%s: Peek(c) after overwrite = (%v, %v), want (4, true)", v.name, value, ok)
		}
		assertKeys(t, v.name+" after the size-2 sequence", cache, "b", "c")

		// The evicted entry is gone, and its slot was the oldest one.
		if cache.Contains("a") {
			t.Errorf("%s: the least recently used key survived an eviction", v.name)
		}
		if got := cache.Len(); got != 2 {
			t.Errorf("%s: Len is %d, want 2", v.name, got)
		}
	}
}

// TestR5OrAddVariants walks the ContainsOrAdd and PeekOrAdd tables.
//
// The row that matters is a present key: NOTHING changes. Not the value, not
// the position. That is the entire difference between these two and Add, and it
// is the difference a caller is reaching for by calling them.
func TestR5OrAddVariants(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 2)

		if ok, evicted := cache.ContainsOrAdd("x", 1); ok || evicted {
			t.Errorf("%s: ContainsOrAdd into an empty cache = (%v, %v), want (false, false)", v.name, ok, evicted)
		}
		if ok, evicted := cache.ContainsOrAdd("x", 2); !ok || evicted {
			t.Errorf("%s: ContainsOrAdd of a present key = (%v, %v), want (true, false)", v.name, ok, evicted)
		}
		if value, _ := cache.Peek("x"); value != 1 {
			t.Errorf("%s: ContainsOrAdd replaced the value of a present key: got %v, want 1", v.name, value)
		}

		if ok, evicted := cache.ContainsOrAdd("y", 3); ok || evicted {
			t.Errorf("%s: ContainsOrAdd of a second key = (%v, %v), want (false, false)", v.name, ok, evicted)
		}
		if ok, evicted := cache.ContainsOrAdd("z", 4); ok || !evicted {
			t.Errorf("%s: ContainsOrAdd at capacity = (%v, %v), want (false, true)", v.name, ok, evicted)
		}

		fresh := newCacheOfSize(t, v, 2)
		previous, ok, evicted := fresh.PeekOrAdd("x", 1)
		if previous != nil || ok || evicted {
			t.Errorf("%s: PeekOrAdd into an empty cache = (%v, %v, %v), want (nil, false, false)", v.name, previous, ok, evicted)
		}
		previous, ok, evicted = fresh.PeekOrAdd("x", 2)
		if previous != 1 || !ok || evicted {
			t.Errorf("%s: PeekOrAdd of a present key = (%v, %v, %v), want (1, true, false)", v.name, previous, ok, evicted)
		}
		if value, _ := fresh.Peek("x"); value != 1 {
			t.Errorf("%s: PeekOrAdd replaced the value of a present key: got %v, want 1", v.name, value)
		}

		fresh.PeekOrAdd("y", 3)
		previous, ok, evicted = fresh.PeekOrAdd("z", 4)
		if previous != nil || ok || !evicted {
			t.Errorf("%s: PeekOrAdd at capacity = (%v, %v, %v), want (nil, false, true)", v.name, previous, ok, evicted)
		}
	}
}

// TestR6Removals walks the removals table.
func TestR6Removals(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)

		// An empty cache answers rather than failing.
		if key, value, ok := cache.RemoveOldest(); ok || key != nil || value != nil {
			t.Errorf("%s: RemoveOldest on an empty cache = (%v, %v, %v), want (nil, nil, false)", v.name, key, value, ok)
		}
		if key, value, ok := cache.GetOldest(); ok || key != nil || value != nil {
			t.Errorf("%s: GetOldest on an empty cache = (%v, %v, %v), want (nil, nil, false)", v.name, key, value, ok)
		}
		if recovered, panicked := recoverFrom(cache.Purge); panicked {
			t.Errorf("%s: Purge on an empty cache panicked with %v", v.name, recovered)
		}

		cache.Add("a", 1)
		cache.Add("b", 2)
		cache.Add("c", 3)

		// GetOldest looks and does not touch: no removal, no reordering.
		if key, value, ok := cache.GetOldest(); !ok || key != "a" || value != 1 {
			t.Errorf("%s: GetOldest = (%v, %v, %v), want (a, 1, true)", v.name, key, value, ok)
		}
		assertKeys(t, v.name+" after GetOldest", cache, "a", "b", "c")
		if got := cache.Len(); got != 3 {
			t.Errorf("%s: GetOldest changed Len to %d, want 3", v.name, got)
		}

		if key, value, ok := cache.RemoveOldest(); !ok || key != "a" || value != 1 {
			t.Errorf("%s: RemoveOldest = (%v, %v, %v), want (a, 1, true)", v.name, key, value, ok)
		}
		assertKeys(t, v.name+" after RemoveOldest", cache, "b", "c")

		if !cache.Remove("b") {
			t.Errorf("%s: Remove of a present key reported nothing removed", v.name)
		}
		if cache.Remove("b") {
			t.Errorf("%s: Remove of an absent key reported an entry removed", v.name)
		}
		assertKeys(t, v.name+" after Remove(b)", cache, "c")

		cache.Purge()
		if got := cache.Len(); got != 0 {
			t.Errorf("%s: Len is %d after Purge, want 0", v.name, got)
		}
		if keys := cache.Keys(); len(keys) != 0 {
			t.Errorf("%s: keys are %v after Purge, want empty", v.name, keys)
		}
		// Purge is not a teardown.
		cache.Add("after-purge", 9)
		if value, ok := cache.Get("after-purge"); !ok || value != 9 {
			t.Errorf("%s: the cache did not store normally after Purge", v.name)
		}
	}
}

// TestR7EmptySlicesAreNotNil asserts that an empty cache answers with an empty
// slice rather than with nil. The difference is invisible to len and to range,
// and visible to a caller that compares against nil — which is how a caller
// distinguishes "no entries" from "no answer".
func TestR7EmptySlicesAreNotNil(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)

		keys := cache.Keys()
		if keys == nil {
			t.Errorf("%s: Keys on an empty cache returned nil, want an empty slice", v.name)
		}
		if len(keys) != 0 {
			t.Errorf("%s: Keys on an empty cache has length %d, want 0", v.name, len(keys))
		}

		values := cache.Values()
		if values == nil {
			t.Errorf("%s: Values on an empty cache returned nil, want an empty slice", v.name)
		}
		if len(values) != 0 {
			t.Errorf("%s: Values on an empty cache has length %d, want 0", v.name, len(values))
		}
	}
}

// TestR8SlicesAreIndependentAndAligned asserts that a returned slice belongs to
// the caller: writing through it reaches neither the cache nor a slice from a
// later call.
func TestR8SlicesAreIndependentAndAligned(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)
		cache.Add("a", 1)
		cache.Add("b", 2)
		cache.Add("c", 3)

		keys := cache.Keys()
		values := cache.Values()
		if len(keys) != len(values) {
			t.Fatalf("%s: %d keys and %d values, want equal counts", v.name, len(keys), len(values))
		}
		for i := range keys {
			stored, ok := cache.Peek(keys[i])
			if !ok {
				t.Errorf("%s: Keys returned %v, which the cache says is absent", v.name, keys[i])
				continue
			}
			if stored != values[i] {
				t.Errorf("%s: Values[%d] is %v, want %v, the value under Keys[%d]=%v",
					v.name, i, values[i], stored, i, keys[i])
			}
		}

		// Scribble over both, then check the cache and a later call.
		for i := range keys {
			keys[i] = "overwritten"
			values[i] = "overwritten"
		}
		assertKeys(t, v.name+" after the caller scribbled on a returned slice", cache, "a", "b", "c")
		for _, later := range cache.Values() {
			if later == "overwritten" {
				t.Errorf("%s: a later Values call sees what the caller wrote into an earlier one", v.name)
			}
		}
	}
}

// TestR9CapacityBoundIsExact asserts the bound holds after every single
// operation of a long mixed workload, not merely at the end. A cache that
// overshoots and then trims would pass an end-state check.
func TestR9CapacityBoundIsExact(t *testing.T) {
	for _, v := range versions() {
		for _, capacity := range []int{2, 3, 4, 64} {
			cache := newCacheOfSize(t, v, capacity)

			// Deliberately more distinct keys than the cache can hold.
			keyspace := capacity * 4
			for step := range 300 {
				key := fmt.Sprintf("k%d", step%keyspace)
				switch step % 5 {
				case 0, 1:
					cache.Add(key, step)
				case 2:
					cache.Get(key)
				case 3:
					cache.ContainsOrAdd(key, step)
				case 4:
					cache.Remove(key)
				}
				if got := cache.Len(); got > capacity {
					t.Fatalf("%s: Len is %d after step %d, exceeding capacity %d", v.name, got, step, capacity)
				}
			}
		}

		// n distinct keys into a cache that can hold them all leaves all n.
		roomy := newCacheOfSize(t, v, 64)
		for i := range 64 {
			roomy.Add(fmt.Sprintf("k%d", i), i)
		}
		if got := roomy.Len(); got != 64 {
			t.Errorf("%s: 64 distinct keys into a 64-entry cache left Len at %d, want 64", v.name, got)
		}
	}
}

// TestR10OrderingSequence walks a recorded sequence one step at a time.
//
// Step by step, not only at the end, and the reason is empirical rather than
// fussy: a wrong replacement policy reaches the right final order by the wrong
// path often enough that an end-state assertion passes.
func TestR10OrderingSequence(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)

		steps := []struct {
			label string
			apply func()
			want  []any
		}{
			{"Add(a), Add(b), Add(c)", func() { cache.Add("a", 1); cache.Add("b", 2); cache.Add("c", 3) }, []any{"a", "b", "c"}},
			{"Get(b)", func() { cache.Get("b") }, []any{"a", "c", "b"}},
			{"Get(c)", func() { cache.Get("c") }, []any{"a", "b", "c"}},
			{"Add(d)", func() { cache.Add("d", 4) }, []any{"a", "b", "c", "d"}},
			{"Get(b)", func() { cache.Get("b") }, []any{"a", "c", "d", "b"}},
			{"Peek(a)", func() { cache.Peek("a") }, []any{"a", "c", "d", "b"}},
			{"Contains(d)", func() { cache.Contains("d") }, []any{"a", "c", "d", "b"}},
		}
		for _, step := range steps {
			step.apply()
			assertKeys(t, v.name+" after "+step.label, cache, step.want...)
		}
	}
}

// TestR11WhichCallsCountAsAUse is the replacement policy stated as the question
// a caller actually asks: does touching an entry this way save it?
//
// Exactly two calls do. Everything else — including the two OrAdd methods on a
// key that is present, which look like writes — leaves the entry exactly as
// exposed as it was.
func TestR11WhichCallsCountAsAUse(t *testing.T) {
	for _, v := range versions() {
		cases := []struct {
			call    string
			apply   func(c cacheUnderTest)
			survive bool
		}{
			{"Get", func(c cacheUnderTest) { c.Get("a") }, true},
			{"Add over a present key", func(c cacheUnderTest) { c.Add("a", 99) }, true},
			{"Peek", func(c cacheUnderTest) { c.Peek("a") }, false},
			{"Contains", func(c cacheUnderTest) { c.Contains("a") }, false},
			{"ContainsOrAdd over a present key", func(c cacheUnderTest) { c.ContainsOrAdd("a", 99) }, false},
			{"PeekOrAdd over a present key", func(c cacheUnderTest) { c.PeekOrAdd("a", 99) }, false},
			{"Keys", func(c cacheUnderTest) { c.Keys() }, false},
			{"GetOldest", func(c cacheUnderTest) { c.GetOldest() }, false},
		}
		for _, c := range cases {
			cache := newCacheOfSize(t, v, 3)
			cache.Add("a", 1)
			cache.Add("b", 2)
			cache.Add("c", 3)

			c.apply(cache)

			// One more distinct key forces exactly one eviction.
			cache.Add("d", 4)

			survived := cache.Contains("a")
			if survived != c.survive {
				t.Errorf("%s: after %s, a survived = %v, want %v (keys: %v)",
					v.name, c.call, survived, c.survive, cache.Keys())
			}
			// When a survives it is because b went instead, which is the other
			// half of the claim and the half a Contains on a alone would miss.
			if c.survive && cache.Contains("b") {
				t.Errorf("%s: after %s, both a and b survived; nothing was evicted", v.name, c.call)
			}
		}
	}
}

// TestR13DynamicTypeIsPartOfKeyIdentity asserts that keys are not normalised
// across types.
//
// Merging 1, "1", uint64(1) and 1.0 into one entry would fail nothing and
// report nothing: the cache would simply hold fewer things than the caller put
// in it. Nil is an ordinary key on the same footing.
func TestR13DynamicTypeIsPartOfKeyIdentity(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)

		distinct := []struct {
			key   any
			value string
		}{
			{1, "int"},
			{"1", "string"},
			{uint64(1), "uint64"},
			{1.0, "float64"},
			{nil, "nil"},
		}
		for _, d := range distinct {
			cache.Add(d.key, d.value)
		}
		if got := cache.Len(); got != len(distinct) {
			t.Errorf("%s: Len is %d after storing %d keys that differ only by dynamic type, want %d",
				v.name, got, len(distinct), len(distinct))
		}
		for _, d := range distinct {
			value, ok := cache.Get(d.key)
			if !ok {
				t.Errorf("%s: the %s key went missing", v.name, d.value)
				continue
			}
			if value != d.value {
				t.Errorf("%s: the %s key retrieved %v, want %q; keys were merged across types",
					v.name, d.value, value, d.value)
			}
		}

		// Nil specifically: storable, retrievable, counted, removable.
		if !cache.Contains(nil) {
			t.Errorf("%s: a nil key is not reported present", v.name)
		}
		if !cache.Remove(nil) {
			t.Errorf("%s: a nil key could not be removed", v.name)
		}
	}
}

// TestR14ValuesAreStoredByIdentity asserts that a value goes in and comes back
// out, rather than a copy of it coming back out.
//
// A caller that caches a pointer and mutates through it expects the cache to be
// holding the same object, not a snapshot — and a cache that copied would look
// correct on every test that stores an int.
//
// The eviction callback is included: a value on its way out reaches the callback
// as the same pointer it was stored as, so a caller releasing a resource in its
// callback releases the one that left.
func TestR14ValuesAreStoredByIdentity(t *testing.T) {
	type box struct{ n int }

	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)
		stored := &box{n: 1}
		cache.Add("boxed", stored)

		retrieved, ok := cache.Get("boxed")
		if !ok {
			t.Fatalf("%s: the stored pointer went missing", v.name)
		}
		if retrieved != any(stored) {
			t.Errorf("%s: Get returned a different pointer than was stored", v.name)
		}

		peeked, _ := cache.Peek("boxed")
		if peeked != any(stored) {
			t.Errorf("%s: Peek returned a different pointer than was stored", v.name)
		}

		// A mutation through the caller's pointer is visible through the cache,
		// which is only true if nothing was copied.
		stored.n = 42
		again, _ := cache.Get("boxed")
		if again.(*box).n != 42 {
			t.Errorf("%s: a mutation through the stored pointer is not visible via the cache", v.name)
		}

		if values := cache.Values(); len(values) != 1 || values[0] != any(stored) {
			t.Errorf("%s: Values did not return the stored pointer by identity", v.name)
		}

		// The callback leg: the value handed out on eviction is the identical
		// pointer, not a copy of it.
		var evicted any
		watched := v.newCacheWithEvict(1, func(_, value any) { evicted = value })
		if watched.err != nil {
			t.Fatalf("%s: constructing a watched cache: %v", v.name, watched.err)
		}
		leaving := &box{n: 5}
		watched.cache.Add("leaving", leaving)
		watched.cache.Add("replacement", "other")
		if evicted != any(leaving) {
			t.Errorf("%s: the eviction callback received a different pointer than was stored", v.name)
		}

		// A stored slice is the caller's slice: writing through what comes back
		// is visible through the original header.
		original := []int{1, 2, 3}
		cache.Add("sliced", original)
		back, _ := cache.Get("sliced")
		back.([]int)[0] = 99
		if original[0] != 99 {
			t.Errorf("%s: the cache copied a stored slice; a write through the retrieved slice did not reach the original", v.name)
		}
	}
}
