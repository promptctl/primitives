# Provenance of the cache packages

The `lru` and `lruany` packages in this module were written by an agent that
never read the library they replace. This document is how you can tell.
Changes made after integration, outside that wall, are recorded one by one in
[PROVENANCE-ATTESTATIONS.md](PROVENANCE-ATTESTATIONS.md), each with what its
author read.

They replace `github.com/hashicorp/golang-lru` (v1.0.2) and
`github.com/hashicorp/golang-lru/v2` (v2.0.7), which are MPL-2.0. This module is
MIT, and that claim is only worth what its provenance is worth: an MIT
assertion nobody can substantiate is worse than the honest copyleft row it
replaced, because the whole point of an SBOM is being believed.

The question a reviewer asks is not "is this independent." It is "how do you
know." A recollection cannot answer that. What follows is the process, the
mechanism that enforced it, and the complete list of what the implementer read.

## How the work was divided

Four stages, each a fresh agent, described in full in
`design-docs/clean-room-reimplementation.md` in the tracking repository. The
first agent read the original and wrote down only what it observably does. The
second stripped that description of anything saying *how*. The third turned the
stripped description into implementation tickets. The fourth — the author of
every line in this module — worked from those tickets, inside a sandbox where
the original could not be opened.

Agents do not move down the chain. An agent that has read a stage's inputs is
finished when that stage is. So the wall is not a promise anyone makes; it is
the fact that the later agents were never given the thing.

One agent performed stage 4 in a single session, implementing tickets
`links-licensing-c0ce.16` through `.22` in order. The protocol calls for a fresh
agent per stage, not per ticket, so that is one isolation event and it is
attested once. Per-ticket sections in
[PROVENANCE-ATTESTATIONS.md](PROVENANCE-ATTESTATIONS.md) record what each ticket
read; all seven have one.

## What the implementer read

The complete list. Nothing else was consulted at any point.

- The seven implementation tickets, `links-licensing-c0ce.16` through `.22`,
  and the epic text they carry. These are the only artifact that crossed into
  implementation.
- `design-docs/clean-room-reimplementation.md`, the protocol document. It
  describes the process, not the component, so it is not a contaminating
  artifact.
- `scripts/cleanroom-reach-probe.sh` and its output, used to verify isolation.
- The Go language specification and standard library documentation, already
  held: `sync`, `reflect`, `go/ast`, `go/parser`, `os/exec`, `runtime`,
  `math/rand/v2`, `testing`; and the language rules for map key hashing, the
  `comparable` constraint, IEEE-754 comparison against NaN, float-to-int
  truncation, and deferred-call ordering.
- **Public literature: the 2Q admission policy of Johnson and Shasha, VLDB
  1994.** The two-queue cache implements that published algorithm. It is cited
  rather than merely used, because a record that omitted where an algorithm came
  from leaves the reader to guess, and the guess this module exists to prevent
  is "from the thing it replaced."
- The ordinary textbook construction of a least-recently-used cache — a hash map
  from key to node paired with a list ordered by use — which is standard data
  structures material.
- This module's own source, tests and benchmark output.

Not read, in any form, at any point: the replaced library's source, its tests,
its documentation, its doc comments, its module archive, any mirror or fork of
it, any article or search result quoting it, and any documentation generated
from it.

This document deliberately contains no description of what the replaced library
does. A provenance record that helpfully recapped that behavior would have moved
the contamination into the document meant to disprove it.

## The mechanism, and what it actually closed

The stage-4 agent process was launched wrapped in a macOS seatbelt profile:

```
scripts/cleanroom-sandbox.sh --deny github.com/hashicorp/golang-lru -- <agent command>
```

One `--deny` covers both coordinates. The module path carries no major-version
suffix, and the generated rule walls off every version and every `/vN` variant,
including the retained download archive.

The process itself is wrapped, not the shell commands it runs. That distinction
is the whole mechanism: an agent's file-reading tools run inside the harness
process, so a profile applied only to spawned shells would leave the tool that
actually reads files entirely outside it. Both routes were exercised and both
are recorded. Every filesystem route to the original was refused with `EPERM` —
by the shell and by the harness's own file tool. `EPERM` rather than `ENOENT` is
what makes that a proof: it says a path that exists was refused, where a
not-found error would say only that the wrong path was probed.

Per-route verdicts are in
[PROVENANCE-ATTESTATIONS.md](PROVENANCE-ATTESTATIONS.md).

### What it did not close

Two network routes stayed open, and stating so is not a caveat buried at the
bottom — it is the reason the rest is credible.

