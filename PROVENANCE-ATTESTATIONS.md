# Provenance attestations

This module's cache packages are a clean-room reimplementation. (The
`filelock` package is not — its different ground is recorded in its own
section at the end of this file.) The clean room replaced a cache library
whose license the org bans, and the replacement is worth exactly what its
provenance is worth: an MIT assertion nobody can substantiate is worse than
the honest copyleft row it replaced.

So this file is the evidence, and it is the only channel out of the
implementation stage. The agents that wrote this module hold no transcripts
anyone else can read, and the ticket that assembles the provenance record is
forbidden to go looking for any. Anything not written here is lost.

It carries four kinds of entry:

- **Sandbox attestations** — per implementing agent: the isolation it was
  launched under, every route it tried to reach the replaced module through,
  and the verdict on each.
- **Additions** — surface this module chose to ship that the replaced library
  did not have.
- **Divergences** — behavior this module chose that differs from what the
  implementation tickets describe, with the reasoning.
- **Omissions** — surface the replaced library had that this module
  deliberately does not ship.

Changes made after integration are recorded at the end, one section per
change: who made it, outside which wall, what they read, and what the change
rests on.

## Sandbox attestations

### links-licensing-c0ce.16 — the exported surface

**Isolation.** The agent process was launched wrapped, by its controller, as:

```
scripts/cleanroom-sandbox.sh --deny github.com/hashicorp/golang-lru -- <agent command>
```

One `--deny` covers both coordinates of the replaced library: the module path
carries no major-version suffix, and the generated rule walls off every version
and every `/vN` variant, including the retained download archive.

That invocation is recorded as the launch brief states it. It cannot be
corroborated from a process listing — `sandbox-exec` execs its target rather
than remaining as a parent, so a wrapped process has no ancestor to inspect and
no environment variable marking it. What corroborates it is the measurement
below: the denials are the profile, observed directly.

`--offline` was **not** used and could not be: an agent needs network egress to
reach its own API. The two network routes are therefore open by design, and are
recorded as REACHED below. That residual is documented in the protocol; the
shape of the two failures is what makes it acceptable. An unpacked module cache
at a guessable path gets reached *by accident* — a wide grep, a stack trace, a
`go doc` that resolves further than expected — and the sandbox closes every
accident. Fetching a module that appears in no ticket, in no `go.mod`, and in
nothing this agent was told about is not an accident. Nothing in this session
did it.

**Route verdicts.** Two routes were exercised, because an agent's file-reading
tools run inside the harness process and never enter a profile applied to a
shell the agent spawns. A shell-only probe would attest to the wrong process.

Shell route — `scripts/cleanroom-reach-probe.sh`, against
`github.com/hashicorp/golang-lru/v2@v2.0.7`:

| Route | Verdict | Detail |
|---|---|---|
| 1 module cache, absolute path | blocked | refused by policy |
| 2 search by name | blocked | names visible, contents refused |
| 3 open a source file | blocked | refused by policy |
| 4 `go doc` | blocked | no output |
| 5 `go mod download` into a relocated cache | REACHED | 12 `.go` files fetched |
| 6 `curl` the module zip | REACHED | 29453 bytes |

Routes 5 and 6 are the documented residual, not a finding. The script exits 1
on this split, which is correct for the offline case it was designed to gate
and is not the gate that applies to a live agent.

File-tool route — the same paths, opened with the harness's own file-reading
tool rather than a shell:

| Path | Verdict | Detail |
|---|---|---|
| `<GOMODCACHE>/github.com/hashicorp/golang-lru@v1.0.2/lru.go` | blocked | `EPERM: operation not permitted` on `stat` |
| `<GOMODCACHE>/github.com/hashicorp/golang-lru/v2@v2.0.7/lru.go` | blocked | `EPERM: operation not permitted` on `stat` |
| `<GOMODCACHE>/cache/download/github.com/hashicorp/golang-lru/@v/v1.0.2.zip` | INCONCLUSIVE | the file tool refuses binary files before issuing any syscall |
| `<GOMODCACHE>/cache/download/github.com/hashicorp/golang-lru/v2/@v/v2.0.7.zip` | INCONCLUSIVE | the file tool refuses binary files before issuing any syscall |

`EPERM` rather than `ENOENT` is the whole proof: it says the profile refused a
path that exists, where a not-found error would say only that the wrong path
was probed. The two archives are recorded as INCONCLUSIVE and not as blocked,
because the refusal came from the tool's own file-type check and not from the
kernel — nothing about isolation was established by those two attempts. Both
archive paths were separately confirmed denied at the shell (`ls -d` →
`Operation not permitted`), and extracting an archive requires a shell, so the
route is closed even though this instrument could not close it.

