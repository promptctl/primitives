package moduletest

import (
	"errors"
	"fmt"
	"runtime"
	"testing"
)

// An empty cache does not pay for its capacity. A capacity is a ceiling, and a
// caller sizes for its worst case, so a cache that paid for its ceiling up
// front would charge every caller for a fill most never reach.

// footprintCapacity is the size the consuming build constructs on every
// database load.
const footprintCapacity = 1 << 20

// footprintRuns is how many constructions one measurement averages over, so
// an allocation made elsewhere in the process during the window is diluted
// rather than charged whole to one constructor.
const footprintRuns = 16

// footprintRatio bounds an empty cache against a map presized to the same
// capacity. The bound is a ratio measured in the same process, never an
// absolute byte count, so it holds across Go versions and map layouts: a
// table sized for its capacity cannot come under that fraction of itself, and
// an empty structure comes under it by thousands of times.
const footprintRatio = 64

// constructionFailure turns a construction that returned no cache into an
// error, so a constructor that hands back nil with no error is not measured as
// one that allocated nothing.
func constructionFailure(nilPointer bool, err error) error {
	if err != nil {
		return err
	}
	if nilPointer {
		return errors.New("returned a nil cache and no error")
	}
	return nil
}

// meanBytesAllocatedBy reports the heap bytes build allocates, averaged over
// footprintRuns calls.
func meanBytesAllocatedBy(build func() (any, error)) (uint64, error) {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range footprintRuns {
		built, err := build()
		if err != nil {
			return 0, err
		}
		runtime.KeepAlive(built)
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / footprintRuns, nil
}

// TestEmptyCacheDoesNotPayForItsCapacity asserts that every public constructor,
// asked for 1<<20 entries, returns a cache and allocates under 1/footprintRatio
// of what one map presized to that capacity allocates.
func TestEmptyCacheDoesNotPayForItsCapacity(t *testing.T) {
	presized, err := meanBytesAllocatedBy(func() (any, error) {
		return make(map[any]any, footprintCapacity), nil
	})
	if err != nil {
		t.Fatalf("measuring the presized map: %v", err)
	}

	for _, v := range versions() {
		constructors := map[string]func() (any, error){
			"New": func() (any, error) {
				c := v.newCache(footprintCapacity)
				return c.cache, constructionFailure(c.nilPointer, c.err)
			},
			"NewWithEvict": func() (any, error) {
				c := v.newCacheWithEvict(footprintCapacity, func(_, _ any) {})
				return c.cache, constructionFailure(c.nilPointer, c.err)
			},
			"New2Q": func() (any, error) {
				c := v.newTwoQueue(footprintCapacity)
				return c.cache, constructionFailure(c.nilPointer, c.err)
			},
			"New2QParams": func() (any, error) {
				c := v.newTwoQueueParams(footprintCapacity, 0.25, 0.5)
				return c.cache, constructionFailure(c.nilPointer, c.err)
			},
		}
		for name, build := range constructors {
			label := fmt.Sprintf("%s.%s(%d)", v.name, name, footprintCapacity)
			allocated, err := meanBytesAllocatedBy(build)
			if err != nil {
				t.Fatalf("%s: %v", label, err)
			}
			if allocated > presized/footprintRatio {
				t.Errorf("%s allocated %d bytes empty; a map presized to that capacity allocates %d, want under 1/%d of it",
					label, allocated, presized, footprintRatio)
			}
		}
	}
}
