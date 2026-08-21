package moduletest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestS12ModuleDeclaration asserts the two lines of go.mod that are contract.
//
// The language floor is not a preference. links-licensing-c0ce.17 instantiates
// the generic cache with an interface key type, and an ordinary interface
// satisfies `comparable` only from Go 1.20 onward — declare less and that is
// not a failing test but a package that will not compile, reporting something
// about `comparable` that reads like a mistake in the type parameters rather
// than a version floor.
func TestS12ModuleDeclaration(t *testing.T) {
	root := moduleRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}

	var module, language string
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		switch fields[0] {
		case "module":
			module = fields[1]
		case "go":
			language = fields[1]
		}
	}

	if module != "github.com/promptctl/primitives" {
		t.Errorf("go.mod declares module %q, want %q", module, "github.com/promptctl/primitives")
	}
	if language != "1.25" {
		t.Errorf("go.mod declares go %q, want %q", language, "1.25")
	}
}

// attestations returns the text of the file the provenance record is built
// from. links-licensing-c0ce.22 has no other way to reach this stage: it holds
// no transcripts and is forbidden to go looking for any, so anything not
// written here is lost.
func attestations(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(moduleRoot(t), "PROVENANCE-ATTESTATIONS.md"))
	if err != nil {
		t.Fatalf("reading PROVENANCE-ATTESTATIONS.md: %v", err)
	}
	return string(body)
}

// TestAttestationSections asserts the file carries the four kinds of entry it
// exists to hold. An empty section is a fine answer; a missing one means a
// later ticket has nowhere to write.
func TestAttestationSections(t *testing.T) {
	body := attestations(t)
	for _, heading := range []string{
		"## Sandbox attestations",
		"## Additions",
		"## Divergences",
		"## Omissions",
	} {
		if !strings.Contains(body, heading) {
			t.Errorf("PROVENANCE-ATTESTATIONS.md has no %q section", heading)
		}
	}
}

// TestS14SurfaceAdditionsRecorded asserts the three methods this module chose
// to add are written down as choices. They are observable — by reflection, or
// by a call that no longer fails to compile — so an unrecorded addition is a
// difference someone else discovers and cannot account for.
func TestS14SurfaceAdditionsRecorded(t *testing.T) {
	body := attestations(t)
	for _, addition := range []string{
		"lruany.Cache.Values",
		"lruany.TwoQueueCache.Resize",
		"lruany.TwoQueueCache.Values",
	} {
		if !strings.Contains(body, addition) {
			t.Errorf("PROVENANCE-ATTESTATIONS.md does not record the addition of %s", addition)
		}
	}
}

// TestS13OmissionRecorded asserts the deliberately unshipped adaptive-
// replacement cache is recorded with its reasoning. In the normal case — where
// no consuming file turns out to call it — this entry is the only trace the
// decision ever leaves.
func TestS13OmissionRecorded(t *testing.T) {
	if body := attestations(t); !strings.Contains(body, "adaptive-replacement") {
		t.Error("PROVENANCE-ATTESTATIONS.md does not record the omitted adaptive-replacement cache type")
	}
}
