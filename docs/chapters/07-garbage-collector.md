---
title: How the Go garbage collector works
description: How the Go garbage collector works - concurrent tri-color mark and sweep, the write barrier, GC pacing, GOGC and GOMEMLIMIT, with diagrams.
---

# How the Go garbage collector works: tri-color marking, GOGC and GOMEMLIMIT

> [!TIP]
> **In one minute**
>
> - The garbage collector (GC) frees memory your program no longer uses. It runs mostly alongside your code, with two short pauses per cycle where everything stops.
> - It marks everything reachable from stacks and globals, then frees the rest. A write barrier, active only while marking, keeps running code from hiding live objects.
> - `GOGC` (default 100) lets the heap grow to about twice the live data before the next cycle. Lower means less memory but more GC work.
> - `GOMEMLIMIT` is a soft cap on the Go runtime's total memory. A common setup in a container: set it a little below the container's limit and keep `GOGC` at the default.

Go's garbage collector is a **concurrent, non-generational, non-compacting
mark-sweep** collector. It runs mostly alongside your goroutines, with two
short stop-the-world pauses per cycle. Two settings, `GOGC` and `GOMEMLIMIT`,
decide how often it runs.

Example code: [`examples/07-garbage-collector`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/07-garbage-collector)

## Tri-color marking

During marking, every heap object is conceptually one of three colors:

- **White**: not yet seen. At the end of marking, white objects are garbage.
- **Grey**: known reachable, but its pointers have not been scanned yet.
- **Black**: reachable and fully scanned.

Marking starts by greying the **roots** (goroutine stacks, globals, some
runtime structures), then repeatedly takes a grey object, greys everything it
points to, and blackens it. When no grey objects remain, every reachable
object is black.

```mermaid
stateDiagram-v2
    [*] --> White: allocated before the cycle
    White --> Grey: found from a root or a scanned object
    Grey --> Black: its pointers have been scanned
    Black --> [*]: survives this cycle
    White --> Freed: still white when marking ends
    Freed --> [*]
```

Objects allocated during marking are created black, so they survive the
current cycle.

## The write barrier

Your goroutines keep changing pointers while marking runs. Without help, a
goroutine could move the only pointer to a white object into an
already-scanned black object and remove it from everywhere else. The
collector would never see it and would free a live object.

The **write barrier** is a small piece of code the compiler adds to pointer
writes, active only during marking. Go uses a hybrid barrier (a Yuasa-style
deletion barrier combined with a Dijkstra-style insertion barrier): on
`*slot = ptr`, it shades both the old value of `*slot` and `ptr`. That rules
out hiding an object, and it means stacks do not need to be re-scanned at the
end of the cycle.

## One cycle

Simplified from the comment at the top of
[`runtime/mgc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mgc.go):

```mermaid
sequenceDiagram
    participant App as Your goroutines
    participant GC as GC workers
    Note over App,GC: Sweep termination: short stop the world
    GC->>GC: enable write barrier, queue root jobs
    Note over App,GC: Concurrent mark
    App->>App: keep running (write barrier on)
    GC->>GC: scan stacks, globals, grey objects (about 25% of GOMAXPROCS)
    App->>GC: allocating goroutines may be asked to help (mark assist)
    Note over App,GC: Mark termination: short stop the world
    GC->>GC: disable write barrier
    Note over App,GC: Concurrent sweep
    App->>App: allocation sweeps spans lazily
    GC->>GC: background sweeper frees white objects
```

- The background mark workers aim to use 25% of the CPU (`GOMAXPROCS`) during
  marking.
- **Mark assists**: if a goroutine allocates faster than marking can keep up,
  it is made to do some marking work before its allocation proceeds. This is
  how the GC keeps the heap from overshooting its goal, and it shows up as
  extra latency on allocating goroutines.
- Sweeping is lazy and concurrent: spans are swept in the background and when
  an allocation needs one.

## When does a cycle start? GOGC

The pacer sets a **heap goal** for the next cycle:

```text
heap goal = live heap + (live heap + GC roots) * GOGC / 100
```

"Live heap" is what the previous cycle found reachable; "GC roots" are
goroutine stacks and globals (included since Go 1.18). The default `GOGC=100`
lets the heap grow to roughly twice the live heap before the next cycle.
Lower `GOGC` means less memory and more cycles; higher means the reverse.
`GOGC=off` disables this trigger.

The example keeps 16 MiB live and allocates 256 MiB of short-lived garbage:

```text
setting                            cycles  heap goal MiB
GOGC=50                                37             25
GOGC=100 (default)                      9             35
GOGC=400                                4             96
GOGC=off, GOMEMLIMIT=64MiB              7             57
```

Exact numbers vary from run to run and machine to machine; the test only
asserts that `GOGC=25` needs more cycles and a smaller goal than `GOGC=400`.

## GOMEMLIMIT

Since Go 1.19, `GOMEMLIMIT` (or `debug.SetMemoryLimit`) sets a **soft limit on
the total memory the Go runtime uses**: heap plus stacks plus runtime
overhead, not only the heap. As memory approaches the limit, the GC runs more
often, regardless of `GOGC`.

```mermaid
flowchart LR
    A["allocation"] --> B{"heap reached the GOGC goal?"}
    B -- yes --> GC["start a GC cycle"]
    B -- no --> C{"total runtime memory near GOMEMLIMIT?"}
    C -- yes --> GC
    C -- no --> A
```

A common setup for a container is a moderate `GOMEMLIMIT` below the container
limit, with `GOGC` left at the default. `GOGC=off` with a memory limit (last
row above) means: use memory freely until the limit, then collect. The danger
is a live heap close to the limit: the GC then runs almost continuously. The
runtime caps GC CPU use at about 50% in that situation, so the program can
still exceed the limit and get killed rather than stall completely.

## Watching it

```sh
GODEBUG=gctrace=1 go run ./examples/07-garbage-collector
```

Each cycle prints a line such as:

```text
gc 4 @0.185s 2%: 0+7.8+0.57 ms clock, ..., 4->5->2 MB, 4 MB goal, ..., 12 P
```

`4->5->2 MB` is heap size at the start of the cycle, at the end of marking,
and the live heap found. The three clock times are the first pause,
concurrent marking, and the second pause. The `runtime/metrics` package
exposes the same data programmatically; the example reads
`/gc/cycles/total:gc-cycles` and `/gc/heap/goal:bytes`.

## Simplifications in this chapter

- The pacer's actual trigger is earlier than the heap goal, so that marking
  can finish by the time the goal is reached. The exact formula is in
  [`runtime/mgcpacer.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mgcpacer.go).
