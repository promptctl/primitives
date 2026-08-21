// Package moduletest holds the checks that span more than one of this
// module's packages: the shape of the exported surface, the module's silence,
// and the independence of separately constructed caches. It lives under
// internal/ and carries no non-test source, so it adds nothing a caller of the
// module can import.
package moduletest

import (
	"reflect"
	"sort"
	"testing"

	"github.com/promptctl/primitives/lru"
	"github.com/promptctl/primitives/lruany"
)

// The two method sets this module fixes, written once each rather than once
// per type. The two versions differ only in type parameterization, so a
// per-type copy of either list is a second source of truth that can drift from
// the first — and a drift between the versions is exactly what S2 exists to
// catch, which it could not do from a list that drifted with it.
//
// [LAW:one-source-of-truth]
var (
	cacheMethods = []string{
		"Add", "Contains", "ContainsOrAdd", "Get", "GetOldest", "Keys", "Len",
		"Peek", "PeekOrAdd", "Purge", "Remove", "RemoveOldest", "Resize", "Values",
	}
	twoQueueMethods = []string{
		"Add", "Contains", "Get", "Keys", "Len", "Peek", "Purge", "Remove",
		"Resize", "Values",
	}
)

// surface names one exported cache type by the pointer type callers hold,
// which is the type whose method set matters: every method in this module is
// declared on the pointer receiver.
type surface struct {
	label string
	typ   reflect.Type
	want  []string
}

// exportedSurfaces is the list of four types S2 covers. The type arguments
// chosen for the generic version are arbitrary — a method set does not vary
// with them — but they are deliberately different from each other so a
// signature check cannot pass by conflating key and value.
func exportedSurfaces() []surface {
	return []surface{
		{"lru.Cache", reflect.TypeOf(&lru.Cache[string, int]{}), cacheMethods},
		{"lruany.Cache", reflect.TypeOf(&lruany.Cache{}), cacheMethods},
		{"lru.TwoQueueCache", reflect.TypeOf(&lru.TwoQueueCache[string, int]{}), twoQueueMethods},
		{"lruany.TwoQueueCache", reflect.TypeOf(&lruany.TwoQueueCache{}), twoQueueMethods},
	}
}

func methodNames(t reflect.Type) []string {
	names := make([]string, 0, t.NumMethod())
	for i := range t.NumMethod() {
		names = append(names, t.Method(i).Name)
	}
	sort.Strings(names)
	return names
}

// TestS2MethodSets asserts the method set of all four exported types in both
// directions. Equality, not containment: a containment check passes a surface
// with extra methods on it, and an extra method is a permanent maintenance
// obligation this org would then be shipping by accident.
func TestS2MethodSets(t *testing.T) {
	for _, s := range exportedSurfaces() {
		got := methodNames(s.typ)
		want := append([]string(nil), s.want...)
		sort.Strings(want)

		if len(got) != len(want) {
			t.Errorf("%s: has %d methods, want %d\n got: %v\nwant: %v",
				s.label, len(got), len(want), got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: method set differs\n got: %v\nwant: %v", s.label, got, want)
				break
			}
		}
	}
}

// TestS2Counts states the counts on their own, because the numbers 14 and 10
// are named in the acceptance condition and a reader of a failure should not
// have to count a list to see which one moved.
func TestS2Counts(t *testing.T) {
	want := map[string]int{
		"lru.Cache": 14, "lruany.Cache": 14,
		"lru.TwoQueueCache": 10, "lruany.TwoQueueCache": 10,
	}
	for _, s := range exportedSurfaces() {
		if got := s.typ.NumMethod(); got != want[s.label] {
			t.Errorf("%s: %d methods, want %d", s.label, got, want[s.label])
		}
	}
}

// TestS4Asymmetries pins the two places where TwoQueueCache deliberately
// reports less than Cache. These are contract, and they are the kind of
// difference an implementer erases by accident while making the two types look
// alike.
func TestS4Asymmetries(t *testing.T) {
	// resultKinds returns the result types of one method, by kind, so the
	// assertion reads as the signature it is checking.
	resultKinds := func(t *testing.T, typ reflect.Type, method string) []reflect.Kind {
		t.Helper()
		m, ok := typ.MethodByName(method)
		if !ok {
			t.Fatalf("%s has no method %s", typ, method)
		}
		kinds := make([]reflect.Kind, 0, m.Type.NumOut())
		for i := range m.Type.NumOut() {
			kinds = append(kinds, m.Type.Out(i).Kind())
		}
		return kinds
	}

	cases := []struct {
		label  string
		typ    reflect.Type
		method string
		want   []reflect.Kind
	}{
		{"lru.Cache", reflect.TypeOf(&lru.Cache[string, int]{}), "Add", []reflect.Kind{reflect.Bool}},
		{"lru.Cache", reflect.TypeOf(&lru.Cache[string, int]{}), "Remove", []reflect.Kind{reflect.Bool}},
		{"lruany.Cache", reflect.TypeOf(&lruany.Cache{}), "Add", []reflect.Kind{reflect.Bool}},
		{"lruany.Cache", reflect.TypeOf(&lruany.Cache{}), "Remove", []reflect.Kind{reflect.Bool}},
		{"lru.TwoQueueCache", reflect.TypeOf(&lru.TwoQueueCache[string, int]{}), "Add", nil},
		{"lru.TwoQueueCache", reflect.TypeOf(&lru.TwoQueueCache[string, int]{}), "Remove", nil},
		{"lruany.TwoQueueCache", reflect.TypeOf(&lruany.TwoQueueCache{}), "Add", nil},
		{"lruany.TwoQueueCache", reflect.TypeOf(&lruany.TwoQueueCache{}), "Remove", nil},
	}
	for _, c := range cases {
		got := resultKinds(t, c.typ, c.method)
		if len(got) != len(c.want) {
			t.Errorf("%s.%s returns %v, want %v", c.label, c.method, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s.%s returns %v, want %v", c.label, c.method, got, c.want)
				break
			}
		}
	}
}

