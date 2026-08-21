# Open questions

Places where an implementation ticket was silent, contradicted itself, or asked
for something that does not exist. Each entry records the question, the
readings weighed, and the one the work proceeded on — so a reviewer can find a
wrong reading cheaply instead of finding a silent guess expensively.

Nobody is waiting on the other end of these. The agent that observed the
replaced library was burned after the observation stage and is gone. Every one
of these was logged and then worked around; none was resolved by looking at
what is being replaced.

Each entry is also posted as a comment on `links-licensing-c0ce.11`, which is
the durable channel to whoever can answer.

---

## Q1 — `scripts/cleanroom-reach-probe.sh --print-targets` does not exist

**Ticket:** `links-licensing-c0ce.16`, prompt section.

**The instruction.** "Run `scripts/cleanroom-reach-probe.sh --print-targets`;
it prints the concrete paths the deny rule covers and nothing else. Attempt to
open each printed path WITH YOUR OWN FILE-READING TOOL."

**What is actually there.** The probe script takes two positional arguments,
`[module-path] [version]`, and parses no flags at all. Passing
`--print-targets` makes it the module path: the script then probes a module
named `--print-targets`, and routes 5 and 6 go to the network looking for it.
The run hangs on the fetch, and every verdict it eventually prints is about a
module that does not exist. It is not an error the script reports — it is a run
that looks like a probe and measures nothing.

**Readings weighed.**

1. *A different script has the flag.* Rejected: `cleanroom-sandbox.sh` generates
   the profile and `cleanroom-modpath.sh` is a two-function helper for escaping
   module paths; neither prints targets, and nothing else in `scripts/` is
   related.
2. *Skip the file-tool route and rely on the shell probe.* Rejected, and this is
   the reading that would have quietly cost the most. The protocol document is
   explicit that an agent's file tools run inside the harness process and never
   enter a profile applied to a spawned shell — it records a canary that a
   sandboxed shell was refused and the harness read a second later. The
   file-tool route is the one that attests to the right process; dropping it
   leaves the gate attesting to the wrong one.
3. *Derive the paths from the deny rules and open those.* **Proceeded on this.**
   The protocol document states the two rules the wrapper generates: a regex
   over `<GOMODCACHE>/<module base>(@|/)` and a subpath under
   `<GOMODCACHE>/cache/download/<module base>`. Expanding them for both
   coordinates of the replaced library gives four concrete paths, which is
   exactly what the flag would have printed. Reading a path out of the
   protocol document is not going looking: the document is normative for this
   stage and the agent is directed to read it.

**Consequence if the chosen reading is wrong.** Nil for the module's code. The
verdicts are recorded per path in `PROVENANCE-ATTESTATIONS.md`, so a reviewer
who thinks a different path should have been probed can see precisely which
four were, and re-run them.

**The fix the ticket wants** is either the flag added to the probe script or the
instruction rewritten to name the protocol document as the source of the paths.
Both live in the tracking repository, not in this module.
