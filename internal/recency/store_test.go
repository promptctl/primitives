package recency

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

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

// The subordinate layer's own legs of the whole-module conditions. They are
// here because this is the only place the store is reachable: it is internal by
// ruling, so no test outside the module can name it, and a claim asserted only
// against the top-level caches would leave this layer unmeasured.

// TestStoreEmptySlicesAreNotNil is R7 at the subordinate layer, both
// instantiations. The two are separate compilations of one generic body.
func TestStoreEmptySlicesAreNotNil(t *testing.T) {
	concrete, err := NewStore[string, int](8, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}
	if keys := concrete.Keys(); keys == nil || len(keys) != 0 {
		t.Errorf("Keys on an empty Store[string, int] = %#v, want an empty non-nil slice", keys)
	}
	if values := concrete.Values(); values == nil || len(values) != 0 {
		t.Errorf("Values on an empty Store[string, int] = %#v, want an empty non-nil slice", values)
	}

	anyTyped, err := NewStore[any, any](8, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}
	if keys := anyTyped.Keys(); keys == nil || len(keys) != 0 {
		t.Errorf("Keys on an empty Store[any, any] = %#v, want an empty non-nil slice", keys)
	}
	if values := anyTyped.Values(); values == nil || len(values) != 0 {
		t.Errorf("Values on an empty Store[any, any] = %#v, want an empty non-nil slice", values)
	}
}

// TestStoreOrderingSequence is the recency order asserted directly at this
// layer, step by step. The top-level caches delegate here, so a failure at this
// layer is the real location of a failure seen up there.
func TestStoreOrderingSequence(t *testing.T) {
	store, err := NewStore[string, int](8, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}

	assertOrder := func(label string, want ...string) {
		t.Helper()
		got := store.Keys()
		if len(got) != len(want) {
			t.Errorf("%s: keys are %v, want %v", label, got, want)
			return
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: keys are %v, want %v", label, got, want)
				return
			}
		}
	}

	store.Add("a", 1)
	store.Add("b", 2)
	store.Add("c", 3)
	assertOrder("after three adds", "a", "b", "c")

	store.Get("b")
	assertOrder("after Get(b)", "a", "c", "b")

	store.Peek("a")
	assertOrder("after Peek(a)", "a", "c", "b")

	store.Contains("c")
	assertOrder("after Contains(c)", "a", "c", "b")

	store.Add("a", 11)
	assertOrder("after Add over the present key a", "c", "b", "a")
}

// TestStoreEvictsLeastRecentAtCapacity asserts that once a store is full, the
// next new key displaces exactly the least recently used entry, announces only
// that one, and leaves the store at its capacity.
func TestStoreEvictsLeastRecentAtCapacity(t *testing.T) {
	const capacity = 4096
	var announced []int
	store, err := NewStore[int, int](capacity, func(key, _ int) { announced = append(announced, key) })
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}
	for key := range capacity {
		if store.Add(key, key) {
			t.Fatalf("Add(%d) below capacity reported an eviction", key)
		}
	}
	// Key 0 is the oldest until this read makes it the newest, leaving key 1
	// the least recently used.
	store.Get(0)

	if !store.Add(capacity, capacity) {
		t.Fatalf("Add(%d) at capacity reported no eviction", capacity)
	}
	if len(announced) != 1 || announced[0] != 1 {
		t.Errorf("evicted keys are %v, want [1]", announced)
	}
	if store.Contains(1) {
		t.Error("the least recently used key 1 is still present")
	}
	if !store.Contains(0) || !store.Contains(capacity) {
		t.Error("the refreshed key 0 or the new key is missing")
	}
	if got := store.Len(); got != capacity {
		t.Errorf("Len() = %d, want %d", got, capacity)
	}
}

