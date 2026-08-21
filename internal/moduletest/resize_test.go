package moduletest

import (
	"fmt"
	"sync"
	"testing"
)

// resizeGrid is the recorded behaviour of Resize, written as literal expected
// values.
//
// Literal, and not recomputed from the implementation: a table that derived its
// expectations the same way the code derives its answers would agree with the
// code by construction and disagree with the record silently.
var resizeGrid = []struct {
	occupancy   int
	size        int
	wantRemoved int
	wantLen     int
}{
	{3, 5, 0, 3},
	{3, 3, 0, 3},
	{3, 2, 1, 2},
	{3, 1, 2, 1},
	{3, 0, 3, 0},
	{3, -2, 3, 0},
	{1, 0, 1, 0},
	{1, -2, 1, 0},
	{0, -2, 0, 0},
	{4, -5, 4, 0},
}

// fillCache stores n distinct entries, so a grid row starts from the occupancy
// it names.
func fillCache(cache cacheUnderTest, n int) {
	for i := range n {
		cache.Add(fmt.Sprintf("k%d", i), i)
	}
}

// TestZ1ResizeGrid walks the grid on the top-level LRU cache in both versions.
//
// The returned count is how many entries THIS CALL removed, which is what the
// method name promises and what a caller would guess. It is a deliberate
// divergence from the replaced library, which returned the occupancy minus the
// requested size floored at zero — an arithmetic that happens to equal the
// removal count at every non-negative size and detaches from it below zero,
// where it would claim to have removed entries that were never there.
func TestZ1ResizeGrid(t *testing.T) {
	for _, v := range versions() {
		for _, row := range resizeGrid {
			cache := newCacheOfSize(t, v, 8)
			fillCache(cache, row.occupancy)

			if got := cache.Len(); got != row.occupancy {
				t.Fatalf("%s: could not reach occupancy %d, Len is %d", v.name, row.occupancy, got)
			}

			removed := cache.Resize(row.size)
			if removed != row.wantRemoved {
				t.Errorf("%s: at occupancy %d, Resize(%d) returned %d, want %d",
					v.name, row.occupancy, row.size, removed, row.wantRemoved)
			}
			if got := cache.Len(); got != row.wantLen {
				t.Errorf("%s: at occupancy %d, Resize(%d) left Len at %d, want %d",
					v.name, row.occupancy, row.size, got, row.wantLen)
			}
		}
	}
}

// TestZ2NegativeSizesReportOnlyWhatLeft is the half of the grid where this
// module and the one it replaces give different answers, stated on its own
// because it is the reason for the divergence.
//
// At occupancy zero, Resize(-2) removed nothing and says so. The replaced
// library's arithmetic said 2.
func TestZ2NegativeSizesReportOnlyWhatLeft(t *testing.T) {
	for _, v := range versions() {
		negative := []struct {
			occupancy   int
			size        int
			wantRemoved int
		}{
			{0, -2, 0},
			{1, -2, 1},
			{3, -2, 3},
			{4, -5, 4},
		}
		for _, row := range negative {
			cache := newCacheOfSize(t, v, 8)
			fillCache(cache, row.occupancy)

			removed := cache.Resize(row.size)
			if removed != row.wantRemoved {
				t.Errorf("%s: at occupancy %d, Resize(%d) returned %d, want %d — the count is what left, not what the arithmetic allows",
					v.name, row.occupancy, row.size, removed, row.wantRemoved)
			}
			if got := cache.Len(); got != 0 {
				t.Errorf("%s: at occupancy %d, Resize(%d) left Len at %d, want 0",
					v.name, row.occupancy, row.size, got)
			}
		}
	}
}