An agent needs network egress to reach its own API, so the sandbox could not run
offline. Without that, `go mod download` into a relocated cache and a `curl` of
the module archive both still work. Neither was used.

The residual is acceptable because of the *shape* of the two failures rather
than their likelihood. An unpacked module cache at a guessable path gets reached
by accident: a wide grep, a stack trace, a `go doc` that resolves further than
expected. The sandbox closes every one of those. Fetching a module that appears
in no ticket, in no `go.mod`, and in nothing the agent was told about is not an
accident — it is a decision, and no sandbox governs decisions. If stage 4 is
ever run somewhere with an egress allowlist, that closes these too.

### What this record cannot establish

It is written by the agent that did the work, so it cannot be its own audit. An
unburned reviewer — one that was never stage 4 — checks it before integration.
That reviewer holds the transcripts; this agent does not, and deliberately did
not go looking for them, since grepping a transcript for the replaced module's
path is itself a route to the coordinate the wall exists to keep out of reach.

## Rulings

Where the tickets left a question open, the answer was ruled rather than
guessed, and each ruling is recorded here with its reason. None of these is an
open question. If you find one that reads like a choice made by the
implementer without a stated reason, that is a defect.

**The adaptive-replacement cache type is not shipped.** Nothing in the consuming
build calls it, the generic version has no equivalent, and every exported symbol
is a maintenance obligation carried forever.

**One internal store, no exported subordinate surface, no interface.** Both
public packages are built from one implementation under `internal/`. Exporting
it would be surface this org maintains forever; re-exporting later is cheap and
un-exporting later is a breaking change.

**The two versions carry identical method sets.** Three methods exist on
`lruany` that the replaced library's older package lacked. Carrying those
absences forward would mean asserting and testing them and writing "on the types
that have this one" carve-outs throughout. They are listed under Additions
below.

**Truncation, in both places a ratio becomes a count** — the derived size in
`New2QParams` and the retention relation in the two-queue policy. Nothing
measured chose between truncation, ceiling and nearest; `int(float64(n) * r)`
truncates, so truncation is what the obvious expression already computes, and
one module should round one way.

**Five unexported error values, one per rejection condition.** Errors are
comparable in Go, so `==` between two of them answers something whether or not
anyone designed it. Here it answers "the same condition fired," which needs one
reused value per condition. They stay unexported, so none becomes a sentinel a
caller can name.

**A panic leaves the instance usable.** Every method defers its unlock without
exception, so a caller that recovers from an unhashable-key panic holds a cache
that still answers rather than one that hangs the next goroutine to touch it.
The zero-value case follows the same rule in the only form it can: a second call
panics again, promptly, instead of blocking.

**The range test is written `!(r >= 0 && r <= 1)`.** The natural form,
`r < 0 || r > 1`, is false on both halves for NaN — so a NaN ratio passes as
in-range, reaches the derived-size check where `NaN == 0` is also false, and
construction succeeds carrying a size Go converted from NaN by an
implementation-defined rule. A caller reaches NaN from ordinary arithmetic.

**Every type is safe for concurrent use, the internal store included.** The
two-queue type was never exercised concurrently in observation, and it is
required safe anyway: it is benchmarked under eight goroutines against one
shared instance, and an unsynchronised map does not race quietly there — it ends
the process with a fatal error no `recover` catches.

**`Resize` returns the count of entries it removed.**

**Degenerate capacity behaves the same across all three write paths.** Only
`Add` was observed after a resize to zero or below; `ContainsOrAdd` and
`PeekOrAdd` answer identically, because three ways of writing that disagree in
one degenerate state is a distinction nothing supports and every caller trips
over.

**A write into a zero-capacity cache fires the eviction callback once**, with
the pair just discarded. Never observed, and both answers were defensible. This
one keeps the eviction flag and the callback in step: no write reports an
eviction without a matching call.

**Callbacks are invoked after the critical section**, on pairs collected inside
it. The callback must see the removal already applied, so it cannot run early;
and it may call straight back into the same cache, which Go's non-reentrant
mutex makes impossible if it runs under the lock.

**A removed key, re-added, enters as new** — the same as after an eviction and
after a purge. Removal was never exercised against promotion state; three exits
that disagree about what re-entry means is a distinction nothing supports.

**Three things this module never does.** It reads no environment variable and no
configuration file; it holds no package-level mutable state; it starts no
goroutine that outlives the call that created it. The first holds by review —
an environment read leaves no trace to catch. The other two are tested.

## Divergences

Where this module knowingly behaves differently from what was observed of the
replaced library, and a caller could tell. Each is recorded with its reasoning
in [PROVENANCE-ATTESTATIONS.md](PROVENANCE-ATTESTATIONS.md).

