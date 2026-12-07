# primitives

Small, self-contained Go building blocks owned by promptctl and licensed MIT.
No dependencies outside the standard library.

The module is one home for several unrelated primitives rather than one module
each: three primitives in three modules would be three SBOM rows, three release
cadences and three rebases where one will do.

```
go get github.com/promptctl/primitives
```

## Packages

**`lru`** — fixed-capacity caches generic over key and value: a
least-recently-used cache, and a two-queue cache that keeps a burst of one-off
keys from flushing the entries a caller keeps returning to.

**`lruany`** — the same two caches for callers that predate type parameters,
with keys and values as `any`. Same method sets, same behaviour. New code should
prefer `lru`, which catches at compile time the type confusions this one can
only discover at run time.

**`filelock`** — a kernel-enforced advisory file lock (POSIX flock(2), Win32
LockFileEx) behind two surfaces: `Acquire`, a shared/exclusive acquisition
loop that reports contention as a value, and `Lock`, a reusable exclusive
handle with non-blocking, deadline-bounded, and blocking takes. A hold dies
with its process — SIGKILL included — so exclusive acquisition doubles as
kernel-attested liveness evidence.

Every type in the cache packages is safe for concurrent use; a `filelock.Lock`
handle models one holder (use one handle, or one `Acquire` call, per
prospective holder).

```go
cache, err := lru.New[string, int](1024)
if err != nil {
    return err
}
cache.Add("answer", 42)
value, ok := cache.Get("answer")
```

Construction is the only place an error comes from. No method returns one:
absence and emptiness are reported by a bool, because a read of a missing key is
an ordinary answer rather than a failure.

## Provenance

The cache packages are a clean-room reimplementation, written by an agent that
never read the MPL-2.0 library they replace. [PROVENANCE.md](PROVENANCE.md) is
the record: what was read, the sandbox that enforced it, and every ruling and
known difference. Changes made after integration are recorded one by one in
[PROVENANCE-ATTESTATIONS.md](PROVENANCE-ATTESTATIONS.md). Read both before
relying on the MIT claim — that is what they are there for.

The filelock package rests on a different ground: it is this org's own
pre-existing MIT lock primitive moved here, plus a handle surface written
against the black-box contract of its Apache-2.0 call sites — nothing in it
reimplements the LGPL module it displaces. Its record is the
`links-licensing-c0ce.4` section of
[PROVENANCE-ATTESTATIONS.md](PROVENANCE-ATTESTATIONS.md).
