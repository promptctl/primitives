package moduletest

import (
	"math"
	"strconv"
	"testing"
)

// assertRejected checks the two things every rejection owes a caller: a nil
// pointer, and the error belonging to the condition that fired.
func assertRejected(t *testing.T, label string, nilPointer bool, got, want error) {
	t.Helper()
	if !nilPointer {
		t.Errorf("%s: returned a non-nil pointer alongside its error", label)
	}
	if got != want {
		t.Errorf("%s: error is %v, want the one for this condition (%v)", label, got, want)
	}
}

func assertAccepted(t *testing.T, label string, nilPointer bool, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: rejected with %v, want accepted", label, err)
	}
	if nilPointer {
		t.Errorf("%s: accepted but returned a nil pointer", label)
	}
}

// TestF1ConstructorGrid walks the accept/reject grid for every constructor in
// both versions.
//
// The two-queue rows hold their ratios at the values the exported constants
// carry, and an accepted cell means accepted when no other rejection condition
// applies — which matters here, because the ratio rules can bite inside the
// size >= 2 column.
func TestF1ConstructorGrid(t *testing.T) {
	// The three columns, sampled. Below-zero and zero are both driven, because
	// "size <= 0" is one cell in the grid and two distinct arguments in a call.
	sizes := []struct {
		column string
		size   int
	}{
		{"size <= 0", -1},
		{"size <= 0", 0},
		{"size == 1", 1},
		{"size >= 2", 2},
		{"size >= 2", 64},
	}

	for _, v := range versions() {
		want := referenceErrors(v)

		for _, s := range sizes {
			acceptedByLRU := s.size >= 1
			acceptedByTwoQueue := s.size >= 2

			lruRows := []struct {
				label string
				got   cacheConstruction
			}{
				{v.name + " New", v.newCache(s.size)},
				{v.name + " NewWithEvict", v.newCacheWithEvict(s.size, func(_, _ any) {})},
			}
			for _, row := range lruRows {
				label := row.label + " " + s.column
				if acceptedByLRU {
					assertAccepted(t, label, row.got.nilPointer, row.got.err)
					continue
				}
				assertRejected(t, label, row.got.nilPointer, row.got.err, want.size)
			}

			twoQueueRows := []struct {
				label string
				got   twoQueueConstruction
			}{
				{v.name + " New2Q", v.newTwoQueue(s.size)},
				{v.name + " New2QParams", v.newTwoQueueParams(s.size, 0.25, 0.50)},
			}
			for _, row := range twoQueueRows {
				label := row.label + " " + s.column
				if acceptedByTwoQueue {
					assertAccepted(t, label, row.got.nilPointer, row.got.err)
					continue
				}
				assertRejected(t, label, row.got.nilPointer, row.got.err, want.twoQueueSize)
			}
		}
	}
}

// TestF3TwoQueueSizeRule asserts that a two-queue cache rejects both degenerate
// sizes with one error, and that the two rejections are the same value.
//
// One rule and one error, where the replaced module had two. A caller holding
// both errors can compare them, so "did the same thing go wrong twice" is a
// question this module answers yes to rather than leaving to the accident of
// how the checks were written.
func TestF3TwoQueueSizeRule(t *testing.T) {
	for _, v := range versions() {
		zero := v.newTwoQueue(0)
		one := v.newTwoQueue(1)
		two := v.newTwoQueue(2)

		if zero.err == nil || one.err == nil {
			t.Errorf("%s: New2Q(0) and New2Q(1) must both be rejected, got %v and %v", v.name, zero.err, one.err)
			continue
		}
		if zero.err != one.err {
			t.Errorf("%s: New2Q(0) and New2Q(1) report different errors (%v, %v); one rule, one error", v.name, zero.err, one.err)
		}
		if !zero.nilPointer || !one.nilPointer {
			t.Errorf("%s: a rejected New2Q returned a non-nil pointer", v.name)
		}
		assertAccepted(t, v.name+" New2Q(2)", two.nilPointer, two.err)
	}
}

