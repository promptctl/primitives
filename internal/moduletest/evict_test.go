package moduletest

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
)

// watcher records what the eviction callback was told. It is guarded because
// links-licensing-c0ce.22 drives a cache with a live callback from several
// goroutines, and an unguarded recorder there would report a race in the test
// rather than in the module.
type watcher struct {
	mu     sync.Mutex
	keys   []any
	values []any
}

func (w *watcher) record(key, value any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.keys = append(w.keys, key)
	w.values = append(w.values, value)
}

func (w *watcher) seenKeys() []any {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]any(nil), w.keys...)
}

func (w *watcher) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.keys)
}

// watchedCache builds a cache of the given size with a recording callback.
func watchedCache(t *testing.T, v version, size int) (cacheUnderTest, *watcher) {
	t.Helper()
	seen := &watcher{}
	built := v.newCacheWithEvict(size, seen.record)
	if built.err != nil {
		t.Fatalf("%s: constructing a watched cache of size %d: %v", v.name, size, built.err)
	}
	return built.cache, seen
}

func assertSeenKeys(t *testing.T, label string, seen *watcher, want ...any) {
	t.Helper()
	got := seen.seenKeys()
	if len(got) != len(want) {
		t.Errorf("%s: callback saw %v, want %v", label, got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s: callback saw %v, want %v", label, got, want)
			return
		}
	}
}

// TestE1FiringTable walks every row of the firing table.
//
// The rows that matter most are the four that do NOT fire. A callback that
// announces an overwrite, or a Remove that removed nothing, is telling its
// caller that an entry left when none did — and a caller keeping its own index
// alongside the cache would then evict from that index something the cache
// still holds.
func TestE1FiringTable(t *testing.T) {
	for _, v := range versions() {
		rows := []struct {
			label     string
			arrange   func(c cacheUnderTest)
			act       func(c cacheUnderTest)
			wantSeen  []any
			cacheSize int
		}{
			{
				label:     "Add displacing an existing entry",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.Add("b", 2) },
				wantSeen:  []any{"a"},
				cacheSize: 1,
			},
			{
				label:     "Add over a key already present",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.Add("a", 2) },
				wantSeen:  nil,
				cacheSize: 1,
			},
			{
				label:     "ContainsOrAdd displacing an entry",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.ContainsOrAdd("b", 2) },
				wantSeen:  []any{"a"},
				cacheSize: 1,
			},
			{
				label:     "PeekOrAdd displacing an entry",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.PeekOrAdd("b", 2) },
				wantSeen:  []any{"a"},
				cacheSize: 1,
			},
			{
				label:     "Remove of a present key",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.Remove("a") },
				wantSeen:  []any{"a"},
				cacheSize: 4,
			},
			{
				label:     "Remove of an absent key",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.Remove("never-stored") },
				wantSeen:  nil,
				cacheSize: 4,
			},
			{
				label:     "RemoveOldest on a non-empty cache",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1); c.Add("b", 2) },
				act:       func(c cacheUnderTest) { c.RemoveOldest() },
				wantSeen:  []any{"a"},
				cacheSize: 4,
			},
			{
				label:     "Resize to a smaller size",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1); c.Add("b", 2); c.Add("c", 3) },
				act:       func(c cacheUnderTest) { c.Resize(1) },
				wantSeen:  []any{"a", "b"},
				cacheSize: 4,
			},
			{
				label:     "Resize that removes nothing",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1) },
				act:       func(c cacheUnderTest) { c.Resize(8) },
				wantSeen:  nil,
				cacheSize: 4,
			},
			{
				label:     "Purge on a non-empty cache",
				arrange:   func(c cacheUnderTest) { c.Add("a", 1); c.Add("b", 2) },
				act:       func(c cacheUnderTest) { c.Purge() },
				wantSeen:  []any{"a", "b"},
				cacheSize: 4,
			},
			{
				label:     "Purge on an empty cache",
				arrange:   func(c cacheUnderTest) {},
				act:       func(c cacheUnderTest) { c.Purge() },
				wantSeen:  nil,
				cacheSize: 4,
			},
		}

		for _, row := range rows {
			cache, seen := watchedCache(t, v, row.cacheSize)
			row.arrange(cache)
			if before := seen.count(); before != 0 {
				t.Fatalf("%s: %s — setup already fired the callback %d times", v.name, row.label, before)
			}
			row.act(cache)
			assertSeenKeys(t, v.name+": "+row.label, seen, row.wantSeen...)
		}
	}
}

