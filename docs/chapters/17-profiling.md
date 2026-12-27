---
title: How Go profiling works
description: How Go's CPU, heap, block, mutex and goroutine profiles are collected, what the sampling rates mean, the pprof format, and what each profile can and cannot tell you.
---

# How Go profiling works: sampling, not tracing

> [!TIP]
> **In one minute**
>
> - A Go profile is a set of sampled stack traces, each with a weight. No built-in profile records every event; each samples at a rate you can change.
> - The CPU profile samples about 100 times per second of CPU time, so time spent waiting on I/O, channels or locks never shows up in it.
> - The heap profile takes one sample per 512 KiB allocated, on average. Block and mutex profiles stay empty until you set a rate. The goroutine profile lists every goroutine.
> - So pick the profile that fits the question: CPU for "what burns CPU", block for "where do we wait", mutex for "who makes others wait", goroutine for leaks.

A Go profile is a set of sampled stack traces with a weight attached to each.
None of the built-in profiles records every event. Each one samples, at a rate
you can change, and the tools scale the samples back up. This chapter covers
what each profile samples, the knobs that control it, the file format, and
the questions each profile cannot answer.

Example code: [`examples/17-profiling`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/17-profiling)

## What the example shows

```text
$ go run ./examples/17-profiling
heap profile has AllocSite: true
goroutine profile lists parked goroutines: true
```

(Go 1.25.0.) The program sets `runtime.MemProfileRate = 1`, allocates from
one function, and reads the heap profile with `runtime.MemProfile`. With rate
1 every allocation is sampled, so the allocation site must appear. The tests
use the same trick for each profile, so they need no timing.

## The five profiles

```mermaid
flowchart TD
    A["running program"] --> B["CPU: SIGPROF timer, 100 Hz"]
    A --> C["heap: one sample per MemProfileRate bytes allocated"]
    A --> D["block: blocking events at or over the rate in ns"]
    A --> E["mutex: 1 in N contended unlocks"]
    A --> F["goroutine: every goroutine, on request"]
    B --> G["stack + weight"]
    C --> G
    D --> G
    E --> G
    F --> G
    G --> H["pprof protobuf, gzipped"]
```

### CPU profile

`pprof.StartCPUProfile` asks the operating system for a profiling timer.
Roughly 100 times per second of CPU time the process receives `SIGPROF`, and
the signal handler records the stack of the thread that was running. The
rate is 100 Hz by default (`runtime.SetCPUProfileRate` exists but warns that
it conflicts with the standard setup). Because the signal arrives only while
the process uses CPU, time spent blocked on I/O, channels or locks never
shows up. A 10 second run gives about 1000 samples, so a function that costs
1 percent is seen about 10 times: small functions are noisy.

### Heap profile

The allocator picks the next sample point at random, on average every
`runtime.MemProfileRate` bytes allocated. The default is 512 KiB. When an
allocation crosses the point, the runtime records its stack and later counts
its free. The profile reports `alloc_space`, `alloc_objects`, `inuse_space`
and `inuse_objects`, scaled up by the rate. Two details matter. It reflects
the state as of the last completed garbage collection, so recent allocations
may be missing until the next cycle. And rate 1 samples everything, which is
slow and meant for tests and short investigations; set it as early as
possible, before the allocations you care about.

### Block and mutex profiles

Both are off by default. `runtime.SetBlockProfileRate(n)` samples blocking
events (channel operations, `sync.Mutex`, `WaitGroup`, `select`) so that
every event lasting `n` nanoseconds or more is recorded and shorter ones are
sampled in proportion; rate 1 records all of them.
`runtime.SetMutexProfileFraction(n)` samples on average 1 in `n` contended
unlocks. The block profile attributes the wait to the goroutine that waited.
The mutex profile attributes it to the code holding the lock, at the `Unlock`
that released a waiter. They answer different questions: "where do we wait"
and "who made others wait".

### Goroutine profile