- A rejecting constructor returns nil, where the replaced library's `New` and
  `NewWithEvict` returned an unusable non-nil pointer.
- The error surface is regularized: five per-condition errors and a size-first
  precedence, where the replaced library had four errors, one text shared by
  three unrelated conditions, and its ratio checks ahead of its size check.
- A panic leaves the instance usable, where the replaced library left it
  permanently blocked.
- The internal store is safe for concurrent use, where the replaced library's
  was not — its failure being a fatal runtime error that ends the process.
- `Resize` returns the number of entries removed, where the replaced library
  returned an expression that equals it everywhere anybody exercises it and
  reports removals that never happened below zero.
- `Purge` announces evictions in a deterministic order, where the replaced
  library's varied run to run. Nothing was done to obtain this and reproducing
  the non-determinism would mean adding a shuffle. No purge order is part of
  this module's contract.

## Additions

Surface this module ships that the replaced library did not: `lruany.Cache.Values`,
`lruany.TwoQueueCache.Resize`, and `lruany.TwoQueueCache.Values`. All three exist
on the generic version there and here. None can break a caller — adding a method
breaks no call — and the consuming build calls none of them.

## Open questions

One, logged and resolved in the working around it rather than answered. The full
entry, with the readings weighed, is in [OPEN-QUESTIONS.md](OPEN-QUESTIONS.md).

`links-licensing-c0ce.16` directs the agent to run
`scripts/cleanroom-reach-probe.sh --print-targets` to obtain the concrete paths
the deny rule covers. That flag does not exist; the script takes two positional
arguments, so the flag is read as a module path and the probe measures a module
that does not exist. The paths were derived instead from the deny rules the
protocol document specifies, which is the same source the flag would have
printed from, and every one is recorded with its verdict.

**Carried forward as a risk to nothing.** The gap is in the tracking
repository's tooling, not in this module, and the isolation it was meant to
verify was verified by the derived paths. The fix — add the flag, or point the
instruction at the protocol document — belongs to whoever maintains those
scripts. It was posted as a comment on `links-licensing-c0ce.11`.

## The benchmark

The consuming build puts this module on a read-heavy storage path, under
concurrency, on every read. A cache that is subtly slow there does not crash and
does not fail a test; it reads as "the database got slow," months later, with
nothing pointing back here.

Measured at integration on an Apple M2 Max, `go test -bench`, three runs at
`-benchtime 3s`:

| Type | ns/op | allocs/op |
|---|---|---|
| `lru.Cache` | 189 | 0 |
| `lru.TwoQueueCache` | 198 | 0 |

The shape is pinned in `internal/moduletest/benchmark_test.go` so that both
sides of the comparison are commensurable: eight goroutines against one shared
instance, 90% `Get` and 10% `Add`, capacity 1024 against a 4096-key working set
drawn uniformly, generic version. Four keys per slot is deliberate — the cache
runs saturated and misses are frequent, which is the state the storage path
actually reaches.

These numbers mean nothing alone. **The pre-change baseline is not here**, and
could not be produced here: that build links the module this process is denied,
so it cannot be compiled inside the profile, and widening the profile to allow
it would trade away the thing this module exists for. It is requested on
`links-licensing-c0ce.5`, to be run at the identical shape by an agent that was
never behind the wall — before integration starts, so the comparison exists
before anyone has a reason to want a particular answer from it.

## Verifying this yourself

At integration, `go test ./...` and `go test -race ./...` were both green, 97
tests, no skips.
Both matter: the concurrency conditions assert nothing without `-race`, and the
plain run is what a consumer's CI does by default.

The tests are derived from the implementation tickets and from nothing else. The
replaced library's test files are its expression exactly like its source, and
lifting assertions out of them would breach the wall exactly as lifting code
would.

Several conditions were checked by deliberately breaking the code and confirming
they failed, because a test that has never failed proves nothing:

- Adding an extra constant, an extra package-level function and an extra `Close`
  method to the surface — each caught.
- Writing the range test in its natural form — `New2QParams(100, NaN, 0.5)` then
  *succeeds*, building a cache on a NaN ratio.
- Reordering the argument checks — caught on exactly the two corners that pin
  the precedence.
- Removing the lock from one read method — the race detector reports it, so the
  concurrency harness does contend rather than merely run.
- Invoking the eviction callback under the lock — all four re-entrant calls
  deadlock and are reported as blocked.
- Dropping the `max(1, …)` term from the retention relation, and turning that
  relation into a hard partition — the first shuts a flood out entirely at small
  capacities, the second passes every contention case and fails the one that
  distinguishes a floor from a partition.
