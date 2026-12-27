---
title: The Go memory model explained
description: The Go memory model explained - happens-before, synchronization with channels, mutexes and atomics, data races, and the race detector (-race).
---

# The Go memory model explained: happens-before, atomics and data races

> [!TIP]
> **In one minute**
>
> - The memory model says when a write in one goroutine is guaranteed to be seen by another: only when synchronization puts them in order (happens-before).
> - Channels, mutexes, `sync.Once`, `WaitGroup` and atomics create that order. Plain variables and `time.Sleep` do not, even when the program seems to work.
> - A data race is two goroutines using the same memory without that order, at least one writing. Races on strings, slices or interfaces can crash a program.
> - So run your tests with `-race`, knowing it only finds races in code that actually ran. One atomic protects one variable; use a mutex for several.

The [Go memory model](https://go.dev/ref/mem) answers one question: when one
goroutine writes a variable, under what conditions is another goroutine
guaranteed to see that write? The answer is **happens-before**, and the way to
get it is synchronization.

Example code: [`examples/08-memory-model`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/08-memory-model)

## Why "it worked when I ran it" is not enough

Compilers reorder and cache memory accesses, and CPUs reorder them too, as long
as a single goroutine cannot tell. Another goroutine can tell. Without
synchronization:

- a write may become visible late, or in a different order than written;
- a loop like `for !ready {}` may read `ready` once and spin forever;
- a multi-word value (a string, slice or interface) may be seen half-updated.

## Happens-before

Within one goroutine, statements happen in program order. Across goroutines,
order exists only through **synchronizing operations**. If a write `w`
happens before a read `r`, and no other write to that variable sits between
them, `r` sees `w`.

The edges the memory model guarantees, abridged:

| Operation | Happens before |
|---|---|
| `go f()` statement | the start of `f` |
| a send on a channel | the corresponding receive completes |
| closing a channel | a receive that returns because the channel is closed |
| the k-th receive on a channel with capacity C | the (k+C)-th send completes |
| `mu.Unlock()` (n-th call) | `mu.Lock()` (n+1-th call) returns |
| `once.Do(f)`: the return of `f` | the return of any `once.Do(f)` |
| an atomic write observed by an atomic read | that read (atomics are sequentially consistent) |

Happens-before is transitive, which is what makes these edges useful:

```mermaid
sequenceDiagram
    participant W as Writer goroutine
    participant C as channel done
    participant R as Reader goroutine
    W->>W: cfg = config{...}  (1)
    W->>C: close(done)  (2)
    C-->>R: <-done returns  (3)
    R->>R: read cfg  (4)
    Note over W,R: (1) before (2) by program order, (2) before (3) by the channel rule, (3) before (4) by program order, so (1) happens before (4)
```

The example implements this publication pattern three ways (channel, mutex,
atomic pointer), and each is race-free.

## Data races

A **data race** is two accesses to the same memory location from different
goroutines, at least one a write, at least one not atomic, and not ordered by
happens-before.

Go's guarantees for racy programs are stronger than C or C++ (where a race is
undefined behaviour): a read of a single machine-word-sized value sees some
value actually written to it. But races on multi-word values (strings,
slices, interfaces, structs) can produce values that were never written, which
can lead to crashes or memory corruption. Treat every race as a bug.

The memory model's advice:

> If you must read the rest of this document to understand the behavior of
> your program, you are being too clever. Don't be clever.

## The race detector

`go test -race` (also `go run -race`, `go build -race`) instruments memory
accesses and reports races that **actually happen during the run**. The
example keeps its deliberately broken code in `racy_test.go` behind a build
tag, so normal test runs and CI stay green:

```sh
go test -race -tags racedemo -run Racy ./examples/08-memory-model
```

Output, trimmed (from Go 1.25 on linux/amd64):

```text
WARNING: DATA RACE
Read at 0x00c0001a41c8 by goroutine 12:
  ...TestRacyCounter.func1()
      .../racy_test.go:25 +0x37
Previous write at 0x00c0001a41c8 by goroutine 9:
  ...TestRacyCounter.func1()
      .../racy_test.go:25 +0x49
...
    racy_test.go:30: n = 4000 (4000 expected if nothing was lost)
    testing.go:1617: race detected during execution of test
--- FAIL: TestRacyCounter (0.00s)
```

Note `n = 4000`: on this run no increment was lost, and the program looked
correct. The race detector still caught it, because it checks ordering, not
outcomes.

Limits of the race detector:

- It finds only races that occur in the executed code paths. Good test
  coverage with real concurrency matters.
- It slows programs down (typically 2-20x) and uses more memory (typically
  5-10x).
- It needs cgo on some platforms (for example Windows), and is supported on
  a fixed list of OS/architecture pairs.

## Atomics

`sync/atomic` operations are sequentially consistent in Go: all goroutines
observe atomic operations in one total order consistent with each goroutine's
program order. Prefer the typed API (`atomic.Int64`, `atomic.Bool`,
`atomic.Pointer[T]`) added in Go 1.19; it prevents mixing atomic and
non-atomic access to the same variable.

An atomic makes one variable safe. Two atomics updated separately are not a
transaction; if an invariant spans several fields, use a mutex.

## Common misconceptions

- **"Races on a bool or an int are harmless."** They are still races. The
  compiler may hoist the read out of a loop, and the values written before the
  flag are not guaranteed to be visible.
- **"`time.Sleep` makes the order deterministic."** Sleeping creates no
  happens-before edge. It only makes the bug rarer.
- **"`-race` found nothing, so there are no races."** It found none in the
  paths that ran.
- **"`sync.WaitGroup` is only for counting."** `Wait` returning happens after
  each `Done`, so it also publishes everything the workers wrote before
  calling `Done`.

## Check yourself

<details markdown="1">
<summary>1. Goroutine A sets <code>x = 1</code> then <code>ready = true</code>. Goroutine B loops until <code>ready</code> is true, then reads <code>x</code>. Is B guaranteed to read 1?</summary>

No. Plain variables create no happens-before edge. B may never see `ready`
change, or may see `ready == true` and a stale `x`. Use a channel, a mutex or
an `atomic.Bool`.
</details>

<details markdown="1">
<summary>2. Why does <code>close(done)</code> followed by <code>&lt;-done</code> in another goroutine make earlier writes visible?</summary>

The close happens before the receive that observes it, and happens-before is
transitive with program order on both sides.
</details>

<details markdown="1">
<summary>3. Why can a race on an interface or string variable crash a program?</summary>

They are multi-word values. A reader can see the type word from one write and
the data word from another, which can make the runtime treat memory as the
wrong type.
</details>

<details markdown="1">
<summary>4. Two counters are each updated with <code>atomic.Int64</code>. Can a reader see them in an inconsistent state?</summary>

Yes. Each update is atomic on its own; nothing makes the pair atomic. If the
two must agree, protect both with one mutex.
</details>

## References

- [The Go Memory Model](https://go.dev/ref/mem) (the authoritative document, revised in 2022)
- Russ Cox, [Memory Models](https://research.swtch.com/mm) (three-part series behind the 2022 revision)
- [Data Race Detector](https://go.dev/doc/articles/race_detector)
- [`sync/atomic` package](https://pkg.go.dev/sync/atomic)
- [`sync` package](https://pkg.go.dev/sync)