// TestStoreConcurrentUseIsSafe is R12's subordinate leg, driving the identical
// method mix the top-level harness drives.
//
// This layer is safe by ruling rather than by inheritance, and the ruling was
// made on maintenance grounds: an unsynchronised map does not race quietly. It
// halts the process with a fatal error that no recover catches, so a caller who
// misused an unsafe version of this type would lose the program rather than get
// a wrong answer.
func TestStoreConcurrentUseIsSafe(t *testing.T) {
	const goroutines = 8
	const operations = 3000

	store, err := NewStore[string, int](64, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		var wg sync.WaitGroup
		for worker := range goroutines {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range operations {
					key := fmt.Sprintf("k%d", (worker*7+i)%128)
					switch i % 13 {
					case 0, 1, 2:
						store.Add(key, i)
					case 3, 4, 5:
						store.Get(key)
					case 6:
						store.Peek(key)
					case 7:
						store.Contains(key)
					case 8:
						store.ContainsOrAdd(key, i)
					case 9:
						store.PeekOrAdd(key, i)
					case 10:
						store.Remove(key)
					case 11:
						store.RemoveOldest()
						store.GetOldest()
						store.Len()
					case 12:
						store.Keys()
						store.Values()
						if i%(operations/4) == 0 {
							store.Purge()
						}
					}
				}
			}()
		}
		wg.Wait()
	}()

	select {
	case <-finished:
	case <-time.After(60 * time.Second):
		t.Fatal("the concurrent workload did not finish; the store deadlocked")
	}
}

// TestStoreResizeGrid is Z6's subordinate-LRU leg: the same return contract on
// the layer both public caches delegate to, asserted by literal expected value.
func TestStoreResizeGrid(t *testing.T) {
	grid := []struct {
		occupancy   int
		size        int
		wantRemoved int
		wantLen     int
	}{
		{3, 5, 0, 3},
		{3, 3, 0, 3},
		{3, 2, 1, 2},
		{3, 1, 2, 1},
		{3, 0, 3, 0},
		{3, -2, 3, 0},
		{1, 0, 1, 0},
		{1, -2, 1, 0},
		{0, -2, 0, 0},
		{4, -5, 4, 0},
	}

	for _, row := range grid {
		store, err := NewStore[string, int](8, nil)
		if err != nil {
			t.Fatalf("constructing a store: %v", err)
		}
		for i := range row.occupancy {
			store.Add(fmt.Sprintf("k%d", i), i)
		}
		if got := store.Len(); got != row.occupancy {
			t.Fatalf("could not reach occupancy %d, Len is %d", row.occupancy, got)
		}

		if removed := store.Resize(row.size); removed != row.wantRemoved {
			t.Errorf("at occupancy %d, Resize(%d) returned %d, want %d",
				row.occupancy, row.size, removed, row.wantRemoved)
		}
		if got := store.Len(); got != row.wantLen {
			t.Errorf("at occupancy %d, Resize(%d) left Len at %d, want %d",
				row.occupancy, row.size, got, row.wantLen)
		}
	}
}

// TestStoreResizeToNegativeTerminates is the loop's termination condition,
// stated as the thing it protects against. A trim that ran while the occupancy
// exceeded a negative capacity would keep going past empty, reaching for an
// oldest entry that is the list's own sentinel.
func TestStoreResizeToNegativeTerminates(t *testing.T) {
	store, err := NewStore[any, any](4, nil)
	if err != nil {
		t.Fatalf("constructing a store: %v", err)
	}
	store.Add("a", 1)
	store.Add("b", 2)

	done := make(chan int, 1)
	go func() { done <- store.Resize(-100) }()

	select {
	case removed := <-done:
		if removed != 2 {
			t.Errorf("Resize(-100) removed %d, want 2", removed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Resize to a negative capacity did not terminate")
	}

	// And the emptied store is still a working store.
	if store.Resize(4) != 0 {
		t.Error("growing back from a negative capacity reported removals")
	}
	store.Add("c", 3)
	if value, ok := store.Get("c"); !ok || value != 3 {
		t.Errorf("the store did not accept writes after a negative resize: Get = (%v, %v)", value, ok)
	}
}
