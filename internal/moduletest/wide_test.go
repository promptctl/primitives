package moduletest

import (
	"fmt"
	"testing"
)

// The two conditions this ticket writes rather than re-runs.
//
// A condition that scopes itself carries that scope wherever it runs. Running
// it again makes it true again; it does not make it broad. Both claims below
// are wider than any condition that came before them, so both are stated fresh
// in their own words rather than discharged by re-running a narrower one.

// TestW1PostPanicResidueOverTheFullMethodSet asserts that a panic leaves the
// instance usable — over EVERY method the type carries, not the seven that
// existed when the ruling was written.
//
// The earlier condition is scoped to those seven and stays scoped no matter how
// often it runs, so without this one a module that answers on Get and blocks on
// Len passes the entire acceptance set. That split is the exact failure the
// ruling exists to prevent, and it would be invisible: nothing fails, because
// nothing asks.
func TestW1PostPanicResidueOverTheFullMethodSet(t *testing.T) {
	poison := []int{1, 2, 3}

	for _, v := range versions() {
		cache := newCacheOfSize(t, v, 8)

		// Some ordinary entries first, so that "Len is unchanged" has a number
		// to be unchanged from and is not trivially zero.
		for i := range 3 {
			cache.Add(fmt.Sprintf("ordinary%d", i), i)
		}
		lenBefore := cache.Len()
		keysBefore := cache.Keys()

		if _, panicked := recoverFrom(func() { cache.Add(poison, "never lands") }); !panicked {
			t.Fatalf("%s: the poisoning call did not panic, so this asserts nothing", v.name)
		}

		// The failed call left nothing behind. Keys is the one instrument that
		// can answer this: any lookup taking the poisoning key has to hash it,
		// and hashing it is the panic — so a Contains with that key panics
		// again rather than reporting absence, which the next block asserts.
		if got := cache.Len(); got != lenBefore {
			t.Errorf("%s: Len is %d after a failed write, was %d before it", v.name, got, lenBefore)
		}
		keysAfter := cache.Keys()
		if len(keysAfter) != len(keysBefore) {
			t.Errorf("%s: keys are %v after a failed write, were %v before it", v.name, keysAfter, keysBefore)
		}
		for _, key := range keysAfter {
			if slice, isSlice := key.([]int); isSlice {
				t.Errorf("%s: the poisoning key %v is in the cache; the failed write landed", v.name, slice)
			}
		}

		// A lookup that takes the poisoning key panics again rather than
		// reporting it absent. A pre-check that made it report false would
		// delete the panic the module is required to raise.
		if !panicsPromptly(func() { cache.Contains(poison) }) {
			t.Errorf("%s: Contains with the poisoning key did not panic again", v.name)
		}

		// Every method the type carries, driven with ordinary hashable keys.
		// All fourteen, because fourteen is the number the claim is about.
		full := []struct {
			name string
			call func()
		}{
			{"Add", func() { cache.Add("after", 1) }},
			{"Get", func() { cache.Get("after") }},
			{"Contains", func() { cache.Contains("after") }},
			{"Peek", func() { cache.Peek("after") }},
			{"ContainsOrAdd", func() { cache.ContainsOrAdd("also-after", 2) }},
			{"PeekOrAdd", func() { cache.PeekOrAdd("still-after", 3) }},
			{"Remove", func() { cache.Remove("after") }},
			{"RemoveOldest", func() { cache.RemoveOldest() }},
			{"GetOldest", func() { cache.GetOldest() }},
			{"Keys", func() { cache.Keys() }},
			{"Values", func() { cache.Values() }},
			{"Len", func() { cache.Len() }},
			{"Resize", func() { cache.Resize(16) }},
			{"Purge", func() { cache.Purge() }},
		}
		if len(full) != 14 {
			t.Fatalf("this condition drives %d methods; the type carries 14", len(full))
		}
		for _, m := range full {
			if !returnsPromptly(m.call) {
				t.Errorf("%s: %s did not return after an unhashable-key panic; the instance is blocking, not usable", v.name, m.name)
			}
		}

		// And the same claim for the two-queue type, over its ten.
		twoQueue := newTwoQueueOfSize(t, v, 8)
		twoQueue.Add("ordinary", 1)
		if _, panicked := recoverFrom(func() { twoQueue.Add(poison, "never lands") }); !panicked {
			t.Fatalf("%s: the two-queue poisoning call did not panic", v.name)
		}
		if got := twoQueue.Len(); got != 1 {
			t.Errorf("%s: two-queue Len is %d after a failed write, want 1", v.name, got)
		}

		twoQueueMethods := []struct {
			name string
			call func()
		}{
			{"Add", func() { twoQueue.Add("after", 1) }},
			{"Get", func() { twoQueue.Get("after") }},
			{"Contains", func() { twoQueue.Contains("after") }},
			{"Peek", func() { twoQueue.Peek("after") }},
			{"Remove", func() { twoQueue.Remove("after") }},
			{"Keys", func() { twoQueue.Keys() }},
			{"Values", func() { twoQueue.Values() }},
			{"Len", func() { twoQueue.Len() }},
			{"Resize", func() { twoQueue.Resize(16) }},
			{"Purge", func() { twoQueue.Purge() }},
		}
		if len(twoQueueMethods) != 10 {
			t.Fatalf("this condition drives %d two-queue methods; the type carries 10", len(twoQueueMethods))
		}
		for _, m := range twoQueueMethods {
			if !returnsPromptly(m.call) {
				t.Errorf("%s: two-queue %s did not return after an unhashable-key panic", v.name, m.name)
			}
		}
	}
}