// TestE2CallbackReceivesTheStoredValue asserts the callback is handed the entry
// itself, not a description of it.
func TestE2CallbackReceivesTheStoredValue(t *testing.T) {
	type box struct{ n int }

	for _, v := range versions() {
		var gotKey, gotValue any
		built := v.newCacheWithEvict(1, func(key, value any) { gotKey, gotValue = key, value })
		if built.err != nil {
			t.Fatalf("%s: constructing a watched cache: %v", v.name, built.err)
		}
		cache := built.cache

		stored := &box{n: 7}
		cache.Add("displaced", stored)
		cache.Add("replacement", "other")

		if gotKey != "displaced" {
			t.Errorf("%s: callback received key %v, want displaced", v.name, gotKey)
		}
		if gotValue != any(stored) {
			t.Errorf("%s: callback received a different pointer than was stored", v.name)
		}
	}
}

// TestE3RemovalIsCompleteBeforeTheCallbackRuns asserts the ordering a caller
// can see from inside the callback.
//
// Calling back before applying the removal is the reading of "notify me about
// this eviction" that occurs first, and it is observably different: a callback
// that consults the cache would see the entry it was told about still there,
// and a count one higher than the one that will be true a moment later.
func TestE3RemovalIsCompleteBeforeTheCallbackRuns(t *testing.T) {
	for _, v := range versions() {
		var cache cacheUnderTest
		var stillPresent bool
		var lenInside int
		var ran bool

		built := v.newCacheWithEvict(1, func(key, value any) {
			ran = true
			stillPresent = cache.Contains(key)
			lenInside = cache.Len()
		})
		if built.err != nil {
			t.Fatalf("%s: constructing a watched cache: %v", v.name, built.err)
		}
		cache = built.cache

		cache.Add("a", 1)
		cache.Add("b", 2)

		if !ran {
			t.Fatalf("%s: the callback never ran, so this asserts nothing", v.name)
		}
		if stillPresent {
			t.Errorf("%s: from inside the callback, the evicted key is still present", v.name)
		}
		if lenInside != 1 {
			t.Errorf("%s: from inside the callback, Len is %d, want 1 — the post-eviction count", v.name, lenInside)
		}
	}
}

// TestE4CallbackMayReenterTheCache is the condition that decides how the lock
// is held.
//
// Every method takes the mutex, and Go's mutex is not re-entrant, so a callback
// invoked while the lock is held could not make a single one of these calls —
// it would deadlock on the first. Each call is run with a deadline so that a
// wrong arrangement fails this test rather than hanging it.
func TestE4CallbackMayReenterTheCache(t *testing.T) {
	for _, v := range versions() {
		reentrant := []struct {
			name string
			call func(c cacheUnderTest)
		}{
			{"Len", func(c cacheUnderTest) { c.Len() }},
			{"Get", func(c cacheUnderTest) { c.Get("other") }},
			{"Keys", func(c cacheUnderTest) { c.Keys() }},
			{"Contains", func(c cacheUnderTest) { c.Contains("other") }},
			{"Add", func(c cacheUnderTest) { c.Add("from-callback", 1) }},
			{"Remove", func(c cacheUnderTest) { c.Remove("other") }},
			{"Purge", func(c cacheUnderTest) { c.Purge() }},
		}

		for _, r := range reentrant {
			var cache cacheUnderTest
			returned := false

			built := v.newCacheWithEvict(2, func(key, value any) {
				// A guard against unbounded recursion, not against deadlock:
				// a re-entrant Add can itself evict and re-enter.
				if returned {
					return
				}
				returned = true
				r.call(cache)
			})
			if built.err != nil {
				t.Fatalf("%s: constructing a watched cache: %v", v.name, built.err)
			}
			cache = built.cache
			cache.Add("a", 1)
			cache.Add("b", 2)

			finished := returnsPromptly(func() { cache.Add("c", 3) })
			if !finished {
				t.Errorf("%s: %s called from inside the eviction callback blocked; the callback is running under the lock", v.name, r.name)
			}
			if !returned {
				t.Errorf("%s: the callback never ran for the %s case", v.name, r.name)
			}
		}
	}
}