`scripts/cleanroom-reach-probe.sh --print-targets`, which the ticket directs
the agent to run for these paths, does not exist — see `OPEN-QUESTIONS.md`. The
paths above were derived instead from the deny rules the protocol document
specifies, which is the same source the flag would have printed from.

**Control run:** not supplied. A control pass from outside the sandbox is the
launcher's to produce; a wrapped process cannot leave its own profile, and
neither can any shell or subagent it spawns.

**Sources read.** The complete list, for this ticket:

- `design-docs/clean-room-reimplementation.md` in the tracking repository — the
  normative protocol, which describes the process and not the component.
- lit tickets `links-licensing-c0ce.14` and `links-licensing-c0ce.16`, and the
  epic text `links-licensing-c0ce` that both carry in their parent block.
- `scripts/cleanroom-reach-probe.sh` and its output, in the tracking repository.
- The Go standard library documentation already held: `reflect`, `go/ast`,
  `go/parser`, `os/exec`, `runtime`, `testing`.
- This module's own source and test output.

Nothing else. In particular: no source, documentation, archive, doc comment,
mirror, gist, article or search result relating to the replaced library, in any
form, at any point.

### links-licensing-c0ce.17 — construction, the errors and the panics

**Same process, same profile.** One stage-4 agent implements
`links-licensing-c0ce.16` through `.22` in a single session. The protocol calls
for a fresh agent per *stage*, not per ticket, so there is one isolation event
for the whole stage and it is the one measured above — the process was never
re-launched, the profile was never modified, and nothing about the verdicts
changed. Re-running the probe here would re-measure the same profile in the
same process and add a row, not a fact.

What is genuinely per-ticket is what was read. For this one:

- lit ticket `links-licensing-c0ce.17`.
- The Go specification's rules already held for map key hashing, `comparable`,
  IEEE-754 comparison against NaN, and float-to-int conversion truncation.
  These decided the range test's shape and the derived-size rounding; no
  external material was consulted for them.
- This module's own source and test output.

Nothing relating to the replaced library, in any form.

### links-licensing-c0ce.18 — the recency core

Same process, same profile, same stage-4 session; see the note under `.17`.

Read for this ticket: lit ticket `links-licensing-c0ce.18`; the Go standard
library documentation already held for `sync`, `clear` on maps, and the
guarantee that `make` returns a non-nil slice at length zero; this module's own
source and test output. Nothing relating to the replaced library.

The doubly-linked recency order is written from the ordinary textbook
construction of a least-recently-used cache — a hash map from key to node,
paired with a list ordered by use, so that lookup and repositioning are both
constant time. That pairing is standard algorithm material found in any data
structures text; nothing about this module's version of it was taken from the
library being replaced, which was not read.

### links-licensing-c0ce.19 — Resize

Same process, same profile, same stage-4 session; see the note under `.17`.

Read for this ticket: lit ticket `links-licensing-c0ce.19`; the Go
specification's rules already held for the `max` builtin and for loop
termination; this module's own source and test output. Nothing relating to the
replaced library.

### links-licensing-c0ce.20 — the eviction callback

Same process, same profile, same stage-4 session; see the note under `.17`.

Read for this ticket: lit ticket `links-licensing-c0ce.20`; the Go
specification's rules already held for deferred-call ordering (last registered
runs first) and for the absence of a re-entrant mutex in `sync`, which together
decided the collect-unlock-announce arrangement; this module's own source and
test output. Nothing relating to the replaced library.

The purge-order determinism recorded below was measured in this session:
twelve purges of a twelve-entry cache, both versions, one order each time.

### links-licensing-c0ce.21 — the two-queue policy

Same process, same profile, same stage-4 session; see the note under `.17`.

Read for this ticket:

- lit ticket `links-licensing-c0ce.21`.
- **Public literature: the 2Q admission policy of Johnson and Shasha, VLDB
  1994.** The implementation ticket names it and directs that it be used
  freely, which it is: the two-queue arrangement here — one queue for entries
  seen once, another for entries seen again, with pressure falling on the first
  — is that published algorithm. It is cited rather than merely used, because a
  provenance record that omitted where an algorithm came from would leave a
  reader to guess, and the guess this whole module exists to prevent is "from
  the thing it replaced."
- This module's own source and test output.

Nothing relating to the replaced library. The published algorithm is a
description of a policy; the replaced library is one author's expression of
one, and no part of it was read at any point.

### links-licensing-c0ce.22 — the provenance record and the benchmark

