// Package twoqueue holds the two-queue cache that both public cache packages
// are built from, and the checkpoint its constructor arguments must cross.
//
// Nothing here is reachable from outside the module.
package twoqueue

import "errors"

// The four conditions on which two-queue construction fails, one value each,
// returned by reference. Two failures of one condition compare equal under ==;
// failures of two different conditions compare unequal. That is a channel a
// caller has whether or not anyone designed it, so it is designed: a fresh
// error value per call would make two identical failures compare unequal for
// no reason a caller could act on.
//
// They stay unexported outside this module, so none of them is a sentinel a
// caller can name. What == answers for a caller holding two of these is "same
// condition", and nothing more.
var (
	errCapacityBelowTwo   = errors.New("two-queue cache capacity must be at least two entries")
	errRecentRatioRange   = errors.New("recent ratio must be a finite value from 0 through 1 inclusive")
	errGhostRatioRange    = errors.New("ghost ratio must be a finite value from 0 through 1 inclusive")
	errGhostRatioTooSmall = errors.New("ghost ratio is too small for this capacity: capacity times ghost ratio truncates to zero")
)

// Params is a set of two-queue constructor arguments that has passed every
// check below. Its fields are unexported and [ParseParams] is its only
// constructor, so holding one is proof the checks ran and passed.
//
// [LAW:parse-dont-validate] A function returning only an error would throw
// that proof away and leave every later stage free to build a cache from
// numbers nobody checked. This type is the stamp instead: the two-queue cache
// takes a Params, so unchecked arguments cannot reach it.
type Params struct {
	capacity    int
	recentRatio float64
	ghostRatio  float64
}

// Capacity is the greatest number of entries the cache may hold.
func (p Params) Capacity() int { return p.capacity }

// RecentRatio is the accepted first ratio, as given.
func (p Params) RecentRatio() float64 { return p.recentRatio }

// GhostRatio is the accepted second ratio, as given.
func (p Params) GhostRatio() float64 { return p.ghostRatio }

// ParseParams checks two-queue constructor arguments and returns them stamped.
//
// The order of the checks is part of the contract, not an accident of how this
// reads: capacity first and completely, then the first ratio's range, then the
// second ratio's range, then the derived size. Every condition has its own
// error, so which one fires for arguments with several faults is something a
// caller can observe — which is exactly why it is fixed here rather than left
// to fall out of whatever order the code happened to take.
func ParseParams(capacity int, recentRatio, ghostRatio float64) (Params, error) {
	if capacity < 2 {
		return Params{}, errCapacityBelowTwo
	}
	if !inUnitInterval(recentRatio) {
		return Params{}, errRecentRatioRange
	}
	if !inUnitInterval(ghostRatio) {
		return Params{}, errGhostRatioRange
	}
	// Truncation, which is what the obvious expression already does. Reaching
	// round-to-nearest would cost a deliberate math.Round and buy nothing.
	if int(float64(capacity)*ghostRatio) == 0 {
		return Params{}, errGhostRatioTooSmall
	}
	return Params{capacity: capacity, recentRatio: recentRatio, ghostRatio: ghostRatio}, nil
}

// inUnitInterval reports whether r lies in the closed interval [0, 1], both
// endpoints included.
//
// The test is written as the negation of "inside" rather than as
// `r < 0 || r > 1`, and the difference is NaN. Both of those comparisons are
// false for NaN, so the naive form accepts it — and a NaN ratio then reaches
// the derived-size check, where `NaN == 0` is also false, and construction
// succeeds carrying a size Go converts from NaN by an implementation-defined
// rule. A caller reaches NaN from ordinary arithmetic; 0/0 in a computed ratio
// is enough. Written this way, NaN and both infinities are rejected at the
// range check and nothing non-finite ever reaches the arithmetic.
func inUnitInterval(r float64) bool {
	return r >= 0 && r <= 1
}
