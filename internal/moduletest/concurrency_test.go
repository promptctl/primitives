package moduletest

import (
	"fmt"
	"sync"
	"testing"
)

// The shape of every concurrency run in this module. The numbers are named here
// so that this condition, the two-queue type's leg, and the whole-module re-run
// drive the identical harness — three runs with three different figures would
// make their results incomparable, and the point of re-running is comparison.
//
// What these establish is freedom from data races and from deadlock. They are
// not a threshold: no smaller run was observed to pass where a larger one
// failed. Widening them is fine as long as all three move together.
const (
	concurrencyGoroutines = 8
	concurrencyOperations = 3000
)

// TestR12ConcurrentUseIsSafe drives one shared cache from several goroutines at
// once. It means something only under `go test -race`; without that flag it
// still catches a deadlock, and nothing else.
//
// No ordering is promised between concurrent calls and none is asserted. The
// guarantee is that the cache does not race and does not wedge — a caller
// interleaving these operations gets some valid sequence of them, not a
// particular one.
//
// It runs whole here: Resize is in the mix, the least-recently-used cache is
// built through NewWithEvict so an eviction callback fires throughout, and both
// top-level types are driven. The two-queue type takes no callback — no
// constructor for one exists — so it is driven without.
//
// The live callback is the part worth naming. The callback is invoked with the
// lock released, which is what lets it re-enter the cache; that window is only
// as safe as this run says it is.
func TestR12ConcurrentUseIsSafe(t *testing.T) {
	for _, v := range versions() {
		seen := &watcher{}
		built := v.newCacheWithEvict(64, seen.record)
		if built.err != nil {
			t.Fatalf("%s: constructing a watched cache: %v", v.name, built.err)
		}
		cache := built.cache
		twoQueue := newTwoQueueOfSize(t, v, 64)

		finished := returnsPromptly(func() {
			var wg sync.WaitGroup
			for worker := range concurrencyGoroutines {
				wg.Add(2)
				go func() {
					defer wg.Done()
					driveConcurrently(cache, worker)
				}()
				go func() {
					defer wg.Done()
					driveTwoQueueConcurrently(twoQueue, worker)
				}()
			}
			wg.Wait()
		})
		if !finished {
			t.Errorf("%s: the concurrent workload did not finish; a cache deadlocked", v.name)
		}
		if seen.count() == 0 {
			t.Errorf("%s: the eviction callback never fired, so the live-callback leg measured nothing", v.name)
		}
	}
}

// driveConcurrently runs one worker's share of the mixed workload. Every method
// the type carries appears, so a lock missing from any one of them is a race the
// detector reports rather than one nobody drove.
func driveConcurrently(cache cacheUnderTest, worker int) {
	for i := range concurrencyOperations {
		// A key space smaller than the workload, and overlapping between
		// workers, so the goroutines genuinely contend for the same entries
		// rather than each tending its own corner of the map.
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
		case 8:
			cache.ContainsOrAdd(key, i)
		case 9:
			cache.PeekOrAdd(key, i)
		case 10:
			cache.Remove(key)
		case 11:
			cache.RemoveOldest()
			cache.GetOldest()
			cache.Len()
			cache.Resize(32 + i%96)
		case 12:
			cache.Keys()
			cache.Values()
			// Rare, because it empties the cache and the other workers are
			// more interesting when there is something in it.
			if i%(concurrencyOperations/4) == 0 {
				cache.Purge()
			}
		}
	}
}