// TestW2IndependenceIncludingCallbacks is the independence claim widened to
// cover the one channel that had no invocation path when it was first written.
//
// Two caches, each with its own eviction callback, driven interleaved. Neither
// disturbs the other's contents, counts, orderings — or callback invocations,
// which is the leg that has never run anywhere before this point. A shared
// package-level anything shows up here as one cache's evictions arriving at the
// other's callback.
func TestW2IndependenceIncludingCallbacks(t *testing.T) {
	const capacity = 3
	const overflow = 6

	for _, v := range versions() {
		firstSeen := &watcher{}
		secondSeen := &watcher{}

		firstBuilt := v.newCacheWithEvict(capacity, firstSeen.record)
		if firstBuilt.err != nil {
			t.Fatalf("%s: constructing the first cache: %v", v.name, firstBuilt.err)
		}
		secondBuilt := v.newCacheWithEvict(capacity, secondSeen.record)
		if secondBuilt.err != nil {
			t.Fatalf("%s: constructing the second cache: %v", v.name, secondBuilt.err)
		}
		first, second := firstBuilt.cache, secondBuilt.cache

		// Interleaved writes, each cache overflowing its capacity twice over.
		for i := range overflow {
			first.Add(fmt.Sprintf("first-%d", i), i)
			second.Add(fmt.Sprintf("second-%d", i), i*10)
		}

		assertHolds := func(label string, cache cacheUnderTest, prefix string, from int) {
			t.Helper()
			if got := cache.Len(); got != capacity {
				t.Errorf("%s holds %d entries, want %d", label, got, capacity)
			}
			keys := cache.Keys()
			if len(keys) != capacity {
				t.Fatalf("%s reports %d keys, want %d", label, len(keys), capacity)
			}
			for offset, key := range keys {
				want := fmt.Sprintf("%s-%d", prefix, from+offset)
				if key != want {
					t.Errorf("%s key %d is %q, want %q (oldest first)", label, offset, key, want)
				}
			}
		}
		assertHolds("first", first, "first", overflow-capacity)
		assertHolds("second", second, "second", overflow-capacity)

		// Each callback saw only its own cache's evictions — the leg that could
		// not be written until a callback had an invocation path.
		assertOnlyItsOwn := func(label string, seen *watcher, prefix string) {
			t.Helper()
			keys := seen.seenKeys()
			if len(keys) != overflow-capacity {
				t.Errorf("%s callback fired %d times, want %d", label, len(keys), overflow-capacity)
			}
			for _, key := range keys {
				text, ok := key.(string)
				if !ok || len(text) < len(prefix) || text[:len(prefix)] != prefix {
					t.Errorf("%s callback was told about %v, which belongs to the other cache", label, key)
				}
			}
		}
		assertOnlyItsOwn("first", firstSeen, "first-")
		assertOnlyItsOwn("second", secondSeen, "second-")

		// Neither cache can see the other's keys.
		for i := range overflow {
			if _, ok := first.Get(fmt.Sprintf("second-%d", i)); ok {
				t.Errorf("%s: the first cache returned a key only ever written to the second", v.name)
			}
			if _, ok := second.Get(fmt.Sprintf("first-%d", i)); ok {
				t.Errorf("%s: the second cache returned a key only ever written to the first", v.name)
			}
		}

		// A read that reorders one leaves the other's order alone.
		oldestOfSecond := fmt.Sprintf("second-%d", overflow-capacity)
		if _, ok := second.Get(oldestOfSecond); !ok {
			t.Fatalf("%s: the second cache lost %q", v.name, oldestOfSecond)
		}
		assertHolds("first", first, "first", overflow-capacity)

		// Purging one empties only that one, and announces only its own.
		firstBefore := firstSeen.count()
		secondBefore := secondSeen.count()
		first.Purge()

		if got := first.Len(); got != 0 {
			t.Errorf("%s: the purged cache holds %d entries, want 0", v.name, got)
		}
		if got := second.Len(); got != capacity {
			t.Errorf("%s: purging the first cache changed the second to %d entries, want %d", v.name, got, capacity)
		}
		if got := firstSeen.count() - firstBefore; got != capacity {
			t.Errorf("%s: purging the first cache fired its callback %d times, want %d", v.name, got, capacity)
		}
		if got := secondSeen.count() - secondBefore; got != 0 {
			t.Errorf("%s: purging the first cache fired the SECOND cache's callback %d times, want 0", v.name, got)
		}
	}
}
