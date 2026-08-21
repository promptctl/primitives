# Provenance attestations

This module is a clean-room reimplementation. It replaces a cache library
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

None recorded at `links-licensing-c0ce.16`. This ticket declares signatures and
constants; it implements no behavior that could diverge from anything.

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