// TestZ3DegenerateCapacityDiscardsSilently asserts the state that looks like an
// oversight and is not.
//
// A cache resized to zero or below takes writes and keeps nothing. It is
// reachable only through Resize — every constructor rejects a non-positive size
// — which is exactly why a guard here suggests itself, and exactly why the
// absence of one has to be tested rather than left to a reader's judgement.
//
// All three write paths answer the same way. Only Add was measured in this
// state; extending it to the other two is this module's ruling, made because
// three ways of writing that disagree in one degenerate state is a distinction
// nothing supports and every caller trips over.
func TestZ3DegenerateCapacityDiscardsSilently(t *testing.T) {
	for _, v := range versions() {
		for _, size := range []int{0, -1, -7} {
			writes := []struct {
				name string
				// store performs one write and reports the eviction flag it
				// returned. All three report one, which is what makes them
				// comparable here.
				store func(c cacheUnderTest) (evicted bool)
			}{
				{"Add", func(c cacheUnderTest) bool { return c.Add("discarded", 1) }},
				{"ContainsOrAdd", func(c cacheUnderTest) bool {
					ok, evicted := c.ContainsOrAdd("discarded", 1)
					if ok {
						t.Errorf("%s: ContainsOrAdd at capacity %d reported the key present", v.name, size)
					}
					return evicted
				}},
				{"PeekOrAdd", func(c cacheUnderTest) bool {
					previous, ok, evicted := c.PeekOrAdd("discarded", 1)
					if ok {
						t.Errorf("%s: PeekOrAdd at capacity %d reported the key present", v.name, size)
					}
					if previous != nil {
						t.Errorf("%s: PeekOrAdd at capacity %d returned a previous value %v, want the zero value", v.name, size, previous)
					}
					return evicted
				}},
			}

			for _, w := range writes {
				cache := newCacheOfSize(t, v, 8)
				fillCache(cache, 3)
				cache.Resize(size)

				recovered, panicked := recoverFrom(func() {
					if evicted := w.store(cache); !evicted {
						t.Errorf("%s: %s at capacity %d reported no eviction, want true", v.name, w.name, size)
					}
				})
				if panicked {
					t.Errorf("%s: %s at capacity %d panicked with %v; the discard is silent", v.name, w.name, size, recovered)
					continue
				}

				if got := cache.Len(); got != 0 {
					t.Errorf("%s: after %s at capacity %d, Len is %d, want 0", v.name, w.name, size, got)
				}
				if keys := cache.Keys(); len(keys) != 0 {
					t.Errorf("%s: after %s at capacity %d, keys are %v, want empty", v.name, w.name, size, keys)
				}
				if _, ok := cache.Get("discarded"); ok {
					t.Errorf("%s: after %s at capacity %d, the key came back", v.name, w.name, size)
				}
			}
		}
	}
}

// TestZ4ShrinkDropsOldestAndGrowingRestoresNothing asserts what survives.
//
// The second half is the one worth stating: a cache that grew back is not a
// cache that undid the shrink. Entries removed to fit are gone, and the
// survivors keep their relative order.
func TestZ4ShrinkDropsOldestAndGrowingRestoresNothing(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)
		cache.Add("a", 1)
		cache.Add("b", 2)
		cache.Add("c", 3)
		cache.Add("d", 4)
		// Using a makes it the most recent, so the order is not insertion order
		// and a shrink that dropped by insertion order would be visible.
		cache.Get("a")
		assertKeys(t, v.name+" before the shrink", cache, "b", "c", "d", "a")

		if removed := cache.Resize(3); removed != 1 {
			t.Errorf("%s: Resize(3) from four entries returned %d, want 1", v.name, removed)
		}
		assertKeys(t, v.name+" after Resize(3)", cache, "c", "d", "a")

		if removed := cache.Resize(8); removed != 0 {
			t.Errorf("%s: Resize(8) returned %d, want 0 — growing removes nothing", v.name, removed)
		}
		assertKeys(t, v.name+" after growing back to 8", cache, "c", "d", "a")
	}
}