// TestS7NoLifecycleMethods asserts the absence of a teardown surface. S2's set
// equality already forbids these three names; this states the claim in its own
// words, because "the cache needs closing" is a belief a caller can form from
// silence, and the fix for it is a named check rather than an inference from a
// list.
func TestS7NoLifecycleMethods(t *testing.T) {
	for _, s := range exportedSurfaces() {
		for _, name := range []string{"Close", "Dispose", "Stop"} {
			if _, ok := s.typ.MethodByName(name); ok {
				t.Errorf("%s has a %s method; this module has no teardown surface", s.label, name)
			}
		}
	}
}

// TestS3NoSubordinateTypeInSignatures asserts that no exported method
// signature names a type from a subordinate package. Together with
// TestS3OnlyTwoImportablePackages this is the whole of S3: the store behind
// both versions stays unexported and unreachable, so it never becomes surface
// this org maintains forever.
func TestS3NoSubordinateTypeInSignatures(t *testing.T) {
	for _, s := range exportedSurfaces() {
		own := s.typ.Elem().PkgPath()
		for i := range s.typ.NumMethod() {
			m := s.typ.Method(i)
			for _, leaked := range foreignNamedTypes(m.Type, own, map[reflect.Type]bool{}) {
				t.Errorf("%s.%s signature names %s, which is outside %s",
					s.label, m.Name, leaked, own)
			}
		}
	}
}

// foreignNamedTypes walks a type and returns every named type in it that
// belongs to neither the universe block nor pkg. Unnamed composites (slices,
// funcs, pointers) contribute nothing themselves and are walked through.
func foreignNamedTypes(t reflect.Type, pkg string, seen map[reflect.Type]bool) []string {
	if seen[t] {
		return nil
	}
	seen[t] = true

	var found []string
	if t.Name() != "" && t.PkgPath() != "" && t.PkgPath() != pkg {
		found = append(found, t.PkgPath()+"."+t.Name())
	}

	switch t.Kind() {
	case reflect.Ptr, reflect.Slice, reflect.Array, reflect.Chan:
		found = append(found, foreignNamedTypes(t.Elem(), pkg, seen)...)
	case reflect.Map:
		found = append(found, foreignNamedTypes(t.Key(), pkg, seen)...)
		found = append(found, foreignNamedTypes(t.Elem(), pkg, seen)...)
	case reflect.Func:
		for i := range t.NumIn() {
			found = append(found, foreignNamedTypes(t.In(i), pkg, seen)...)
		}
		for i := range t.NumOut() {
			found = append(found, foreignNamedTypes(t.Out(i), pkg, seen)...)
		}
	case reflect.Struct:
		// Only exported fields. S3 governs exported identifiers, and the
		// caches deliberately hold the internal store in an unexported field —
		// which is the mechanism that keeps it off the surface, not a breach
		// of it. Walking unexported fields would report the very arrangement
		// this condition exists to require.
		for i := range t.NumField() {
			if field := t.Field(i); field.IsExported() {
				found = append(found, foreignNamedTypes(field.Type, pkg, seen)...)
			}
		}
	}
	return found
}

// The constants are untyped, and these declarations are the assertion: a
// constant that had acquired a type would satisfy exactly one line of each
// pair and fail to compile on the other. S8's values are checked at run time
// just below; untypedness can only be checked here, by the compiler.
//
// [LAW:types-are-the-program]
var (
	_ float32 = lru.Default2QRecentRatio
	_ float64 = lru.Default2QRecentRatio
	_ float32 = lru.Default2QGhostEntries
	_ float64 = lru.Default2QGhostEntries
	_ int     = lru.DefaultEvictedBufferSize
	_ float64 = lru.DefaultEvictedBufferSize

	_ float32 = lruany.Default2QRecentRatio
	_ float64 = lruany.Default2QRecentRatio
	_ float32 = lruany.Default2QGhostEntries
	_ float64 = lruany.Default2QGhostEntries
	_ int     = lruany.DefaultEvictedBufferSize
	_ float64 = lruany.DefaultEvictedBufferSize
)

func TestS8ConstantValues(t *testing.T) {
	floats := []struct {
		label string
		got   float64
		want  float64
	}{
		{"lru.Default2QRecentRatio", lru.Default2QRecentRatio, 0.25},
		{"lru.Default2QGhostEntries", lru.Default2QGhostEntries, 0.50},
		{"lruany.Default2QRecentRatio", lruany.Default2QRecentRatio, 0.25},
		{"lruany.Default2QGhostEntries", lruany.Default2QGhostEntries, 0.50},
	}
	for _, c := range floats {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.label, c.got, c.want)
		}
	}

	ints := []struct {
		label string
		got   int
		want  int
	}{
		{"lru.DefaultEvictedBufferSize", lru.DefaultEvictedBufferSize, 16},
		{"lruany.DefaultEvictedBufferSize", lruany.DefaultEvictedBufferSize, 16},
	}
	for _, c := range ints {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.label, c.got, c.want)
		}
	}
}