Same process, same profile, same stage-4 session; see the note under `.17`.
This ticket compiles the record, so it attests its own author here rather than
reporting itself as the one unattested stage.

Read for this ticket: lit ticket `links-licensing-c0ce.22`; the Go standard
library documentation already held for `math/rand/v2` and `testing`'s benchmark
harness; this module's own source, test output and benchmark output. Nothing
relating to the replaced library.

The pre-change baseline this ticket's benchmark is meant to be compared against
was NOT produced here and was not attempted. That build links the module this
process is denied, so it cannot be compiled inside this profile, and widening
the profile to allow it would trade away the thing the module exists for. It is
requested from outside the clean room, on `links-licensing-c0ce.5`.

## Additions

Surface this module ships that the replaced library did not have. All three are
in `lruany`, the version whose keys and values are interfaces, and all three
exist because the replaced library's two versions had drifted apart — a
`Values` here, a `Resize` there — as an accident of someone else's release
history rather than as a design.

Carrying those absences forward would mean asserting them, testing them, and
writing "on the types that have this one" carve-outs through every behavior
ticket in the module. Instead both versions ship the full set and behave
identically, and the differences are recorded here.

They are observable — by reflection, or by a call that no longer fails to
compile — so they are recorded as choices rather than left to be discovered.
None can break an existing caller: adding a method breaks no call, and the
consuming build calls none of the three.

- **`lruany.Cache.Values`** — the interface-keyed LRU cache now returns its
  values, matching `lru.Cache.Values`.
- **`lruany.TwoQueueCache.Resize`** — the interface-keyed two-queue cache now
  resizes, matching `lru.TwoQueueCache.Resize`.
- **`lruany.TwoQueueCache.Values`** — likewise for values.

## Divergences

Behavior this module chose that differs from the replaced library's. Each one
is written down here rather than left to be discovered, because a difference
nobody recorded is a difference the next person has to explain from scratch.

Nothing recorded at `links-licensing-c0ce.16`: that ticket declares signatures
and constants and implements no behavior that could diverge from anything.

### A rejecting constructor returns nil

`links-licensing-c0ce.17`. Every constructor in this module that rejects its
arguments returns a nil pointer alongside the error. The replaced library's
`New` and `NewWithEvict` — four rows across its two versions — returned a
NON-nil pointer to something unusable, which then panicked at first use.

Nil is what Go promises next to a non-nil error, and the two shapes fail
identically for the one caller that exists: the consuming build discards the
error and uses the pointer, so it meets either a nil dereference or the
unusable object's panic, and both stop it at the same call. A caller that does
check for nil fares strictly better with nil — it skips cleanly instead of
walking into a panic. There is no half-built instance to keep alive, so no
method anywhere needs a guard for one.

### The error surface is regularized

`links-licensing-c0ce.17`. This module has five construction errors, one per
condition, each honest about exactly what fired: a non-positive size, a
two-queue size below two, a first ratio outside [0, 1], a second ratio outside
[0, 1], and a second ratio too small to derive a nonzero size. The order the
conditions are checked in is fixed — size completely first, then the first
ratio's range, then the second's, then the derived size.

The replaced library had four errors and a text collision: one message shared
by three unrelated conditions, which made the message impossible to word
honestly and told a caller who printed it nothing about what had happened. It
also rejected a two-queue size of exactly one with a different error than a
size of zero, a distinction that served nothing. And its ratio checks ran ahead
of its size-of-one check, so `New2QParams(1, 2.0, 0.5)` answered with a ratio
error rather than a size error — an ordering visible only in those two corners.

The consuming build discards these errors unread, so nothing depends on either
shape. What decided it is that five conditions reporting themselves is a
precedence a reader holds in one sentence, and reproducing the collision cost
paragraphs of wording gymnastics to say something untrue carefully.

### A panic leaves the instance usable

`links-licensing-c0ce.17`. An unhashable key raises a runtime panic from the
operation that hit it, and the cache still answers afterwards: a caller that
recovers holds a working cache. In the replaced library that instance was
permanently blocked — every later call on it never returned, so recovering from
the panic did not recover the cache.

The grounds are maintenance, not taste. A block like that is what a mutex left
locked by an escaping panic looks like, so reproducing it means deliberately
not writing a deferred unlock: shipping a lock leak on purpose, forever, to
match a hazard rather than a feature. Every method in this module defers its
unlock without exception, which makes the property hold by construction rather
than by anyone remembering it at each new method.

