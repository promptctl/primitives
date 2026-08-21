package twoqueue

import "testing"

// The public constructors drive every row of the accept/reject grid, so what is
// worth asserting here is the thing only reachable from inside: that a Params
// carries exactly the arguments that were accepted, and that a rejected call
// yields the zero value rather than a partly-filled one.

func TestParseParamsCarriesTheAcceptedArguments(t *testing.T) {
	params, err := ParseParams(100, 0.25, 0.5)
	if err != nil {
		t.Fatalf("ParseParams(100, 0.25, 0.5): %v", err)
	}
	if got := params.Capacity(); got != 100 {
		t.Errorf("Capacity() = %d, want 100", got)
	}
	if got := params.RecentRatio(); got != 0.25 {
		t.Errorf("RecentRatio() = %v, want 0.25", got)
	}
	if got := params.GhostRatio(); got != 0.5 {
		t.Errorf("GhostRatio() = %v, want 0.5", got)
	}
}

// TestParseParamsYieldsNothingOnRejection asserts there is no partly-filled
// Params to mistake for a checked one. The zero value carries a capacity of
// zero, which no accepted call can produce, so a Params that escaped without
// passing the checks would be visible rather than plausible.
func TestParseParamsYieldsNothingOnRejection(t *testing.T) {
	rejected := []struct {
		label    string
		capacity int
		recent   float64
		ghost    float64
	}{
		{"capacity below two", 1, 0.25, 0.5},
		{"recent ratio out of range", 100, 2, 0.5},
		{"ghost ratio out of range", 100, 0.25, 2},
		{"derived size zero", 100, 0.25, 0},
	}
	for _, c := range rejected {
		params, err := ParseParams(c.capacity, c.recent, c.ghost)
		if err == nil {
			t.Errorf("%s: accepted, want rejected", c.label)
			continue
		}
		if params != (Params{}) {
			t.Errorf("%s: returned %+v alongside its error, want the zero value", c.label, params)
		}
	}
}