// TestF4SizeOneIsConstructible asserts the smallest useful least-recently-used
// cache. It is the boundary the two-queue rule sits one step above, and the two
// answers differ on purpose.
func TestF4SizeOneIsConstructible(t *testing.T) {
	for _, v := range versions() {
		plain := v.newCache(1)
		assertAccepted(t, v.name+" New(1)", plain.nilPointer, plain.err)

		withEvict := v.newCacheWithEvict(1, func(_, _ any) {})
		assertAccepted(t, v.name+" NewWithEvict(1, cb)", withEvict.nilPointer, withEvict.err)
	}
}

// TestF4bNonFiniteRatios asserts that NaN is rejected by the range check.
//
// This is the condition the obvious range test gets wrong. `r < 0 || r > 1` is
// false for NaN on both halves, so NaN passes as in-range, reaches the
// derived-size rule where `NaN == 0` is also false, and construction succeeds
// carrying a size Go derived from NaN by an implementation-defined conversion.
// A caller reaches NaN from ordinary arithmetic — 0/0 in a computed ratio is
// enough — so this is a live path, not a curiosity.
func TestF4bNonFiniteRatios(t *testing.T) {
	nan := math.NaN()
	for _, v := range versions() {
		want := referenceErrors(v)

		recent := v.newTwoQueueParams(100, nan, 0.5)
		assertRejected(t, v.name+" New2QParams(100, NaN, 0.5)", recent.nilPointer, recent.err, want.recentRatio)

		ghost := v.newTwoQueueParams(100, 0.25, nan)
		assertRejected(t, v.name+" New2QParams(100, 0.25, NaN)", ghost.nilPointer, ghost.err, want.ghostRatio)
	}
}

// TestF4bInfiniteRatios is the same rule at the other non-finite values. The
// inverted range test rejects them for free; the naive one would reject +Inf
// and accept -Inf on the first comparison alone, so this pins that both go the
// same way.
func TestF4bInfiniteRatios(t *testing.T) {
	for _, v := range versions() {
		want := referenceErrors(v)
		for _, ratio := range []float64{math.Inf(1), math.Inf(-1)} {
			recent := v.newTwoQueueParams(100, ratio, 0.5)
			assertRejected(t, v.name+" recent ratio Inf", recent.nilPointer, recent.err, want.recentRatio)

			ghost := v.newTwoQueueParams(100, 0.25, ratio)
			assertRejected(t, v.name+" ghost ratio Inf", ghost.nilPointer, ghost.err, want.ghostRatio)
		}
	}
}

// TestF5RatioGrid walks the ratio rules, endpoints included.
//
// The interesting cell is a second ratio of zero: it is INSIDE the accepted
// range and is rejected anyway, by the derived-size rule and with that rule's
// own error. Reporting it as a range violation would be the easy mistake and
// would tell a caller something false.
func TestF5RatioGrid(t *testing.T) {
	const size = 100

	for _, v := range versions() {
		want := referenceErrors(v)

		accepted := []struct {
			label  string
			recent float64
			ghost  float64
		}{
			{"recent at the low endpoint", 0, 0.5},
			{"recent at the high endpoint", 1, 0.5},
			{"ghost at the high endpoint", 0.25, 1},
			{"both defaults", 0.25, 0.50},
		}
		for _, c := range accepted {
			got := v.newTwoQueueParams(size, c.recent, c.ghost)
			assertAccepted(t, v.name+" "+c.label, got.nilPointer, got.err)
		}

		rejected := []struct {
			label  string
			recent float64
			ghost  float64
			want   error
		}{
			{"recent below the range", -0.001, 0.5, want.recentRatio},
			{"recent above the range", 1.001, 0.5, want.recentRatio},
			{"ghost below the range", 0.25, -0.001, want.ghostRatio},
			{"ghost above the range", 0.25, 1.001, want.ghostRatio},
			{"ghost at the low endpoint derives zero", 0.25, 0, want.ghostDerived},
		}
		for _, c := range rejected {
			got := v.newTwoQueueParams(size, c.recent, c.ghost)
			assertRejected(t, v.name+" "+c.label, got.nilPointer, got.err, c.want)
		}
	}
}

