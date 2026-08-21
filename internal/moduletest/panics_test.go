package moduletest

import (
	"strings"
	"testing"
	"time"
)

// unhashableKeys are the three shapes Go refuses to hash. Any of them reaching
// a map operation raises a runtime panic naming the type.
func unhashableKeys() []struct {
	label string
	key   any
} {
	return []struct {
		label string
		key   any
	}{
		{"slice", []int{1, 2, 3}},
		{"map", map[string]int{"a": 1}},
		{"func", func() {}},
	}
}

// TestF2IgnoringTheConstructorErrorPanics asserts what happens to the caller
// this module cannot protect: the one that discards the error and uses the
// pointer.
//
// Every rejecting constructor returns nil, so the first method call stops that
// caller. No guard makes this happen and none should — a nil dereference is
// free, immediate, and points at the call that made the mistake.
func TestF2IgnoringTheConstructorErrorPanics(t *testing.T) {
	for _, v := range versions() {
		rejectedCache := v.newCache(0)
		if !rejectedCache.nilPointer {
			t.Errorf("%s: a rejected New returned a non-nil pointer", v.name)
		}
		if _, panicked := recoverFrom(func() { rejectedCache.cache.Add("k", "v") }); !panicked {
			t.Errorf("%s: a method on the nil cache from a rejected New returned normally", v.name)
		}

		rejectedTwoQueue := v.newTwoQueue(1)
		if !rejectedTwoQueue.nilPointer {
			t.Errorf("%s: a rejected New2Q returned a non-nil pointer", v.name)
		}
		if _, panicked := recoverFrom(func() { rejectedTwoQueue.cache.Add("k", "v") }); !panicked {
			t.Errorf("%s: a method on the nil cache from a rejected New2Q returned normally", v.name)
		}
	}
}

// TestF12UnhashableKeyPanics asserts that an unhashable key panics, and that it
// panics from the operation itself rather than being deferred or swallowed.
//
// In the interface-typed version this is the only place a bad key can be
// caught: the compiler has nothing to check. In the generic version the
// constraint catches a concrete unhashable key type at compile time — but not
// when the key type is instantiated as an interface, which is the instantiation
// under test here and the one the interface-typed version is built from.
func TestF12UnhashableKeyPanics(t *testing.T) {
	for _, v := range versions() {
		for _, bad := range unhashableKeys() {
			// A fresh cache per call, so the three poisonings stay independent
			// and none of them is observing residue from another.
			operations := []struct {
				name string
				run  func(c cacheUnderTest)
			}{
				{"Add", func(c cacheUnderTest) { c.Add(bad.key, "v") }},
				{"Get", func(c cacheUnderTest) { c.Get(bad.key) }},
				{"Contains", func(c cacheUnderTest) { c.Contains(bad.key) }},
			}
			for _, op := range operations {
				built := v.newCache(8)
				if built.err != nil {
					t.Fatalf("%s: constructing a cache: %v", v.name, built.err)
				}
				recovered, panicked := recoverFrom(func() { op.run(built.cache) })
				if !panicked {
					t.Errorf("%s: %s with a %s key returned normally, want a panic", v.name, op.name, bad.label)
					continue
				}
				if text := panicText(recovered); !strings.Contains(text, "unhashable") {
					t.Errorf("%s: %s with a %s key panicked with %q, which does not report an unhashable type",
						v.name, op.name, bad.label, text)
				}
			}
		}
	}
}

