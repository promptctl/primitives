package moduletest

import (
	"fmt"

	"github.com/promptctl/primitives/lru"
	"github.com/promptctl/primitives/lruany"
)

// The two versions of this module carry identical method sets, so at any-typed
// keys and values they satisfy one and the same Go interface — directly, with
// no adapter in between. That is what lets every behavioural condition below be
// written once and run against both. A surface asymmetry between the versions
// would have cost a second copy of every test here, which is the concrete price
// the module's addition ruling was made to avoid paying.
//
// These interfaces live in the test package. The module itself exports none,
// and S3 rules that it never will.

type cacheUnderTest interface {
	Add(key, value any) (evicted bool)
	Get(key any) (value any, ok bool)
	Contains(key any) bool
	Peek(key any) (value any, ok bool)
	ContainsOrAdd(key, value any) (ok, evicted bool)
	PeekOrAdd(key, value any) (previous any, ok, evicted bool)
	Remove(key any) (present bool)
	RemoveOldest() (key, value any, ok bool)
	GetOldest() (key, value any, ok bool)
	Keys() []any
	Values() []any
	Len() int
	Purge()
	Resize(size int) int
}

type twoQueueUnderTest interface {
	Add(key, value any)
	Get(key any) (value any, ok bool)
	Contains(key any) bool
	Peek(key any) (value any, ok bool)
	Remove(key any)
	Keys() []any
	Values() []any
	Len() int
	Purge()
	Resize(size int) int
}

// cacheConstruction and twoQueueConstruction are what one constructor call
// produced.
//
// Nilness is recorded here rather than read off the interface, and that is the
// whole reason these types exist: a nil *Cache stored in an interface makes a
// NON-nil interface value, so `construction.cache != nil` is true even when the
// constructor returned nothing. The one condition this module rules about
// rejection — every rejecting constructor returns nil — is invisible to the
// interface, so it is captured at the concrete type at the moment of the call.
//
// The cache is kept even when it is nil, because a method call on that nil
// pointer is itself under test.
type cacheConstruction struct {
	cache      cacheUnderTest
	nilPointer bool
	err        error
}

type twoQueueConstruction struct {
	cache      twoQueueUnderTest
	nilPointer bool
	err        error
}

// version is one of the module's two packages, reached through the shared
// interfaces.
//
// The generic version is instantiated at [any, any] throughout. That is not a
// convenience: an interface key type is the instantiation under which a
// generically-constrained key can still carry an unhashable dynamic value, so
// it is the instantiation the panic conditions need. Concrete instantiations
// are exercised separately, where the compile-time constraint is the point.
type version struct {
	name              string
	newCache          func(size int) cacheConstruction
	newCacheWithEvict func(size int, onEvict func(key, value any)) cacheConstruction
	newTwoQueue       func(size int) twoQueueConstruction
	newTwoQueueParams func(size int, recentRatio, ghostRatio float64) twoQueueConstruction
	zeroCache         func() cacheUnderTest
	zeroTwoQueue      func() twoQueueUnderTest
}

func versions() []version {
	return []version{
		{
			name: "lru",
			newCache: func(size int) cacheConstruction {
				c, err := lru.New[any, any](size)
				return cacheConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			newCacheWithEvict: func(size int, onEvict func(key, value any)) cacheConstruction {
				c, err := lru.NewWithEvict[any, any](size, onEvict)
				return cacheConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			newTwoQueue: func(size int) twoQueueConstruction {
				c, err := lru.New2Q[any, any](size)
				return twoQueueConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			newTwoQueueParams: func(size int, recentRatio, ghostRatio float64) twoQueueConstruction {
				c, err := lru.New2QParams[any, any](size, recentRatio, ghostRatio)
				return twoQueueConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			zeroCache:    func() cacheUnderTest { return &lru.Cache[any, any]{} },
			zeroTwoQueue: func() twoQueueUnderTest { return &lru.TwoQueueCache[any, any]{} },
		},
		{
			name: "lruany",
			newCache: func(size int) cacheConstruction {
				c, err := lruany.New(size)
				return cacheConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			newCacheWithEvict: func(size int, onEvict func(key, value any)) cacheConstruction {
				c, err := lruany.NewWithEvict(size, onEvict)
				return cacheConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			newTwoQueue: func(size int) twoQueueConstruction {
				c, err := lruany.New2Q(size)
				return twoQueueConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			newTwoQueueParams: func(size int, recentRatio, ghostRatio float64) twoQueueConstruction {
				c, err := lruany.New2QParams(size, recentRatio, ghostRatio)
				return twoQueueConstruction{cache: c, nilPointer: c == nil, err: err}
			},
			zeroCache:    func() cacheUnderTest { return &lruany.Cache{} },
			zeroTwoQueue: func() twoQueueUnderTest { return &lruany.TwoQueueCache{} },
		},
	}
}

// conditions holds one reference error per rejection condition, obtained from a
// call that no other condition can answer.
//
// The module's errors are unexported on purpose, so a test cannot name them.
// Identity is established the same way a caller's would be: by == against an
// error from a known-failing call. That is only sound if each reference call is
// unambiguous, so each one below is chosen to leave exactly one condition able
// to fire — and the distinctness check proves the five did not collapse into
// fewer.
type conditions struct {
	size         error
	twoQueueSize error
	recentRatio  error
	ghostRatio   error
	ghostDerived error
}

func (c conditions) all() []struct {
	label string
	err   error
} {
	return []struct {
		label string
		err   error
	}{
		{"size", c.size},
		{"two-queue size", c.twoQueueSize},
		{"recent ratio range", c.recentRatio},
		{"ghost ratio range", c.ghostRatio},
		{"derived size zero", c.ghostDerived},
	}
}

func referenceErrors(v version) conditions {
	return conditions{
		// Only the size rule can answer a non-positive LRU size.
		size: v.newCache(0).err,
		// Only the two-queue size rule can answer a size of one.
		twoQueueSize: v.newTwoQueue(1).err,
		// Size and the second ratio are both fine; only the first ratio's
		// range is violated.
		recentRatio: v.newTwoQueueParams(100, -1, 0.5).err,
		// A ghost ratio of 2 is outside the range AND derives 200, not zero,
		// so the derived-size rule cannot answer this one whatever the order.
		ghostRatio: v.newTwoQueueParams(100, 0.25, 2.0).err,
		// A ghost ratio of 0 is inside the range and derives zero, so only the
		// derived-size rule can answer it.
		ghostDerived: v.newTwoQueueParams(100, 0.25, 0).err,
	}
}

// recoverFrom runs fn and reports what it panicked with, if it panicked.
func recoverFrom(fn func()) (recovered any, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			recovered, panicked = r, true
		}
	}()
	fn()
	return nil, false
}

// panicText renders a recovered value the way a caller printing it would see
// it, so an assertion about a runtime panic can read its message.
func panicText(recovered any) string {
	if err, ok := recovered.(error); ok {
		return err.Error()
	}
	return fmt.Sprint(recovered)
}