This one is not sampled. `pprof.Lookup("goroutine")` stops the world briefly
and lists the stack of every goroutine. With `debug=2` it prints each
goroutine with its wait state such as `chan receive`. It is the tool for
leaks: a count that only grows, and many goroutines parked at one line.

## The pprof format

With `debug=0`, `WriteTo` writes a gzipped protocol buffer defined by
[`profile.proto`](https://github.com/google/pprof/blob/main/proto/profile.proto).
It holds a table of strings, functions, locations and samples. A sample is a
list of locations plus one value per sample type, for example
`alloc_objects` and `alloc_space`. `go tool pprof` reads it, and so does the
`/debug/pprof/` HTTP endpoint when you import `net/http/pprof`. With
`debug=1` the same data is printed as text, and `debug=2` (goroutine only)
prints full stacks. The test decompresses the heap profile and finds
`alloc_space` in its string table.

## What each profile can and cannot tell you

| Profile | Answers | Does not answer |
| --- | --- | --- |
| CPU | which code burns CPU | time spent waiting, off-CPU latency |
| Heap | which sites allocate and retain memory | memory outside the Go heap (cgo, stacks), allocations since the last GC |
| Block | where goroutines wait on sync | time waiting on I/O or timers, CPU use |
| Mutex | which lock holders slow others | uncontended locks, why the hold was long |
| Goroutine | what every goroutine is doing now | how it got there over time |

For latency questions that span all of these, the execution tracer
(`runtime/trace`) records events instead of samples.

## Common mistakes

- **Reading the heap profile as total memory.** It shows sampled Go heap
  allocations, not resident memory. Compare with `runtime.MemStats`.
- **Profiling too short.** A one second CPU profile has about 100 samples.
- **Forgetting to enable block and mutex profiles.** They stay empty until a
  rate is set.
- **Leaving `MemProfileRate = 1` on in production.**
- **Profiling a benchmark's setup.** Use `-cpuprofile` with `go test` and
  reset the timer, or setup code dominates.

## Simplifications in this chapter

- The signal and timer machinery (`setitimer`, per-thread timers on Linux)
  and the profile buffer are not walked through.
- Labels (`pprof.Do`), inlining expansion in stacks, and delta profiles
  (`?seconds=`) are not covered.
- The CPU profile is not asserted in tests, since its content depends on
  scheduling; the format test uses the heap profile.
- Block and mutex profile contents are checked for presence, not exact
  stacks.

## Common misconceptions

- **"A CPU profile shows where my program is slow."** It shows where it uses
  CPU. A program waiting on a database looks idle.
- **"Profiling records every allocation."** Only at rate 1.
- **"The goroutine profile is a sample."** It lists all goroutines.
- **"The mutex profile shows who waits."** That is the block profile.

## Check yourself

<details markdown="1">
<summary>1. Why can a CPU profile miss a slow function?</summary>

It samples only while the process runs on CPU, at 100 Hz. Waiting time is
invisible, and short functions may get few samples.
</details>

<details markdown="1">
<summary>2. What does <code>runtime.MemProfileRate = 1</code> do?</summary>

It samples every allocation, so any allocation site appears in the heap
profile. This is why the tests use it.
</details>

<details markdown="1">
<summary>3. Block profile or mutex profile for "who holds the lock too long"?</summary>

The mutex profile, which attributes contention to the unlocking code.
</details>

<details markdown="1">
<summary>4. What is inside a <code>debug=0</code> profile?</summary>

A gzipped protobuf with strings, functions, locations and samples.
</details>

## References

- [Diagnostics](https://go.dev/doc/diagnostics)
- [`runtime/pprof` package documentation](https://pkg.go.dev/runtime/pprof@go1.25.0)
- [`runtime` package documentation](https://pkg.go.dev/runtime@go1.25.0): `MemProfileRate`, `SetBlockProfileRate`, `SetMutexProfileFraction`
- Go source at go1.25.0: [`runtime/cpuprof.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/cpuprof.go), [`runtime/mprof.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mprof.go), [`runtime/pprof/pprof.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/pprof/pprof.go)

Next: [How unsafe and zero-copy conversions work](18-unsafe-zero-copy.md).