- The write barrier is shown as "shade both pointers"; `mbarrier.go` explains
  when each half is needed.
- Go 1.25 includes an experimental collector design, enabled with
  `GOEXPERIMENT=greenteagc`, that changes how small objects are scanned. This
  chapter describes the default collector.

## Common misconceptions

- **"Go's GC stops the world for the whole collection."** Only two short
  phases do. Marking and sweeping are concurrent.
- **"GOGC=100 means the GC runs when 100% of memory is used."** It means the
  heap may grow by 100% of the live heap (plus roots) before the next cycle.
- **"GOMEMLIMIT is a hard limit."** It is soft. The runtime tries to stay
  under it, but a live heap larger than the limit will exceed it.
- **"The GC compacts the heap."** It does not move heap objects. Goroutine
  stacks are the exception: they are moved when they grow or shrink.
- **"Calling `runtime.GC()` helps performance."** It forces a full blocking
  cycle. It is useful in tests and benchmarks, rarely in production.

## Check yourself

<details markdown="1">
<summary>1. What invariant does the write barrier protect?</summary>

That no black object points to a white object that the collector will never
see. Without it, a goroutine could hide a live object from marking and the
object would be freed.
</details>

<details markdown="1">
<summary>2. The live heap is 200 MiB, roots are small, and GOGC=50. Roughly where is the heap goal?</summary>

About 300 MiB: 200 + 200 x 50 / 100.
</details>

<details markdown="1">
<summary>3. What is a mark assist, and how would you notice it?</summary>

A goroutine that allocates during marking may have to do marking work before
its allocation completes. It shows up as latency in allocation-heavy code and
in CPU profiles under functions like `gcAssistAlloc`.
</details>

<details markdown="1">
<summary>4. Why set GOMEMLIMIT below a container's memory limit instead of equal to it?</summary>

The limit is soft, and memory outside the Go runtime's accounting (cgo,
some OS overhead) counts against the container. Headroom reduces the chance
of being killed by the OOM killer.
</details>

## References

- [A Guide to the Go Garbage Collector](https://go.dev/doc/gc-guide) (the primary reference for GOGC, GOMEMLIMIT and the cost model)
- Go source: [`runtime/mgc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mgc.go) (cycle overview), [`runtime/mbarrier.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mbarrier.go) (write barrier), [`runtime/mgcpacer.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mgcpacer.go) (pacer)
- [Getting to Go: The Journey of Go's Garbage Collector](https://go.dev/blog/ismmkeynote) (Go blog)
- [Proposal: Soft memory limit](https://go.googlesource.com/proposal/+/master/design/48409-soft-memory-limit.md)
- [`runtime/debug.SetGCPercent`, `SetMemoryLimit`](https://pkg.go.dev/runtime/debug) and [`runtime/metrics`](https://pkg.go.dev/runtime/metrics)
