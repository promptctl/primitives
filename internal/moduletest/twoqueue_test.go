package moduletest

import (
	"fmt"
	"sync"
	"testing"
)

// The two-queue conditions. Every one runs against both versions: the method
// sets are identical by ruling, so no condition here has a single-version
// carve-out.

func newTwoQueueOfSize(t *testing.T, v version, size int) twoQueueUnderTest {
	t.Helper()
	built := v.newTwoQueue(size)
	if built.err != nil {
		t.Fatalf("%s: constructing a two-queue cache of size %d: %v", v.name, size, built.err)
	}
	return built.cache
}

func newTwoQueueWithRatio(t *testing.T, v version, size int, recentRatio float64) twoQueueUnderTest {
	t.Helper()
	built := v.newTwoQueueParams(size, recentRatio, 0.5)
	if built.err != nil {
		t.Fatalf("%s: constructing a two-queue cache of size %d at recent ratio %v: %v", v.name, size, recentRatio, built.err)
	}
	return built.cache
}

func assertTwoQueueKeys(t *testing.T, label string, cache twoQueueUnderTest, want ...any) {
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

// TestQ1PromotionSurvivesAFlood is the policy stated as the thing it exists to
// do: an entry a caller came back to is not flushed by keys nobody comes back
// to.
//
// Only two calls count as coming back — the same two as for the plain recency
// policy. Peek and Contains look without referencing, and an entry they touched
// goes under pressure exactly like one nobody touched at all.
func TestQ1PromotionSurvivesAFlood(t *testing.T) {
	for _, v := range versions() {
		rows := []struct {
			call    string
			apply   func(c twoQueueUnderTest)
			survive bool
		}{
			{"nothing", func(c twoQueueUnderTest) {}, false},
			{"Get(a)", func(c twoQueueUnderTest) { c.Get("a") }, true},
			{"Add(a)", func(c twoQueueUnderTest) { c.Add("a", 99) }, true},
			{"Peek(a)", func(c twoQueueUnderTest) { c.Peek("a") }, false},
			{"Contains(a)", func(c twoQueueUnderTest) { c.Contains("a") }, false},
		}

		for _, row := range rows {
			cache := newTwoQueueOfSize(t, v, 4)
			for _, key := range []string{"a", "b", "c", "d"} {
				cache.Add(key, key)
			}
			row.apply(cache)

			for _, key := range []string{"e", "f", "g", "h"} {
				cache.Add(key, key)
			}

			want := []any{"e", "f", "g", "h"}
			if row.survive {
				want = []any{"a", "f", "g", "h"}
			}
			assertTwoQueueKeys(t, fmt.Sprintf("%s: after %s then a flood of four", v.name, row.call), cache, want...)
		}
	}
}

// TestQ2GroupingSequence walks the key slice call by call.
//
// The two-group order is the most sensitive instrument available for this
// policy, because it reads out which group every entry is in directly rather
// than letting it be inferred from what survived. Asserting it only at the end
// of a sequence would accept a cache that reached the right membership having
// promoted the wrong things along the way.
func TestQ2GroupingSequence(t *testing.T) {
	for _, v := range versions() {
		cache := newTwoQueueOfSize(t, v, 8)

		steps := []struct {
			label string
			apply func()
			want  []any
		}{
			{"Add(a), Add(b), Add(c)", func() { cache.Add("a", 1); cache.Add("b", 2); cache.Add("c", 3) }, []any{"a", "b", "c"}},
			{"Get(b)", func() { cache.Get("b") }, []any{"b", "a", "c"}},
			{"Get(c)", func() { cache.Get("c") }, []any{"b", "c", "a"}},
			{"Add(d)", func() { cache.Add("d", 4) }, []any{"b", "c", "a", "d"}},
			{"Get(b) again", func() { cache.Get("b") }, []any{"c", "b", "a", "d"}},
			{"Peek(c), Contains(d)", func() { cache.Peek("c"); cache.Contains("d") }, []any{"c", "b", "a", "d"}},
		}
		for _, step := range steps {
			step.apply()
			assertTwoQueueKeys(t, v.name+" after "+step.label, cache, step.want...)
		}
	}
}

// saturateAndFlood fills a cache with twice-referenced entries, then floods it
// with brand-new single-reference keys, and reports how many of each group
// remained.
func saturateAndFlood(t *testing.T, cache twoQueueUnderTest, capacity int) (promotedRetained, freshRetained int) {
	t.Helper()

	promoted := make(map[any]bool, capacity)
	for i := range capacity {
		key := fmt.Sprintf("p%d", i)
		cache.Add(key, i)
		// A second reference is what promotes it.
		cache.Get(key)
		promoted[key] = true
	}

	for i := range capacity * 4 {
		cache.Add(fmt.Sprintf("x%d", i), i)
	}

	for _, key := range cache.Keys() {
		if promoted[key] {
			promotedRetained++
			continue
		}
		freshRetained++
	}
	return promotedRetained, freshRetained
}

// TestQ3RetentionUnderContention asserts how the capacity divides when both
// groups are competing for it.
func TestQ3RetentionUnderContention(t *testing.T) {
	rows := []struct {
		capacity      int
		wantPromoted  int
		wantFreshKept int
	}{
		{2, 1, 1},
		{3, 2, 1},
		{4, 3, 1},
		{8, 6, 2},
		{16, 12, 4},
		{32, 24, 8},
		{100, 75, 25},
	}

	for _, v := range versions() {
		for _, row := range rows {
			cache := newTwoQueueOfSize(t, v, row.capacity)
			promoted, fresh := saturateAndFlood(t, cache, row.capacity)

			if promoted != row.wantPromoted {
				t.Errorf("%s: at capacity %d, %d twice-referenced entries survived the flood, want %d",
					v.name, row.capacity, promoted, row.wantPromoted)
			}
			if fresh != row.wantFreshKept {
				t.Errorf("%s: at capacity %d, %d single-reference entries remained, want %d",
					v.name, row.capacity, fresh, row.wantFreshKept)
			}
			if got := cache.Len(); got != row.capacity {
				t.Errorf("%s: at capacity %d, Len is %d after the flood, want the cache full", v.name, row.capacity, got)
			}
		}
	}
}

// TestQ4RecentRatioMovesTheDivision asserts that the first ratio is what
// decides how much of the capacity a flood can take.
func TestQ4RecentRatioMovesTheDivision(t *testing.T) {
	const capacity = 16
	rows := []struct {
		ratio        float64
		wantPromoted int
	}{
		{0, 15},
		{0.25, 12},
		{0.5, 8},
		{1.0, 0},
	}

	for _, v := range versions() {
		for _, row := range rows {
			cache := newTwoQueueWithRatio(t, v, capacity, row.ratio)
			promoted, _ := saturateAndFlood(t, cache, capacity)

			if promoted != row.wantPromoted {
				t.Errorf("%s: at capacity %d with recent ratio %v, %d twice-referenced entries survived, want %d",
					v.name, capacity, row.ratio, promoted, row.wantPromoted)
			}
		}
	}
}

// TestQ5TheFloorIsAtLeastOne pins the term that stops a flood from being shut
// out entirely.
//
// At a recent ratio of zero the product is exactly zero under every rounding,
// and one single-reference entry survives rather than none — so something has
// to lift it. At capacity 3 the same number comes out, whether or not this term
// is what produces it.
func TestQ5TheFloorIsAtLeastOne(t *testing.T) {
	for _, v := range versions() {
		atZeroRatio := newTwoQueueWithRatio(t, v, 16, 0)
		promoted, fresh := saturateAndFlood(t, atZeroRatio, 16)
		if fresh != 1 {
			t.Errorf("%s: at recent ratio 0, %d single-reference entries survived, want exactly 1", v.name, fresh)
		}
		if promoted != 15 {
			t.Errorf("%s: at recent ratio 0, %d twice-referenced entries survived, want 15", v.name, promoted)
		}

		atCapacityThree := newTwoQueueOfSize(t, v, 3)
		promoted, fresh = saturateAndFlood(t, atCapacityThree, 3)
		if fresh != 1 {
			t.Errorf("%s: at capacity 3, %d single-reference entries survived, want exactly 1", v.name, fresh)
		}
		if promoted != 2 {
			t.Errorf("%s: at capacity 3, %d twice-referenced entries survived, want 2", v.name, promoted)
		}
	}
}

// TestQ6TheRelationIsAFloorNotAPartition asserts what a cache does when only
// one group exists.
//
// An implementation that reserved the capacity rigidly between the two groups
// would reproduce every contention row above and fail here, holding one
// single-reference entry in a cache with room for four. The division is a floor
// on what survives pressure, not a ceiling on what may be resident.
func TestQ6TheRelationIsAFloorNotAPartition(t *testing.T) {
	for _, v := range versions() {
		for _, capacity := range []int{3, 4} {
			cache := newTwoQueueOfSize(t, v, capacity)
			for i := range capacity {
				cache.Add(fmt.Sprintf("s%d", i), i)
			}
			if got := cache.Len(); got != capacity {
				t.Errorf("%s: a capacity-%d cache holding only single-reference keys holds %d of them, want %d",
					v.name, capacity, got, capacity)
			}
			for i := range capacity {
				if !cache.Contains(fmt.Sprintf("s%d", i)) {
					t.Errorf("%s: a capacity-%d cache dropped s%d with room to spare", v.name, capacity, i)
				}
			}
		}
	}
}

// TestQ7EvictionIsImmediateAndTotal asserts that an evicted entry is gone from
// every instrument, on the very next call.
//
// This type has no eviction callback, so a caller learns about a departure only
// by asking — which makes "asking straight away" the thing to check. An
// implementation that evicted lazily, tidying up on some later call, would
// answer correctly to everything asked a moment later and fail here.
func TestQ7EvictionIsImmediateAndTotal(t *testing.T) {
	for _, v := range versions() {
		cache := newTwoQueueOfSize(t, v, 2)
		cache.Add("doomed", "value")
		cache.Add("b", 2)
		cache.Add("c", 3) // evicts doomed

		if got := cache.Len(); got != 2 {
			t.Errorf("%s: Len is %d immediately after an eviction, want 2", v.name, got)
		}
		if cache.Contains("doomed") {
			t.Errorf("%s: Contains reports the evicted key present on the next call", v.name)
		}
		if _, ok := cache.Get("doomed"); ok {
			t.Errorf("%s: Get returns the evicted key on the next call", v.name)
		}
		if _, ok := cache.Peek("doomed"); ok {
			t.Errorf("%s: Peek returns the evicted key on the next call", v.name)
		}
		for _, key := range cache.Keys() {
			if key == "doomed" {
				t.Errorf("%s: Keys still lists the evicted key", v.name)
			}
		}
		for _, value := range cache.Values() {
			if value == "value" {
				t.Errorf("%s: Values still lists the evicted entry's value", v.name)
			}
		}

		// And the bound holds across a long mixed workload.
		for _, capacity := range []int{2, 3, 8} {
			mixed := newTwoQueueOfSize(t, v, capacity)
			for step := range 300 {
				key := fmt.Sprintf("k%d", step%(capacity*4))
				switch step % 4 {
				case 0, 1:
					mixed.Add(key, step)
				case 2:
					mixed.Get(key)
				case 3:
					mixed.Remove(key)
				}
				if got := mixed.Len(); got > capacity {
					t.Fatalf("%s: Len is %d after step %d, exceeding capacity %d", v.name, got, step, capacity)
				}
			}
		}
	}
}

// promoteInto adds a key and references it a second time, so it enters the
// twice-referenced group.
func promoteInto(cache twoQueueUnderTest, key string, value any) {
	cache.Add(key, value)
	cache.Get(key)
}

// TestQ8ResizePreservesPromotion asserts that shrinking sheds by the same rule
// pressure does, and that what survives goes on behaving as promoted.
func TestQ8ResizePreservesPromotion(t *testing.T) {
	for _, v := range versions() {
		cache := newTwoQueueOfSize(t, v, 8)
		for i := range 3 {
			promoteInto(cache, fmt.Sprintf("p%d", i), i)
		}
		for i := range 3 {
			cache.Add(fmt.Sprintf("s%d", i), i)
		}
		assertTwoQueueKeys(t, v.name+" before the resize", cache, "p0", "p1", "p2", "s0", "s1", "s2")

		if removed := cache.Resize(4); removed != 2 {
			t.Errorf("%s: Resize(4) from six entries returned %d, want 2", v.name, removed)
		}
		assertTwoQueueKeys(t, v.name+" after Resize(4)", cache, "p0", "p1", "p2", "s2")

		// Promotion survived: a flood cannot dislodge the three promoted keys.
		for i := range 8 {
			cache.Add(fmt.Sprintf("x%d", i), i)
		}
		assertTwoQueueKeys(t, v.name+" after a flood of eight", cache, "p0", "p1", "p2", "x7")
	}
}

// TestQ9PurgeForgetsPromotion asserts that a purge discards what the cache knew
// about its entries, not only the entries.
func TestQ9PurgeForgetsPromotion(t *testing.T) {
	for _, v := range versions() {
		cache := newTwoQueueOfSize(t, v, 4)
		promoteInto(cache, "formerly-promoted", 1)
		cache.Purge()

		if got := cache.Len(); got != 0 {
			t.Fatalf("%s: Len is %d after a purge, want 0", v.name, got)
		}

		cache.Add("formerly-promoted", 1)
		cache.Add("never-seen", 2)
		for i := range 8 {
			cache.Add(fmt.Sprintf("x%d", i), i)
		}

		if cache.Contains("formerly-promoted") {
			t.Errorf("%s: a re-added formerly-promoted key survived a flood; the purge did not forget its promotion", v.name)
		}
		if cache.Contains("never-seen") {
			t.Errorf("%s: a never-seen key survived a flood, so this comparison measured nothing", v.name)
		}
	}
}

// TestQ10ReadmissionIsTreatedAsNew asserts that a key the cache once held and
// evicted comes back as a stranger.
//
// This is a negative result reproduced, not a feature: nothing measured of the
// replaced library distinguished a readmitted key from a new one, across
// several capacities, intervening traffic and second-ratio values. The key slice
// is the sharper of the two instruments, because it reads out the group
// directly rather than inferring it from survival.
func TestQ10ReadmissionIsTreatedAsNew(t *testing.T) {
	for _, v := range versions() {
		for _, capacity := range []int{8, 16} {
			cache := newTwoQueueOfSize(t, v, capacity)

			cache.Add("returning", "first")
			for i := range capacity * 4 {
				cache.Add(fmt.Sprintf("flood%d", i), i)
			}
			if cache.Contains("returning") {
				t.Fatalf("%s: at capacity %d the subject was never evicted, so readmission was not tested", v.name, capacity)
			}

			cache.Purge()

			// Two strangers and one returning key, added in a known order. If
			// readmission carried any memory, the returning key would land in
			// the other group and the slice would say so.
			cache.Add("stranger-before", 1)
			cache.Add("returning", "second")
			cache.Add("stranger-after", 2)
			assertTwoQueueKeys(t, fmt.Sprintf("%s: readmission at capacity %d", v.name, capacity),
				cache, "stranger-before", "returning", "stranger-after")

			// And it survives pressure exactly as a stranger does.
			for i := range capacity * 4 {
				cache.Add(fmt.Sprintf("second-flood%d", i), i)
			}
			if cache.Contains("returning") {
				t.Errorf("%s: at capacity %d a readmitted key outlived the flood a new key does not survive", v.name, capacity)
			}
		}
	}
}

// TestQ10RemoveThenReAddEntersAsNew is the same claim for the other way out of
// the cache.
//
// A removed key was not exercised against promotion state, so this is a ruling
// rather than a measurement: leaving by eviction, by removal and by purge all
// answer the same way, because three exits that disagree is a distinction
// nothing supports.
func TestQ10RemoveThenReAddEntersAsNew(t *testing.T) {
	for _, v := range versions() {
		cache := newTwoQueueOfSize(t, v, 4)
		promoteInto(cache, "removed", 1)
		cache.Remove("removed")

		cache.Add("removed", 2)
		cache.Add("stranger", 3)
		// Both are single-reference now, so both sit in the second group in
		// insertion order.
		assertTwoQueueKeys(t, v.name+" after remove and re-add", cache, "removed", "stranger")

		for i := range 8 {
			cache.Add(fmt.Sprintf("x%d", i), i)
		}
		if cache.Contains("removed") {
			t.Errorf("%s: a removed-then-re-added key kept its promotion", v.name)
		}
	}
}

// TestQ12ReadsAndWritesFollowTheSharedTables asserts that everything this
// ticket does not override behaves as it does on the other cache type.
//
// These are not restatements of the other type's tests: this type had no bodies
// when those ran, so without this nothing ever checks that a stored nil is
// reported present here, or that Add over a present key replaces the value.
func TestQ12ReadsAndWritesFollowTheSharedTables(t *testing.T) {
	for _, v := range versions() {
		fresh := newTwoQueueOfSize(t, v, 8)
		if got := fresh.Len(); got != 0 {
			t.Errorf("%s: a fresh two-queue cache has Len %d, want 0", v.name, got)
		}
		if value, ok := fresh.Get("nothing"); ok || value != nil {
			t.Errorf("%s: Get on a fresh two-queue cache = (%v, %v), want (nil, false)", v.name, value, ok)
		}
		if value, ok := fresh.Peek("nothing"); ok || value != nil {
			t.Errorf("%s: Peek on a fresh two-queue cache = (%v, %v), want (nil, false)", v.name, value, ok)
		}
		if fresh.Contains("nothing") {
			t.Errorf("%s: Contains on a fresh two-queue cache reported a key present", v.name)
		}
		// Removing what is not there changes nothing and says nothing.
		if recovered, panicked := recoverFrom(func() { fresh.Remove("nothing") }); panicked {
			t.Errorf("%s: Remove of an absent key panicked with %v", v.name, recovered)
		}

		cache := newTwoQueueOfSize(t, v, 8)
		cache.Add("k", "first")
		cache.Add("k", "second")
		if value, ok := cache.Peek("k"); !ok || value != "second" {
			t.Errorf("%s: Add over a present key left %v, want the replacement value", v.name, value)
		}
		if got := cache.Len(); got != 1 {
			t.Errorf("%s: Len is %d after adding one key twice, want 1", v.name, got)
		}

		cache.Add("holds-nil", nil)
		if value, ok := cache.Get("holds-nil"); !ok || value != nil {
			t.Errorf("%s: Get of a stored nil = (%v, %v), want (nil, true)", v.name, value, ok)
		}
		if !cache.Contains("holds-nil") {
			t.Errorf("%s: a stored nil is reported absent", v.name)
		}
		if got := cache.Len(); got != 2 {
			t.Errorf("%s: Len is %d with a stored nil among two entries, want 2", v.name, got)
		}

		// Values by identity, not copied.
		original := []int{1, 2, 3}
		cache.Add("sliced", original)
		back, _ := cache.Get("sliced")
		back.([]int)[0] = 99
		if original[0] != 99 {
			t.Errorf("%s: the two-queue cache copied a stored slice", v.name)
		}

		// Purge leaves it usable.
		cache.Purge()
		if got := cache.Len(); got != 0 {
			t.Errorf("%s: Len is %d after Purge, want 0", v.name, got)
		}
		cache.Add("after-purge", 9)
		if value, ok := cache.Get("after-purge"); !ok || value != 9 {
			t.Errorf("%s: the two-queue cache did not store normally after Purge", v.name)
		}
	}
}

// TestQ13SliceRules asserts the slice guarantees on this type: a fresh
// independent slice per call, empty-non-nil when empty, and index-aligned with
// each other in the two-group order.
func TestQ13SliceRules(t *testing.T) {
	for _, v := range versions() {
		empty := newTwoQueueOfSize(t, v, 8)
		if keys := empty.Keys(); keys == nil || len(keys) != 0 {
			t.Errorf("%s: Keys on an empty two-queue cache = %#v, want an empty non-nil slice", v.name, keys)
		}
		if values := empty.Values(); values == nil || len(values) != 0 {
			t.Errorf("%s: Values on an empty two-queue cache = %#v, want an empty non-nil slice", v.name, values)
		}

		cache := newTwoQueueOfSize(t, v, 8)
		promoteInto(cache, "p0", "promoted-value")
		cache.Add("s0", "single-value")
		cache.Add("s1", "another-value")

		keys := cache.Keys()
		values := cache.Values()
		if len(keys) != len(values) {
			t.Fatalf("%s: %d keys and %d values, want equal counts", v.name, len(keys), len(values))
		}
		// The promoted entry comes first, which is the ordering this type
		// overrides the shared tables with.
		assertTwoQueueKeys(t, v.name+" two-group order", cache, "p0", "s0", "s1")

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

		for i := range keys {
			keys[i] = "overwritten"
			values[i] = "overwritten"
		}
		assertTwoQueueKeys(t, v.name+" after the caller scribbled on a returned slice", cache, "p0", "s0", "s1")
		for _, later := range cache.Values() {
			if later == "overwritten" {
				t.Errorf("%s: a later Values call sees what the caller wrote into an earlier one", v.name)
			}
		}
	}
}

// TestQ14TwoQueueConcurrentUseIsSafe runs the same mixed-operation harness the
// other cache type gets, at the same figures, against a shared two-queue cache.
//
// This type is required safe by ruling rather than by measurement, and the
// reason is what happens when it is not: the whole-module benchmark drives it
// under eight goroutines, and an unsynchronised map there does not race
// quietly — it takes the process down with a fatal error no recover catches.
func TestQ14TwoQueueConcurrentUseIsSafe(t *testing.T) {
	for _, v := range versions() {
		cache := newTwoQueueOfSize(t, v, 64)

		finished := returnsPromptly(func() {
			var wg sync.WaitGroup
			for worker := range concurrencyGoroutines {
				wg.Add(1)
				go func() {
					defer wg.Done()
					driveTwoQueueConcurrently(cache, worker)
				}()
			}
			wg.Wait()
		})
		if !finished {
			t.Errorf("%s: the concurrent workload did not finish; the two-queue cache deadlocked", v.name)
		}
	}
}

// driveTwoQueueConcurrently is the shared workload over the method set this
// type carries. It mirrors the other harness operation for operation, minus the
// methods this type does not have.
func driveTwoQueueConcurrently(cache twoQueueUnderTest, worker int) {
	for i := range concurrencyOperations {
		key := fmt.Sprintf("k%d", (worker*7+i)%128)

		switch i % 13 {
		case 0, 1, 2:
			cache.Add(key, i)
		case 3, 4, 5:
			cache.Get(key)
		case 6:
			cache.Peek(key)
		case 7:
			cache.Contains(key)
		case 8, 9:
			cache.Len()
		case 10:
			cache.Remove(key)
		case 11:
			cache.Resize(32 + i%64)
		case 12:
			cache.Keys()
			cache.Values()
			if i%(concurrencyOperations/4) == 0 {
				cache.Purge()
			}
		}
	}
}