// TestF12InstanceSurvivesTheUnhashablePanic is the ruling this module makes
// against what was measured, and the reason it matters is maintenance rather
// than taste.
//
// A cache that stayed locked after the panic would leave a caller who recovered
// — which Go permits — holding an object that hangs the next goroutine to touch
// it. Recovering would not recover the cache. Producing that behaviour means
// deliberately not deferring an unlock: shipping a lock leak on purpose, in a
// module this org maintains forever, to reproduce a hazard rather than a
// feature.
//
// The seven methods driven here are the ones that have bodies. The rest are
// stubs that panic by construction and would say nothing about residue. The
// claim over the full method set is asserted once every body exists.
func TestF12InstanceSurvivesTheUnhashablePanic(t *testing.T) {
	for _, v := range versions() {
		built := v.newCache(8)
		if built.err != nil {
			t.Fatalf("%s: constructing a cache: %v", v.name, built.err)
		}
		cache := built.cache

		if _, panicked := recoverFrom(func() { cache.Add([]int{1}, "v") }); !panicked {
			t.Fatalf("%s: the poisoning call did not panic, so this asserts nothing", v.name)
		}

		// The poisoning key itself is deliberately never probed. Any lookup
		// that takes it has to hash it, and hashing it is the panic — so a
		// Contains with that key panics again rather than reporting absence,
		// and a pre-check that made it report false would delete the panic F12
		// requires. Whether the entry is absent is settled through Keys, the
		// one instrument that never hashes it, once Keys has a body.
		survivors := []struct {
			name string
			run  func()
		}{
			{"Add", func() { cache.Add("ordinary", 1) }},
			{"Get", func() { cache.Get("ordinary") }},
			{"Contains", func() { cache.Contains("ordinary") }},
			{"Peek", func() { cache.Peek("ordinary") }},
			{"ContainsOrAdd", func() { cache.ContainsOrAdd("another", 2) }},
			{"PeekOrAdd", func() { cache.PeekOrAdd("third", 3) }},
			{"Remove", func() { cache.Remove("ordinary") }},
		}
		for _, s := range survivors {
			// On its own goroutine with a deadline: a cache left locked would
			// not fail this test, it would hang it, and a hung test reports
			// nothing useful about which call blocked.
			if !returnsPromptly(s.run) {
				t.Errorf("%s: %s did not return after an unhashable-key panic; the instance is blocking, not usable", v.name, s.name)
			}
		}
	}
}

// TestF13ZeroValuePanics asserts that a zero-valued cache is not a usable
// cache. There is no exported field to initialise one by hand, so reaching this
// state means bypassing the constructors, and the answer is a panic rather than
// an empty cache that quietly stores nothing.
func TestF13ZeroValuePanics(t *testing.T) {
	for _, v := range versions() {
		if _, panicked := recoverFrom(func() { v.zeroCache().Len() }); !panicked {
			t.Errorf("%s: Len on a zero-valued Cache returned normally", v.name)
		}
		// Each on a separate zero value, so neither call is observing what the
		// other left behind.
		if _, panicked := recoverFrom(func() { v.zeroTwoQueue().Len() }); !panicked {
			t.Errorf("%s: Len on a zero-valued TwoQueueCache returned normally", v.name)
		}
		if _, panicked := recoverFrom(func() { v.zeroTwoQueue().Add("k", "v") }); !panicked {
			t.Errorf("%s: Add on a zero-valued TwoQueueCache returned normally", v.name)
		}
	}
}

// TestF13R16ZeroValuedCacheSecondCallPanicsAgain is the zero-value form of the
// ruling that no panic ever leaves an instance blocking.
//
// A zero value has no working bodies, so "returns normally" cannot be the
// assertion here. Returning control to the caller — by panicking again,
// promptly — is. What it rules out is the second call blocking forever, which
// is what a mutex left locked by the first one would produce.
//
// This is the Cache site, and it runs now: Len has a real body, so the panic
// under test is a nil dereference reaching a real method rather than a stub
// refusing to exist. The TwoQueueCache site is the same claim against bodies
// that do not exist yet, and waits below.
func TestF13R16ZeroValuedCacheSecondCallPanicsAgain(t *testing.T) {
	for _, v := range versions() {
		cache := v.zeroCache()
		if !panicsPromptly(func() { cache.Len() }) {
			t.Fatalf("%s: the first Len on a zero-valued Cache did not panic, so this asserts nothing", v.name)
		}
		if !panicsPromptly(func() { cache.Len() }) {
			t.Errorf("%s: the second Len on a zero-valued Cache blocked instead of panicking again", v.name)
		}
	}
}

