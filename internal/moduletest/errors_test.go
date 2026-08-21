package moduletest

import (
	"reflect"
	"testing"
)

// TestF10FiveDistinctErrorTexts asserts that every rejection condition reports
// itself.
//
// The replaced module shared one text across three unrelated conditions, which
// made the text impossible to word honestly and told a caller who printed it
// nothing about what had happened. Five conditions, five texts: honesty then
// costs nothing, because each sentence has exactly one thing to describe.
func TestF10FiveDistinctErrorTexts(t *testing.T) {
	for _, v := range versions() {
		seen := map[string]string{}
		for _, condition := range referenceErrors(v).all() {
			if condition.err == nil {
				t.Errorf("%s: the %s condition produced no error", v.name, condition.label)
				continue
			}
			text := condition.err.Error()
			if text == "" {
				t.Errorf("%s: the %s condition produced an empty error text", v.name, condition.label)
			}
			if previous, clash := seen[text]; clash {
				t.Errorf("%s: the %s and %s conditions share the text %q; a caller who prints it learns nothing about which fired",
					v.name, previous, condition.label, text)
			}
			seen[text] = condition.label
		}
		if len(seen) != 5 {
			t.Errorf("%s: %d distinct error texts across the five conditions, want 5", v.name, len(seen))
		}
	}
}

// TestF16ErrorIdentity asserts the channel a caller has whether or not anybody
// designed it: errors are comparable interface values, so == between two of
// them answers something.
//
// What it answers here is "the same condition fired", and that holds only
// because each condition returns one reused package-level value. A fresh
// errors.New per call would make two identical failures compare unequal for no
// reason a caller could act on, and a comparable struct error type would make
// two different conditions compare equal if their texts matched.
func TestF16ErrorIdentity(t *testing.T) {
	for _, v := range versions() {
		// The same condition, reached twice by different arguments, is the
		// same value. Reaching it by different arguments is the point: a
		// per-call value would still compare equal to itself.
		sameCondition := []struct {
			label string
			first error
			again error
		}{
			{"size", v.newCache(0).err, v.newCache(-7).err},
			{"two-queue size", v.newTwoQueue(0).err, v.newTwoQueue(1).err},
			{"recent ratio range", v.newTwoQueueParams(100, -1, 0.5).err, v.newTwoQueueParams(4, 9, 0.5).err},
			{"ghost ratio range", v.newTwoQueueParams(100, 0.25, 2).err, v.newTwoQueueParams(4, 0.25, -3).err},
			{"derived size zero", v.newTwoQueueParams(100, 0.25, 0).err, v.newTwoQueueParams(4, 1, 0).err},
		}
		for _, c := range sameCondition {
			if c.first == nil || c.again == nil {
				t.Errorf("%s: the %s condition did not fire for both of its arguments", v.name, c.label)
				continue
			}
			if c.first != c.again {
				t.Errorf("%s: two %s failures compare unequal; one condition must return one value", v.name, c.label)
			}
		}

		// Any two different conditions compare unequal.
		all := referenceErrors(v).all()
		for i := range all {
			for j := i + 1; j < len(all); j++ {
				if all[i].err == all[j].err {
					t.Errorf("%s: the %s and %s conditions return the same value; == cannot tell them apart",
						v.name, all[i].label, all[j].label)
				}
			}
		}
	}
}

// TestF11NoMethodReturnsAnError asserts the shape of the failure surface: two
// channels and no third. A constructor returns an error; a method never does.
//
// Absence and emptiness are reported by a bool — a read of a missing key is not
// a failure, and giving it an error would make callers write handling for the
// ordinary case.
func TestF11NoMethodReturnsAnError(t *testing.T) {
	errorInterface := reflect.TypeOf((*error)(nil)).Elem()

	for _, s := range exportedSurfaces() {
		for i := range s.typ.NumMethod() {
			method := s.typ.Method(i)
			for out := range method.Type.NumOut() {
				if method.Type.Out(out) == errorInterface {
					t.Errorf("%s.%s returns an error; only constructors do", s.label, method.Name)
				}
			}
		}
	}
}
