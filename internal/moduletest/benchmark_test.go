package moduletest

import (
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/promptctl/primitives/lru"
)

// The read-heavy concurrent workload the consuming build puts this module
// under, measured so that integration can compare numbers instead of hoping.
//
// The shape is pinned, and every value in it is a choice rather than a
// measurement of anything. It is pinned because the number this produces is
// meaningless on its own: it exists to be compared against the same workload
// run against the build that still links the component being replaced, and two
// runs at two shapes are two facts about nothing. Widening any of these is fine
// as long as BOTH sides move together.
//
//	8 goroutines against one shared instance
//	90% Get, 10% Add
//	capacity 1024, working set 4096 keys drawn uniformly
//	both top-level types, generic version
//	reported as ns/op and allocs/op
//
// The capacity and working set are four to one on purpose: the cache runs
// saturated and misses are frequent, which is the state the storage path it
// sits on actually reaches. A working set that fitted would measure a cache
// that never evicts.
const (
	benchGoroutines = 8
	benchCapacity   = 1024
	benchWorkingSet = 4096
	benchGetPercent = 90
)

// The baseline this is meant to be compared against CANNOT be produced here,
// and no amount of care makes it possible: the pre-change build links the very
// module this process is sandboxed away from, so it cannot even be compiled in
// here. It is requested from outside the clean room instead. Widening the
// sandbox to run it would trade the thing the whole module is for against a
// number that somebody else can produce at no cost.

func BenchmarkCacheReadHeavyConcurrent(b *testing.B) {
	cache, err := lru.New[int, int](benchCapacity)
	if err != nil {
		b.Fatalf("constructing the cache: %v", err)
	}
	for i := range benchCapacity {
		cache.Add(i, i)
	}

	runSharedWorkload(b, func(key, value int, read bool) {
		if read {
			cache.Get(key)
			return
		}
		cache.Add(key, value)
	})
}

func BenchmarkTwoQueueCacheReadHeavyConcurrent(b *testing.B) {
	cache, err := lru.New2Q[int, int](benchCapacity)
	if err != nil {
		b.Fatalf("constructing the cache: %v", err)
	}
	for i := range benchCapacity {
		cache.Add(i, i)
	}

	runSharedWorkload(b, func(key, value int, read bool) {
		if read {
			cache.Get(key)
			return
		}
		cache.Add(key, value)
	})
}

// runSharedWorkload divides b.N across a fixed number of goroutines all
// hammering one instance.
//
// Explicit goroutines rather than b.RunParallel, because the goroutine count is
// part of the pinned shape and RunParallel takes its own from GOMAXPROCS —
// which would make the number depend on the machine it ran on, and the two
// sides of this comparison will not run on the same one.
func runSharedWorkload(b *testing.B, operate func(key, value int, read bool)) {
	b.ReportAllocs()
	b.ResetTimer()

	var wg sync.WaitGroup
	for worker := range benchGoroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// One generator per goroutine, seeded distinctly. A shared one
			// would serialise the workers on the generator's own lock and this
			// benchmark would measure that instead of the cache.
			keys := rand.New(rand.NewPCG(1, uint64(worker)))
			for i := worker; i < b.N; i += benchGoroutines {
				operate(keys.IntN(benchWorkingSet), i, i%100 < benchGetPercent)
			}
		}()
	}
	wg.Wait()

	b.StopTimer()
}
