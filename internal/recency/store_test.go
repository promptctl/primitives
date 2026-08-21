package recency

import "testing"

// The store's own rows of the constructor grid. They are asserted here because
// this is the only place they are reachable: the store is internal by ruling,
// so no test outside the module can name its constructor.
//
// Both instantiations are driven — the concrete one the generic package uses
// and the any-typed one the interface package uses — because they are two
// separate compilations of one generic body and a constraint mistake shows up
// in exactly one of them.

func TestNewStoreRejectsNonPositiveCapacity(t *testing.T) {
	for _, capacity := range []int{-7, -1, 0} {
		concrete, err := NewStore[string, int](capacity, nil)
		if err == nil {
			t.Errorf("NewStore[string, int](%d) was accepted, want rejected", capacity)
		}
		if concrete != nil {
			t.Errorf("NewStore[string, int](%d) returned a non-nil store alongside its error", capacity)
		}

		anyTyped, err := NewStore[any, any](capacity, nil)
		if err == nil {
			t.Errorf("NewStore[any, any](%d) was accepted, want rejected", capacity)
		}
		if anyTyped != nil {
			t.Errorf("NewStore[any, any](%d) returned a non-nil store alongside its error", capacity)
		}
	}
}

// TestNewStoreCapacityErrorIsOneValue asserts the same identity rule the public
// errors carry: one condition, one reused value.
func TestNewStoreCapacityErrorIsOneValue(t *testing.T) {
	_, first := NewStore[string, int](0, nil)
	_, again := NewStore[any, any](-3, nil)
	if first != again {
		t.Errorf("two capacity rejections compare unequal (%v, %v); one condition must return one value", first, again)
	}
}

// TestNewStoreAcceptsCapacityOne pins the smallest store the least-recently-used
// policy can express. It is the boundary the two-queue rule sits one step above.
func TestNewStoreAcceptsCapacityOne(t *testing.T) {
	callback := func(_ string, _ int) {}

	withCallback, err := NewStore[string, int](1, callback)
	if err != nil {
		t.Errorf("NewStore[string, int](1, cb) was rejected: %v", err)
	}
	if withCallback == nil {
		t.Error("NewStore[string, int](1, cb) returned a nil store with no error")
	}

	withoutCallback, err := NewStore[string, int](1, nil)
	if err != nil {
		t.Errorf("NewStore[string, int](1, nil) was rejected: %v", err)
	}
	if withoutCallback == nil {
		t.Error("NewStore[string, int](1, nil) returned a nil store with no error")
	}
}

// TestStoreRoundTrips is the store's own smoke test at this stage: what goes in
// comes back out, and what was never put in reports absent.
func TestStoreRoundTrips(t *testing.T) {
	store, err := NewStore[string, int](8, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}

	if store.Add("a", 1) {
		t.Error("Add into an empty store reported an eviction")
	}
	if value, ok := store.Get("a"); !ok || value != 1 {
		t.Errorf(`Get("a") = (%d, %v), want (1, true)`, value, ok)
	}
	if value, ok := store.Peek("a"); !ok || value != 1 {
		t.Errorf(`Peek("a") = (%d, %v), want (1, true)`, value, ok)
	}
	if !store.Contains("a") {
		t.Error(`Contains("a") reported the key absent`)
	}

	if _, ok := store.Get("absent"); ok {
		t.Error(`Get("absent") reported a value`)
	}
	if store.Contains("absent") {
		t.Error(`Contains("absent") reported the key present`)
	}
	if store.Remove("absent") {
		t.Error(`Remove("absent") reported an entry removed`)
	}

	if !store.Remove("a") {
		t.Error(`Remove("a") reported nothing removed`)
	}
	if store.Contains("a") {
		t.Error(`Contains("a") still reports the key after Remove`)
	}
}

// TestStoreOrAddVariants pins the two methods whose names promise they only
// write when the key is absent.
func TestStoreOrAddVariants(t *testing.T) {
	store, err := NewStore[string, int](8, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}

	if present, _ := store.ContainsOrAdd("k", 1); present {
		t.Error("ContainsOrAdd reported a key present in an empty store")
	}
	if value, ok := store.Get("k"); !ok || value != 1 {
		t.Errorf("ContainsOrAdd did not store the value: Get = (%d, %v)", value, ok)
	}
	if present, _ := store.ContainsOrAdd("k", 2); !present {
		t.Error("ContainsOrAdd reported an existing key absent")
	}
	if value, _ := store.Get("k"); value != 1 {
		t.Errorf("ContainsOrAdd overwrote an existing entry: got %d, want 1", value)
	}

	previous, present, _ := store.PeekOrAdd("k", 3)
	if !present || previous != 1 {
		t.Errorf("PeekOrAdd on an existing key returned (%d, %v), want (1, true)", previous, present)
	}
	if value, _ := store.Get("k"); value != 1 {
		t.Errorf("PeekOrAdd overwrote an existing entry: got %d, want 1", value)
	}

	previous, present, _ = store.PeekOrAdd("fresh", 9)
	if present || previous != 0 {
		t.Errorf("PeekOrAdd on an absent key returned (%d, %v), want (0, false)", previous, present)
	}
	if value, ok := store.Get("fresh"); !ok || value != 9 {
		t.Errorf("PeekOrAdd did not store the value: Get = (%d, %v)", value, ok)
	}
}