// TestZ6TwoQueueResizeContract is the same return contract on the two-queue
// type. It cannot run yet: reaching the occupancies the grid names takes
// successful Add calls, and that type's Add has no body.
func TestZ6TwoQueueResizeContract(t *testing.T) {
	t.Skip("links-licensing-c0ce.21 un-skips this as part of its Q15: the grid is indexed by occupancy, and this type cannot hold entries yet")

	for _, v := range versions() {
		for _, row := range resizeGrid {
			built := v.newTwoQueue(8)
			if built.err != nil {
				t.Fatalf("%s: constructing a two-queue cache: %v", v.name, built.err)
			}
			cache := built.cache
			for i := range row.occupancy {
				cache.Add(fmt.Sprintf("k%d", i), i)
			}

			removed := cache.Resize(row.size)
			if removed != row.wantRemoved {
				t.Errorf("%s: at occupancy %d, two-queue Resize(%d) returned %d, want %d",
					v.name, row.occupancy, row.size, removed, row.wantRemoved)
			}
			if got := cache.Len(); got != row.wantLen {
				t.Errorf("%s: at occupancy %d, two-queue Resize(%d) left Len at %d, want %d",
					v.name, row.occupancy, row.size, got, row.wantLen)
			}
		}
	}
}

// TestZ7TwoQueueDegenerateCapacity is the degenerate state on the two-queue
// type: the same silence, minus the one part this type cannot express.
//
// Its Add returns nothing, so there is no eviction flag to assert here and none
// to invent. What holds is that the entry does not land and nothing complains.
func TestZ7TwoQueueDegenerateCapacity(t *testing.T) {
	t.Skip("links-licensing-c0ce.21 un-skips this as its Q15 and makes it pass: this type's Add has no body to discard a write from yet")

	for _, v := range versions() {
		for _, size := range []int{0, -1, -7} {
			built := v.newTwoQueue(8)
			if built.err != nil {
				t.Fatalf("%s: constructing a two-queue cache: %v", v.name, built.err)
			}
			cache := built.cache
			cache.Resize(size)

			if recovered, panicked := recoverFrom(func() { cache.Add("discarded", 1) }); panicked {
				t.Errorf("%s: two-queue Add at capacity %d panicked with %v; the discard is silent", v.name, size, recovered)
				continue
			}
			if got := cache.Len(); got != 0 {
				t.Errorf("%s: two-queue Len is %d at capacity %d, want 0", v.name, got, size)
			}
			if keys := cache.Keys(); len(keys) != 0 {
				t.Errorf("%s: two-queue keys are %v at capacity %d, want empty", v.name, keys, size)
			}
			if values := cache.Values(); len(values) != 0 {
				t.Errorf("%s: two-queue values are %v at capacity %d, want empty", v.name, values, size)
			}
			if _, ok := cache.Get("discarded"); ok {
				t.Errorf("%s: the key came back from a two-queue cache at capacity %d", v.name, size)
			}
		}
	}
}

// TestZ8ResizeUnderConcurrentUse puts Resize into the mixed workload.
//
// Resize mutates the capacity and removes entries, so it takes the same lock
// every other method takes. That is easy to miss precisely because the ownership
// split reads as though concurrency were somebody else's subject: the harness
// that would have caught an unsynchronised Resize ran before Resize existed.
func TestZ8ResizeUnderConcurrentUse(t *testing.T) {
	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 64)

		finished := returnsPromptly(func() {
			var wg sync.WaitGroup
			for worker := range concurrencyGoroutines {
				wg.Add(1)
				go func() {
					defer wg.Done()
					driveConcurrently(cache, worker)
				}()
			}
			// One more goroutine doing nothing but moving the capacity around
			// underneath the others, including through the degenerate state.
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range concurrencyOperations {
					cache.Resize(i%96 - 8)
				}
			}()
			wg.Wait()
		})
		if !finished {
			t.Errorf("%s: the workload did not finish with Resize in the mix; the cache deadlocked", v.name)
		}
	}
}