// TestE5CallbackPanicPropagatesAndLeavesTheCacheUsable asserts that the
// caller's own mistake is theirs, and costs them nothing else.
//
// The panic reaches the call that triggered it, and the cache behind it is
// intact and unlocked — which follows from the announcement happening after the
// lock is released, on a path a panic unwinds through.
func TestE5CallbackPanicPropagatesAndLeavesTheCacheUsable(t *testing.T) {
	for _, v := range versions() {
		explode := true
		built := v.newCacheWithEvict(1, func(key, value any) {
			if explode {
				panic("the caller's callback failed")
			}
		})
		if built.err != nil {
			t.Fatalf("%s: constructing a watched cache: %v", v.name, built.err)
		}
		cache := built.cache

		cache.Add("a", 1)
		recovered, panicked := recoverFrom(func() { cache.Add("b", 2) })
		if !panicked {
			t.Fatalf("%s: a panicking callback did not reach the call that triggered it", v.name)
		}
		if text := panicText(recovered); text != "the caller's callback failed" {
			t.Errorf("%s: the panic that surfaced was %q, want the callback's own", v.name, text)
		}

		// The cache is not damaged. Every method returns, including ones that
		// would trigger the callback again once it stops exploding.
		explode = false
		usable := []struct {
			name string
			call func()
		}{
			{"Len", func() { cache.Len() }},
			{"Get", func() { cache.Get("b") }},
			{"Keys", func() { cache.Keys() }},
			{"Values", func() { cache.Values() }},
			{"Add", func() { cache.Add("c", 3) }},
			{"Remove", func() { cache.Remove("c") }},
			{"Resize", func() { cache.Resize(4) }},
			{"Purge", func() { cache.Purge() }},
		}
		for _, u := range usable {
			if !returnsPromptly(u.call) {
				t.Errorf("%s: %s blocked after a callback panic; the instance is wedged", v.name, u.name)
			}
		}
	}
}

// TestE6EvictionOrderIsOldestFirstAndRepeatable asserts that the same setup
// produces the same sequence every time.
//
// Twelve repetitions, because "deterministic" is a claim about repeated runs
// and a single run cannot make it.
func TestE6EvictionOrderIsOldestFirstAndRepeatable(t *testing.T) {
	const entries = 12
	const repetitions = 12

	for _, v := range versions() {
		want := make([]any, 0, entries-1)
		for i := range entries - 1 {
			want = append(want, fmt.Sprintf("k%d", i))
		}

		for range repetitions {
			cache, seen := watchedCache(t, v, entries)
			for i := range entries {
				cache.Add(fmt.Sprintf("k%d", i), i)
			}
			cache.Resize(1)
			assertSeenKeys(t, v.name+" Resize(1) of twelve entries", seen, want...)
		}

		// The same claim for successive single evictions under a stream of
		// adds: each one takes the oldest, in insertion order.
		cache, seen := watchedCache(t, v, 2)
		for i := range 48 {
			cache.Add(fmt.Sprintf("s%d", i), i)
		}
		evictedInOrder := make([]any, 0, 46)
		for i := range 46 {
			evictedInOrder = append(evictedInOrder, fmt.Sprintf("s%d", i))
		}
		assertSeenKeys(t, v.name+" 48 adds into a size-2 cache", seen, evictedInOrder...)
	}
}

// TestE7InvocationCountMatchesRemovals walks a series chosen to cross a
// plausible internal batch boundary. Nothing here is expected to change at
// sixteen; the series exists so that a change there would be caught rather than
// assumed absent.
func TestE7InvocationCountMatchesRemovals(t *testing.T) {
	for _, removals := range []int{1, 15, 16, 17, 33, 64} {
		for _, v := range versions() {
			const capacity = 128
			cache, seen := watchedCache(t, v, capacity)
			for i := range capacity {
				cache.Add(fmt.Sprintf("k%d", i), i)
			}

			cache.Resize(capacity - removals)

			if got := seen.count(); got != removals {
				t.Errorf("%s: a Resize removing %d entries fired the callback %d times", v.name, removals, got)
				continue
			}
			// And in order, oldest first.
			for i, key := range seen.seenKeys() {
				if want := fmt.Sprintf("k%d", i); key != want {
					t.Errorf("%s: with %d removals, callback %d saw %v, want %v", v.name, removals, i, key, want)
					break
				}
			}
		}
	}
}

// TestE8PurgeFiresOncePerEntry asserts the count and the membership of what a
// purge announces, and deliberately not the sequence.
//
// The order a purge announces in is not part of this module's contract. This
// implementation's order happens to be deterministic — that is recorded in
// PROVENANCE-ATTESTATIONS.md as an observable difference — but asserting it
// here would pin a property nobody promised and hand the next agent a test that
// has to be rewritten the first time the internals move.
func TestE8PurgeFiresOncePerEntry(t *testing.T) {
	const entries = 12
	const repetitions = 12

	for _, v := range versions() {
		for range repetitions {
			cache, seen := watchedCache(t, v, entries)
			for i := range entries {
				cache.Add(fmt.Sprintf("k%d", i), i)
			}
			cache.Purge()

			if got := seen.count(); got != entries {
				t.Errorf("%s: purging %d entries fired the callback %d times", v.name, entries, got)
				continue
			}

			// Membership as a set: every entry announced exactly once, in
			// whatever sequence. Both sides are sorted the same way, so the
			// comparison says nothing about order.
			got := make([]string, 0, entries)
			for _, key := range seen.seenKeys() {
				got = append(got, key.(string))
			}
			want := make([]string, 0, entries)
			for i := range entries {
				want = append(want, fmt.Sprintf("k%d", i))
			}
			sort.Strings(got)
			sort.Strings(want)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("%s: purge announced %v, want each of the twelve keys exactly once", v.name, got)
			}
		}
	}
}

