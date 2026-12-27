---
title: How the Go scheduler works
description: How the Go scheduler works - goroutines (G), threads (M), processors (P), local run queues, work stealing and preemption, with diagrams.
---

# How the Go scheduler works: G, M, P and work stealing

> [!TIP]
> **In one minute**
>
> - Go runs many goroutines (lightweight tasks managed by Go, not the OS) on a few operating system threads. The runtime scheduler decides which one runs where.
> - A thread needs a P (a permit to run Go code), and there are `GOMAXPROCS` of them. Idle Ps steal queued goroutines from busy ones.
> - A goroutine waiting on a channel, mutex or network frees its thread for other goroutines. A long blocking system call has its P handed to another thread.
> - So a tight loop no longer freezes your program (since Go 1.14), and `GOMAXPROCS` limits how many goroutines run Go code at the same moment.

Go runs many goroutines on a small number of operating system threads. The
runtime scheduler decides which goroutine runs on which thread, and when. You
never call it directly, but it explains why goroutines are cheap, why
`GOMAXPROCS` matters, and why a busy loop no longer freezes a program.

Example code: [`examples/01-scheduler`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/01-scheduler)

## The three pieces

The runtime source ([`runtime/proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go))
names three structures:

- **G**, a goroutine: its stack, its saved registers and its state (running,
  runnable, waiting).
- **M**, a machine: an operating system thread.
- **P**, a processor: the right to run Go code. An M must hold a P to execute
  Go code. There are exactly `GOMAXPROCS` Ps.

Each P owns a **local run queue** of runnable Gs (a fixed ring of 256 entries)
plus a single **`runnext`** slot. There is also one **global run queue**,
protected by a lock.

```mermaid
flowchart TB
    GRQ["Global run queue (locked)"]
    subgraph P0["P0"]
        RN0["runnext"]
        LRQ0["local run queue (up to 256 Gs)"]
    end
    subgraph P1["P1"]
        RN1["runnext"]
        LRQ1["local run queue"]
    end
    M0["M0 (OS thread)"] -->|holds| P0
    M1["M1 (OS thread)"] -->|holds| P1
    M2["M2 blocked in a syscall, no P"]
    LRQ0 -. "overflow: half the queue moves" .-> GRQ
    P1 -. "local queue empty: steal half of P0's queue" .-> LRQ0
```

## What happens on `go f()`

The new G is put in the current P's `runnext` slot, so it tends to run soon
and on the same P (good for cache locality). Whatever was in `runnext` moves
to the tail of the local queue. If the local queue is full, half of it plus
the new G moves to the global queue. If there is an idle P and no thread is
already looking for work, the runtime wakes or starts an M to pick it up.

## How a P finds the next goroutine

Simplified from `findRunnable` in `proc.go`. The real function also handles
timers, GC workers, tracing and the network poller in more detail.

```mermaid
flowchart TD
    A["schedule()"] --> B{"every 61st tick: global queue non-empty?"}
    B -- yes --> G1["take from global queue"]
    B -- no --> C{"runnext or local queue has a G?"}
    C -- yes --> RUN["run it"]
    C -- no --> D{"global queue has Gs?"}
    D -- yes --> G2["take a batch from global queue"]
    D -- no --> E{"network poller has ready Gs?"}
    E -- yes --> RUN
    E -- no --> F{"steal from another P (up to 4 passes)"}
    F -- "found" --> RUN
    F -- "nothing" --> PARK["release P, park the M"]
    G1 --> RUN
    G2 --> RUN
```

The check of the global queue every 61 scheduling ticks exists for fairness:
without it, two goroutines that keep readying each other could occupy a local
queue forever.

**Work stealing**: an M whose P has nothing to run picks other Ps in random
order and takes half of the goroutines in their local queues. This keeps all
Ps busy without a central queue that every thread contends on.

## Blocking does not waste a thread's P

- **Channel, mutex, `time.Sleep`, network I/O**: the G is parked (state
  waiting) and the M immediately runs another G from the same P. Network I/O
  goes through the netpoller (epoll, kqueue, IOCP), so it does not block a
  thread.
- **Blocking system calls** (for example file I/O on most platforms): the M
  enters the kernel together with its G. If the syscall takes long, the
  background monitor thread (`sysmon`) takes the P away and hands it to
  another M, so other goroutines keep running. This is why a Go program can
  have more threads than `GOMAXPROCS`.

## Preemption

A goroutine does not get to run forever. `sysmon` marks a goroutine for
preemption when it has been running for more than 10 ms
(`forcePreemptNS` in `proc.go`).

- **Cooperative**: the check happens at function prologues, where the
  compiler already inserts a stack-size check.
- **Asynchronous** (since Go 1.14): for loops with no function calls, the
  runtime sends the thread a signal (on Windows, it suspends the thread) and
  stops the goroutine at a safe point.

The example proves this. With `GOMAXPROCS=1`, a goroutine spins in a loop that
makes no calls, and `main` still gets the CPU back:

```text
$ go run ./examples/01-scheduler
NumCPU=12 GOMAXPROCS=12 (number of Ps)
10000 parked goroutines: about 8.0 KiB of stack each, 10001 goroutines total
with GOMAXPROCS=1, main got the CPU back from a spinning goroutine after 21ms
```

Run it with `GODEBUG=asyncpreemptoff=1` and it hangs at the last step.

The 8 KiB per goroutine is from Windows, where the runtime adds 4 KiB of
OS reserve to the 2 KiB minimum and rounds up to a power of two. On Linux and
macOS the minimum starting stack is 2 KiB, and the same program on Linux
reports about 2.0 KiB per goroutine. Since Go 1.19 the runtime may also
start stacks larger, based on average stack use seen by the GC. Stacks grow by
copying when needed.

## GOMAXPROCS in Go 1.25

`GOMAXPROCS` defaults to the number of logical CPUs. Since Go 1.25, on Linux
it also respects the cgroup CPU limit (for example a container's CPU limit),
and the runtime updates it if the CPU count, affinity or limit changes.
Setting `GOMAXPROCS` explicitly turns the automatic updates off. See the
[`runtime.GOMAXPROCS` docs](https://pkg.go.dev/runtime#GOMAXPROCS).

## Simplifications in this chapter

- `findRunnable` order is condensed. Timers, GC mark workers, the trace reader
  and idle-time GC work are omitted.
- The spinning-thread rules (how many Ms search for work at once, and when a
  new one is woken) are reduced to one sentence.
- Syscall handoff is shown as a single rule; the real decision in `retake`
  depends on how long the syscall has run and whether other work is waiting.

## Common misconceptions

- **"A goroutine is a thread."** Goroutines are multiplexed onto threads. A
  thread runs many goroutines over time; a goroutine can move between threads.
- **"`GOMAXPROCS` limits the number of threads."** It limits how many threads
  run Go code at the same time. Threads blocked in syscalls or cgo do not
  count.
- **"A tight loop can starve the program."** That was true before Go 1.14.
  Asynchronous preemption fixed it on supported platforms.
- **"Goroutines run in the order they are started."** The spec makes no such
  promise, and `runnext` means a newly started goroutine often runs before
  older ones on the same P.

## Check yourself

<details markdown="1">
<summary>1. Why must an M hold a P to run Go code?</summary>

The P holds the resources needed to run Go code without global locks: the local
run queue, the memory allocation cache (`mcache`) and more. Limiting Ps to
`GOMAXPROCS` limits parallel Go execution while letting extra Ms sit in
syscalls.
</details>

<details markdown="1">
<summary>2. A goroutine makes a blocking file read that takes 2 seconds. What happens to the other goroutines on its P?</summary>

`sysmon` notices the M has been in a syscall and hands the P to another M
(waking or creating one). The other goroutines keep running. When the syscall
returns, the original M tries to get a P back; if it cannot, its G goes to a
run queue and the M parks.
</details>

<details markdown="1">
<summary>3. What is work stealing, and why not one global queue?</summary>

An idle P takes half of another P's local run queue. A single global queue
would need a lock taken on every scheduling decision by every thread, which
does not scale with core count.
</details>

<details markdown="1">
<summary>4. Why does the scheduler look at the global queue every 61 ticks even when the local queue has work?</summary>

Fairness. Two goroutines that keep waking each other could otherwise keep the
local queue non-empty forever and starve the global queue.
</details>

## References

- Go source: [`runtime/proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go) (top-of-file comment, `findRunnable`, `runqput`, `sysmon`) and [`runtime/runtime2.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime2.go) (`g`, `m`, `p`)
- Dmitry Vyukov, [Scalable Go Scheduler Design Doc](https://golang.org/s/go11sched) (2012, the original G/M/P design)
- [Proposal: Non-cooperative goroutine preemption](https://go.googlesource.com/proposal/+/master/design/24543-non-cooperative-preemption.md)
- [Go 1.14 release notes: goroutines are asynchronously preemptible](https://go.dev/doc/go1.14#runtime)
- [Go 1.25 release notes: container-aware GOMAXPROCS](https://go.dev/doc/go1.25#container-aware-gomaxprocs)
- [`runtime` package documentation](https://pkg.go.dev/runtime)
