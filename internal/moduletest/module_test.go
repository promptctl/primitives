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

// TestF15DivergencesRecorded asserts that the three places this module
// knowingly behaves differently from what it replaces are written down.
//
// A divergence nobody recorded is indistinguishable from a mistake. These three
// are choices with reasons, and the reasons only survive if they are on paper —
// the agents that made them do not persist, and the ticket that assembles the
// provenance record reads this file and nothing else.
func TestF15DivergencesRecorded(t *testing.T) {
	body := attestations(t)
	for _, heading := range []string{
		"### A rejecting constructor returns nil",
		"### The error surface is regularized",
		"### A panic leaves the instance usable",
		"### The subordinate layer is safe for concurrent use",
		"### Resize returns the number of entries it removed",
		"### Purge announces evictions in a deterministic order",
		"### A write into a zero-capacity cache announces the discarded entry",
	} {
		if !strings.Contains(body, heading) {
			t.Errorf("PROVENANCE-ATTESTATIONS.md does not record the divergence %q", heading)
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

// TestQ17ReadmissionFindingRecorded asserts that how this module treats a key
// it once held is written down.
//
// Silence is not an answer here. The ticket that assembles the provenance
// record cannot tell an absent entry from an absent divergence, so the finding
// is recorded whether or not this implementation departs from it — and this one
// does not.
func TestQ17ReadmissionFindingRecorded(t *testing.T) {
	body := attestations(t)
	if !strings.Contains(body, "### A readmitted key is treated exactly as a new one") {
		t.Error("PROVENANCE-ATTESTATIONS.md does not record the readmission finding")
	}
	if !strings.Contains(body, "Johnson and Shasha") {
		t.Error("PROVENANCE-ATTESTATIONS.md does not cite the published algorithm the two-queue policy comes from")
	}
}

// provenance returns the text of the compiled provenance record.
func provenance(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(moduleRoot(t), "PROVENANCE.md"))
	if err != nil {
		t.Fatalf("reading PROVENANCE.md: %v", err)
	}
	return string(body)
}

// TestEveryStageIsAttested asserts that each implementing ticket left a section
// in the attestations file.
//
// A missing section is reported here as an unattested stage rather than
// silently omitted from the record. The attestation is what stands in for a
// transcript: the agents that wrote this module do not persist, and an
// unattested stage is one whose isolation nobody can check.
func TestEveryStageIsAttested(t *testing.T) {
	body := attestations(t)
	for _, ticket := range []string{
		"links-licensing-c0ce.16",
		"links-licensing-c0ce.17",
		"links-licensing-c0ce.18",
		"links-licensing-c0ce.19",
		"links-licensing-c0ce.20",
		"links-licensing-c0ce.21",
		"links-licensing-c0ce.22",
	} {
		if !strings.Contains(body, "### "+ticket) {
			t.Errorf("UNATTESTED STAGE: %s left no section in PROVENANCE-ATTESTATIONS.md", ticket)
		}
	}
}

// TestProvenanceRecordIsComplete asserts the compiled record carries what the
// reviewer it is written for needs.
//
// The record is the artifact the module's licence claim rests on, and it is the
// one most likely to drift once the code works: nothing else fails when a
// section of it goes missing.
func TestProvenanceRecordIsComplete(t *testing.T) {
	body := provenance(t)

	required := map[string]string{
		"the sources the implementer read":   "## What the implementer read",
		"the isolation mechanism":            "## The mechanism, and what it actually closed",
		"the honest residual":                "### What it did not close",
		"the limits of a self-audit":         "### What this record cannot establish",
		"the rulings":                        "## Rulings",
		"the divergences":                    "## Divergences",
		"the surface additions":              "## Additions",
		"the open questions, folded in":      "## Open questions",
		"the benchmark and its missing half": "## The benchmark",
	}
	for what, heading := range required {
		if !strings.Contains(body, heading) {
			t.Errorf("PROVENANCE.md does not carry %s (no %q section)", what, heading)
		}
	}

	// The published algorithm the two-queue policy comes from is cited, so a
	// reader is not left to guess where it came from.
	if !strings.Contains(body, "Johnson and Shasha") {
		t.Error("PROVENANCE.md does not cite the published algorithm the two-queue policy implements")
	}

	// The record says plainly that the baseline is not in it. A benchmark
	// presented without that sentence reads as a complete comparison.
	if !strings.Contains(body, "pre-change baseline is not here") {
		t.Error("PROVENANCE.md does not state that the pre-change baseline is absent")
	}
}