// TestE9NilCallbackIsSilent asserts that a cache built without a callback still
// evicts, and says nothing about it.
func TestE9NilCallbackIsSilent(t *testing.T) {
	for _, v := range versions() {
		built := v.newCacheWithEvict(2, nil)
		if built.err != nil {
			t.Fatalf("%s: constructing a cache with a nil callback: %v", v.name, built.err)
		}
		cache := built.cache

		exercise := func() {
			cache.Add("a", 1)
			cache.Add("b", 2)
			cache.Add("c", 3) // evicts
			cache.Remove("b")
			cache.Add("d", 4)
			cache.Resize(1) // evicts
			cache.Purge()   // evicts
		}
		if recovered, panicked := recoverFrom(exercise); panicked {
			t.Errorf("%s: evicting with a nil callback panicked with %v", v.name, recovered)
			continue
		}
		if got := cache.Len(); got != 0 {
			t.Errorf("%s: Len is %d after a purge, want 0 — the evictions did happen", v.name, got)
		}
	}
}

// TestE10DegenerateCapacityFiresWithTheDiscardedPair is the row the firing
// table leaves out.
//
// After a resize to zero or below, a write reports an eviction while the
// INCOMING entry is what gets discarded. Whether the callback fires there was
// never measured and both answers were defensible. It fires, with the pair just
// offered, so that no write reports an eviction without a matching call — the
// flag and the channel say the same thing or one of them is lying.
func TestE10DegenerateCapacityFiresWithTheDiscardedPair(t *testing.T) {
	for _, v := range versions() {
		for _, size := range []int{0, -3} {
			writes := []struct {
				name  string
				store func(c cacheUnderTest) bool
			}{
				{"Add", func(c cacheUnderTest) bool { return c.Add("offered", "value") }},
				{"ContainsOrAdd", func(c cacheUnderTest) bool {
					_, evicted := c.ContainsOrAdd("offered", "value")
					return evicted
				}},
				{"PeekOrAdd", func(c cacheUnderTest) bool {
					_, _, evicted := c.PeekOrAdd("offered", "value")
					return evicted
				}},
			}

			for _, w := range writes {
				cache, seen := watchedCache(t, v, 4)
				cache.Resize(size)
				// The resize itself announced nothing: the cache was empty.
				if got := seen.count(); got != 0 {
					t.Fatalf("%s: resizing an empty cache to %d fired the callback %d times", v.name, size, got)
				}

				if evicted := w.store(cache); !evicted {
					t.Errorf("%s: %s at capacity %d reported no eviction", v.name, w.name, size)
				}
				if got := seen.count(); got != 1 {
					t.Errorf("%s: %s at capacity %d fired the callback %d times, want exactly 1", v.name, w.name, size, got)
					continue
				}
				assertSeenKeys(t, fmt.Sprintf("%s: %s at capacity %d", v.name, w.name, size), seen, "offered")
			}
		}
	}
}

// TestE11CallbackSurvivesConcurrentUse drives a cache with a live callback from
// several goroutines at once.
//
// This is what makes the released-lock window an asserted choice rather than a
// hope. Under `-race` it catches a callback invoked from inside the critical
// section (which would deadlock the moment it re-entered) and any state the
// announcement path touches without protection.
//
// The whole-module re-run at links-licensing-c0ce.22 drives the identical
// harness with both top-level types.
func TestE11CallbackSurvivesConcurrentUse(t *testing.T) {
	for _, v := range versions() {
		seen := &watcher{}
		built := v.newCacheWithEvict(64, seen.record)
		if built.err != nil {
			t.Fatalf("%s: constructing a watched cache: %v", v.name, built.err)
		}
		cache := built.cache

		finished := returnsPromptly(func() {
			var wg sync.WaitGroup
			for worker := range concurrencyGoroutines {
				wg.Add(1)
				go func() {
					defer wg.Done()
					driveConcurrently(cache, worker)
				}()
			}
			wg.Wait()
		})
		if !finished {
			t.Errorf("%s: the workload did not finish with a live callback; the callback is running under the lock", v.name)
		}
		if seen.count() == 0 {
			t.Errorf("%s: the callback never fired across the whole workload, so this measured nothing", v.name)
		}
	}
}