// TestF13ZeroValuedTwoQueueSecondCallPanicsAgain is the same claim at the
// two-queue site, where every method is still a stub that panics before
// touching the receiver. Against those, the assertion would pass without
// measuring the thing it names.
func TestF13ZeroValuedTwoQueueSecondCallPanicsAgain(t *testing.T) {
	t.Skip("links-licensing-c0ce.21 un-skips this as its Q16, once the two-queue type has bodies to panic from")

	for _, v := range versions() {
		twoQueue := v.zeroTwoQueue()
		if !panicsPromptly(func() { twoQueue.Len() }) {
			t.Fatalf("%s: the first Len on a zero-valued TwoQueueCache did not panic", v.name)
		}
		if !panicsPromptly(func() { twoQueue.Len() }) {
			t.Errorf("%s: the second Len on a zero-valued TwoQueueCache blocked instead of panicking again", v.name)
		}
	}
}

// TestF14OrdinaryAbsenceIsNotAnError asserts the things a reader might
// reasonably guard against and should not. None of them is a failure: they are
// the ordinary answers a cache gives.
//
// Scoped to the methods that have bodies. The rest of the list runs through
// stubs and is asserted where those bodies land.
func TestF14OrdinaryAbsenceIsNotAnError(t *testing.T) {
	for _, v := range versions() {
		built := v.newCacheWithEvict(8, nil)
		if built.err != nil {
			t.Fatalf("%s: constructing a cache with a nil callback: %v", v.name, built.err)
		}
		cache := built.cache

		quiet := []struct {
			name string
			run  func()
		}{
			{"Get of an absent key", func() { cache.Get("missing") }},
			{"Peek of an absent key", func() { cache.Peek("missing") }},
			{"Contains of an absent key", func() { cache.Contains("missing") }},
			{"Remove of an absent key", func() { cache.Remove("missing") }},
			{"storing a nil value", func() { cache.Add("nil-value", nil) }},
			{"storing a nil key", func() { cache.Add(nil, "v") }},
			{"reading back the nil key", func() { cache.Get(nil) }},
			{"ContainsOrAdd of an absent key", func() { cache.ContainsOrAdd("fresh", 1) }},
			{"PeekOrAdd of an absent key", func() { cache.PeekOrAdd("also-fresh", 1) }},
		}
		for _, c := range quiet {
			if recovered, panicked := recoverFrom(c.run); panicked {
				t.Errorf("%s: %s panicked with %v; it is an ordinary answer, not a failure", v.name, c.name, recovered)
			}
		}

		// Absence reported as a bool, never as an error or a surprise.
		if value, ok := cache.Get("missing"); ok || value != nil {
			t.Errorf("%s: Get of an absent key returned (%v, %v), want (nil, false)", v.name, value, ok)
		}
		if cache.Remove("missing") {
			t.Errorf("%s: Remove of an absent key reported it present", v.name)
		}
	}
}

// returnsPromptly reports whether fn finished within a generous deadline,
// running it on its own goroutine so a blocked call fails the test instead of
// hanging it.
//
// [LAW:no-ambient-temporal-coupling] The deadline is not a timing assumption
// about correct behaviour — every call under test does a bounded amount of work
// and returns in microseconds. It separates "returned" from "blocked forever",
// which is a difference no amount of waiting resolves in the failing direction.
func returnsPromptly(fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

// panicsPromptly reports whether fn panicked rather than blocking. The panic is
// recovered on the goroutine that raised it, because a panic escaping a
// goroutine takes the process down and no test result survives that.
func panicsPromptly(fn func()) bool {
	panicked := make(chan bool, 1)
	go func() {
		defer func() { panicked <- recover() != nil }()
		fn()
	}()
	select {
	case did := <-panicked:
		return did
	case <-time.After(5 * time.Second):
		return false
	}
}