// TestF6DerivedSizeRule pins where the second ratio stops being large enough.
//
// The band between the two measured samples is settled by truncation:
// int(float64(size) * ratio) is what the obvious expression computes, so the
// boundary at size 100 sits at 0.01. Rounding to nearest would have put it at
// 0.005 and nothing observed chose between them.
func TestF6DerivedSizeRule(t *testing.T) {
	for _, v := range versions() {
		want := referenceErrors(v)

		// A second ratio of zero derives zero at every size.
		for _, size := range []int{2, 10, 100, 4096} {
			got := v.newTwoQueueParams(size, 0.25, 0)
			assertRejected(t, v.name+" ghost 0 at size "+strconv.Itoa(size), got.nilPointer, got.err, want.ghostDerived)
		}

		// At size 100 the boundary sits between these two.
		tooSmall := v.newTwoQueueParams(100, 0.25, 0.001)
		assertRejected(t, v.name+" ghost 0.001 at size 100", tooSmall.nilPointer, tooSmall.err, want.ghostDerived)

		justEnough := v.newTwoQueueParams(100, 0.25, 0.01)
		assertAccepted(t, v.name+" ghost 0.01 at size 100", justEnough.nilPointer, justEnough.err)

		// The FIRST ratio has no equivalent rule: zero is accepted for it.
		for _, recent := range []float64{0, 0.01, 1} {
			got := v.newTwoQueueParams(100, recent, 0.5)
			assertAccepted(t, v.name+" recent ratio with a valid ghost ratio", got.nilPointer, got.err)
		}
	}
}

// TestF7ValidationOrder pins the precedence end to end with arguments that
// violate more than one rule at a time.
//
// With five distinct errors the order is something a caller can see, so it is
// fixed rather than left to fall out of the code: size completely first, then
// the first ratio's range, then the second ratio's range, then the derived
// size. The last call is the one that pins the final leg — -0.001 fails the
// range check AND would derive zero, so an implementation that checked the
// derived size first would answer the other error.
func TestF7ValidationOrder(t *testing.T) {
	for _, v := range versions() {
		want := referenceErrors(v)

		cases := []struct {
			size   int
			recent float64
			ghost  float64
			want   error
			label  string
		}{
			{-1, 2.0, 2.0, want.twoQueueSize, "size beats both ratios"},
			{1, 2.0, 0.5, want.twoQueueSize, "size one beats a bad recent ratio"},
			{1, 0.25, 2.0, want.twoQueueSize, "size one beats a bad ghost ratio"},
			{100, -1, -1, want.recentRatio, "recent ratio beats ghost ratio"},
			{100, 0.25, -0.001, want.ghostRatio, "ghost range beats derived size"},
		}
		for _, c := range cases {
			got := v.newTwoQueueParams(c.size, c.recent, c.ghost)
			assertRejected(t, v.name+" "+c.label, got.nilPointer, got.err, c.want)
		}
	}
}

// TestF8NilCallbackIsAccepted asserts that a constructor taking an eviction
// callback accepts nil, and that what comes back is a working cache.
//
// Usability is demonstrated through this ticket's own methods. Len and Keys
// would be the natural way to show it and are still stubs — reaching for them
// here would fail, and the repair that suggests itself is to implement them,
// which belongs to another ticket.
func TestF8NilCallbackIsAccepted(t *testing.T) {
	for _, v := range versions() {
		got := v.newCacheWithEvict(8, nil)
		assertAccepted(t, v.name+" NewWithEvict(8, nil)", got.nilPointer, got.err)
		if got.err != nil {
			continue
		}

		cache := got.cache
		cache.Add("key", "value")
		if value, ok := cache.Get("key"); !ok || value != "value" {
			t.Errorf("%s: after Add, Get returned (%v, %v), want (value, true)", v.name, value, ok)
		}
		if !cache.Contains("key") {
			t.Errorf("%s: after Add, Contains reported the key absent", v.name)
		}
	}
}