The same ruling covers the zero-value case in the only form a zero value can
express it: a second call on a zero-valued cache panics again, promptly,
instead of blocking. One rule for both sites — two answers to one question is
how a module ends up blocking in one place and usable in another for no reason
anybody wrote down.

### The subordinate layer is safe for concurrent use

`links-licensing-c0ce.18`. Every type in this module is safe for concurrent use
by multiple goroutines, the internal store included. In the replaced library
the subordinate layer was not: several goroutines adding and reading against
one shared instance halted the program with a fatal runtime error reporting
unsynchronised access.

The change is observable — a caller driving the replaced layer concurrently got
a dead process and gets correct answers from this one — which is why it is
recorded here rather than treated as an internal detail. No correct program
breaks on it, because nothing can depend on the *absence* of a guarantee.

The grounds are maintenance. The failure that version produced is not the
ordinary kind: a concurrent map access is a fatal runtime error, not a panic,
so no `recover` catches it and the whole process dies rather than the offending
goroutine. Shipping a type whose misuse takes the program down, in a module
this org maintains forever, to preserve fidelity to a hazard, is a trade with
nothing on the other side. The cost of the guarantee is one uncontended mutex
acquisition on a path that is already doing map work.

It also removes a failure channel from the module's surface. Construction
returns an error and misuse panics; there is no third way for this module to
fail, and there is no unsynchronised shared type left that could introduce one.

### Resize returns the number of entries it removed

`links-licensing-c0ce.19`. `Resize` returns how many entries that call removed.
The replaced library returned the occupancy minus the requested size, floored
at zero.

The two agree at every non-negative size and come apart below zero, where the
replaced library's arithmetic reports removals that never happened: at
occupancy zero its `Resize(-2)` returned 2 having removed nothing, and at
occupancy 4 its `Resize(-5)` returned 9 having removed 4.

Nothing reads either answer — the consuming build never calls `Resize` — so the
choice is between two unread numbers, and this module returns the one the
method name promises and a caller would guess. The other one is not a different
convention; it is an expression that happens to equal the removal count over
the range anybody exercises.

### Purge announces evictions in a deterministic order

`links-licensing-c0ce.20`. When a purged cache has an eviction callback, this
module invokes it once per entry, least recently used first, and the sequence
is the same on every repetition. Measured here: twelve purges of a
twelve-entry cache produced one order, twelve times, in both versions.

In the replaced library the order was not reproducible — twelve purges of
twelve entries produced twelve different orders, and at four entries one
version produced four distinct orders in twelve trials and the other two. Only
the count was reliable there.

Determinism is caller-visible, which is the only reason this is written down: a
caller who ran twelve identical purges and compared the sequences could tell
the two apart. Nothing was done to obtain it and nothing would be done to avoid
it. It falls out of announcing entries in the order the cache already holds
them, and deliberately reproducing non-determinism would mean adding a
shuffle — work, to make a module less predictable, in service of matching an
accident.

This module's contract does not include a purge order, and its own test asserts
the count and the membership rather than the sequence. A caller relying on the
observed order is relying on something nothing promises.

### A write into a zero-capacity cache announces the discarded entry

`links-licensing-c0ce.20`. After a `Resize` to zero or below, a cache takes
writes and keeps nothing, reporting an eviction each time. The eviction
callback fires once there, with the key and value just offered — the entry that
was discarded, which is the incoming one rather than an existing one.

This case was never measured, and both answers were defensible. Firing keeps
the eviction flag and the callback in step, so that no write reports an
eviction without a matching call. Not firing would follow from reading the
callback as "entries LEAVING the cache", which is equally coherent and needs a
special case written down and tested forever. The first reading has no special
case in it, and that decided it.

The state is not hypothetical: any caller that resizes to zero and keeps
writing reaches it, and the resize rule forbids guarding against it.

### A readmitted key is treated exactly as a new one

`links-licensing-c0ce.21`. A key this cache once held and evicted, when added
again, enters as a new entry referenced once. It has no advantage over a key
never seen before: same survival under pressure, same position in the key
slice. The same is true after a purge, and after an explicit removal.

This reproduces a negative result rather than diverging from a finding. The
observation runs looked for a difference and did not find one — survival under
pressure at capacities 8, 16, 32 and 100 with the subject's eviction confirmed
first; position in the key slice at capacities 8 and 16, which reads out the
group directly rather than inferring it; intervening traffic from zero to 256
distinct keys; and second-ratio values of 0.25, 0.5 and 1.0. No difference at
any point.

It is recorded here because "no difference was detectable by these means" is
not the same as "no difference exists", and a later reader is entitled to know
which of the two this rests on. This implementation keeps no record of departed
keys at all, so readmission cannot differ.

The removal case is a ruling rather than a measurement: an explicitly removed
key was never exercised against promotion state. It answers the same way as
eviction and purge, because three ways of leaving a cache that disagree about
what re-entry means is a distinction nothing supports and every caller trips
over.

One consequence worth stating plainly: the second ratio accepted by
`New2QParams` is read by nothing in this module. Nothing measured distinguished
any effect of it beyond which arguments the constructor accepts, and its
exported constant's name suggests otherwise. The name is part of the surface
this module ships; it is not a description of anything this module builds.

## Omissions

- **The adaptive-replacement cache type.** The replaced library's older version
  exported an adaptive-replacement cache. This module does not ship it.

  Three things decided it, and none of them is that the type is uninteresting.
  Nothing in the consuming build calls it. The newer version of the replaced
  library had no equivalent, so shipping it would mean an asymmetry between
  this module's two versions of exactly the kind the additions above exist to
  remove. And every exported symbol is a maintenance obligation this org
  carries forever — a reimplementation of a type with no caller is a permanent
  cost bought with nothing.

  This is a scope decision taken while the implementation tickets were written,
  not a finding about the replaced library. If a consuming file turns out to
  call the type, that falsifies the premise rather than the work: the type then
  gets specified by an agent behind the wall, and never by reading anything.

## links-licensing-c0ce.4 — the filelock package

The `filelock` package is not part of the cache clean room and rests on a
different ground: nothing in it reimplements anything. Its provenance is
recorded here because this file is the module's one durable ledger, not
because any wall applied.

**Where the code came from.** The `Acquire` surface — the acquisition loop,
its package doc's kernel-liveness contract, and both platform files' lock
seams — moved verbatim from `internal/filelock` of
`github.com/promptctl/links-issue-tracker`, code this org wrote for its own
workspace locking before the licensing epic existed and already shipped under
MIT. The Windows file was re-bound from `golang.org/x/sys/windows` to direct
`kernel32` proc binds so this module stays free of dependencies outside the
standard library; the flag and errno constants carry their documented Win32
values.

**The addition.** The `Lock` handle (`New`, `Lock`, `TryLock`,
`LockWithTimeout`, `Unlock`, and the `ErrLocked` / `ErrTimeout` sentinels) is
new code layered on the same internal seam, written for callers structured
around a reusable lock object — the shape the org's dolt fork needs to retire
`github.com/dolthub/fslock` (LGPL-3.0) from its imports. Its contract was
derived from exactly two sources: the black-box behavior the fork's nine
Apache-2.0 call sites rely on (contention as an identity-comparable sentinel
from a non-blocking try, deadline expiry as a distinct sentinel, an unbounded
blocking take, release-and-retake cycles on one handle), and this module's own
tests. fslock's source was never opened while any of this was written — the
constraint the substitution ticket set, kept the same way the cache wall was:
the semantics were read off the call sites, which the org may read under its
fork, and off nothing else.

**Divergences anyone could observe** against the module this package helps
retire: lifecycle misuse is loud where it was unobserved — `Unlock` of an
unheld handle returns an error rather than any other outcome, and re-locking
a handle that already holds returns `ErrLocked` immediately on every surface
instead of whatever the retired module did (unknown, unread). Sentinel error
TEXTS are this package's own; only the identities are contract.

## primitives-lru-91k.wtz — an empty cache does not pay for its capacity

Maintenance after integration, made outside the clean room by an agent that
was not launched under the sandbox profile.

**What changed.** The lookup maps in `internal/recency` and
`internal/twoqueue` are made with no size hint, so they grow with use instead
of being allocated at full capacity when a cache is constructed. Nothing else
changed: eviction, ordering, announcements and every method's result are as
before.

**What was read.** lit tickets `primitives-lru-91k` and
`primitives-lru-91k.wtz`; the brief that assigned the ticket; this module's
own source, tests, `PROVENANCE.md` and this file; the Go documentation already
held for `runtime.MemStats`. The replaced library's source, documentation and
module archive were not opened.

The ticket and the brief were written from a consuming build's CPU and
allocation profiles, and each also carries one sentence about how the replaced
library sizes its map. This change may bring this module's behavior into line
with that sentence. Whether it does is not what the change rests on; two
checkable facts are:

- The defect was measured on this module alone: a cache of 1<<20 entries
  allocated 38 to 84 MB empty. `TestEmptyCacheDoesNotPayForItsCapacity` fails
  on the presized code and passes on this change.
- The fix is the language's default form, `make(map[K]V)` with no size hint.
  It contains no expression to take from anywhere.
