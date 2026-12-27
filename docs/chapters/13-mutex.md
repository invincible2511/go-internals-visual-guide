---
title: How sync.Mutex works
description: Inside sync.Mutex in Go, the state word, the compare and swap fast path, spinning, normal and starvation mode, semaphore parking, and a short look at RWMutex.
---

# How sync.Mutex works: one word, one semaphore, two modes

> [!TIP]
> **In one minute**
>
> - Locking a free `sync.Mutex` costs one atomic instruction. Its state (locked, waiters, mode) is packed into one word, so a single compare and swap can change it.
> - When the lock is taken, a goroutine may spin briefly, then parks on a semaphore. A parked goroutine frees its thread for other work.
> - Normally a newcomer can beat a woken waiter: fast, but unfair. Once a waiter has waited over 1 ms, the lock goes to the front of the queue.
> - So a blocked `Lock` does not block a thread. Never take a second `RWMutex` read lock in one goroutine: a waiting writer can turn it into a deadlock.

`sync.Mutex` is 8 bytes and its zero value is ready to use. Locking it when
nobody else wants it costs one atomic instruction. Locking it under heavy
contention involves spinning, parking goroutines on a semaphore, and a switch
to a fair mode when someone has waited too long. This chapter walks through
those pieces, shows the shape of the design with a small toy mutex that can be
tested, and ends with a short look at `sync.RWMutex`.

Example code: [`examples/13-mutex`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/13-mutex)

## What the example shows

```text
$ go run ./examples/13-mutex
sizeof(sync.Mutex) = 8 bytes
TryLock on free mutex: true
TryLock on held mutex: false
toy state after Lock: 1
toy state with one waiter: 9
toy state after handoff: 1
toy state after final Unlock: 0
```

(Go 1.25.0, windows/amd64.) The real mutex is two 32-bit words: a state word
and a semaphore. The example then runs a toy mutex with the same idea, so you
can see the state word change: `1` means locked, and `9` means locked plus one
parked waiter, because the waiter count lives above the three flag bits. The
toy leaves out spinning and starvation mode on purpose; the rest of the
chapter covers them.

## The state word

In Go 1.25 `sync.Mutex` wraps `internal/sync.Mutex`, which holds the real
implementation ([`sync/mutex.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/mutex.go),
[`internal/sync/mutex.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/sync/mutex.go)).
Its `state` field packs several facts into one `int32`:

| Bits | Name | Meaning |
| --- | --- | --- |
| bit 0 | `mutexLocked` | the mutex is held |
| bit 1 | `mutexWoken` | a goroutine has been woken or is spinning, so `Unlock` need not wake another |
| bit 2 | `mutexStarving` | the mutex is in starvation mode |
| bits 3 and up | waiter count | how many goroutines are parked on the semaphore |

Because everything is in one word, a single compare and swap (CAS) can check
and change all of it at once. The second word, `sema`, is the address the
runtime uses to park and wake goroutines.

## The fast path

`Lock` first tries `CompareAndSwap(&m.state, 0, mutexLocked)`. If the state
was zero (unlocked, no waiters, normal mode) this one instruction acquires the
lock and `Lock` returns. `Unlock` is the mirror image: it subtracts
`mutexLocked` with an atomic add, and if the result is zero there is nobody
waiting and it returns. Both are small enough to be inlined, which is why an
uncontended mutex is cheap. Everything else is a call to `lockSlow` or
`unlockSlow`.

## Spinning

If the mutex is held, parking at once is not always the best move: putting a
goroutine to sleep and waking it costs more than the critical section often
takes. So `lockSlow` first **spins**, retrying for a short while with the
`PAUSE` instruction (`runtime_doSpin`). The runtime only allows it when
spinning could plausibly help
([`runtime_canSpin`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go)):

- fewer than 4 spin rounds so far,
- a multicore machine with `GOMAXPROCS` greater than 1,
- at least one other P running, and
- the current P's local run queue empty, so spinning does not delay other work.

While spinning, the goroutine sets `mutexWoken` if it can, which tells
`Unlock` not to wake a parked goroutine, since a running one is about to take
the lock anyway. Spinning is skipped in starvation mode.

## Normal mode and starvation mode

In **normal mode**, waiters queue in first in, first out order, but a woken
waiter does not get the lock handed to it. It has to compete with goroutines
that just called `Lock` and are already running on a CPU. Newcomers have the
advantage, so a woken waiter often loses and goes back to sleep. This is fast,
because a goroutine that is already running keeps running, but it can starve a
waiter.

The fix is a time limit. If a waiter fails to get the lock for more than 1 ms
(`starvationThresholdNs`), it switches the mutex to **starvation mode**. In
this mode:

- `Unlock` hands ownership directly to the waiter at the front of the queue.
  The lock is never free for newcomers to grab.
- Newly arriving goroutines do not try to acquire the lock and do not spin.
  They queue at the tail.

The mutex goes back to normal mode when a waiter that receives the lock either
waited less than 1 ms or is the last waiter in the queue. The source comment in
[`internal/sync/mutex.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/sync/mutex.go)
describes this trade: normal mode has better throughput, starvation mode
protects the tail latency of waiters.

```mermaid
flowchart TD
    L["Lock()"] --> F{"CAS state 0 to locked succeeds?"}
    F -- "yes" --> GOT["holding the lock"]
    F -- "no" --> SP{"held, normal mode, and canSpin?"}
    SP -- "yes" --> SPIN["spin with PAUSE, set woken flag"]
    SPIN --> TRY{"lock free now?"}
    TRY -- "yes" --> GOT
    TRY -- "no" --> SP
    SP -- "no" --> PARK["add to waiter count, park on sema"]
    PARK --> WAKE["woken by Unlock"]
    WAKE --> M{"waited over 1 ms?"}
    M -- "yes" --> STV["set starving: Unlock hands the lock directly to the front waiter"]
    M -- "no" --> NORM["normal mode: compete with new arrivals"]
    NORM --> TRY
    STV --> GOT
```

## Parking on the semaphore

When a goroutine cannot take the lock, it increments the waiter count with a
CAS and calls `runtime_SemacquireMutex(&m.sema, queueLifo, 2)`. The runtime
([`runtime/sema.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/sema.go))
keeps a table of wait queues keyed by the address of the semaphore. If the
semaphore count is positive, the acquire decrements it and returns. If not, the
goroutine is queued and parked with `gopark`, which takes it off its thread so
the thread can run something else. A goroutine that was already woken once and
lost the race is put at the front of the queue (`queueLifo`) so it is not
penalised twice.

`Unlock` takes the other side: `runtime_Semrelease` increments the semaphore
and, if a goroutine is queued, makes it runnable. In starvation mode the
release uses `handoff=true`, which also yields the processor so the waiter
runs at once. The toy in the example does the same in miniature: `Unlock`
removes one from the waiter count and sends on a channel, and the waiter then
retries the lock.

This also explains why a blocked `Lock` does not block a thread: the goroutine
parks in the scheduler, as in [chapter 1](01-scheduler.md).

## RWMutex in brief

`sync.RWMutex` ([`sync/rwmutex.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/rwmutex.go))
builds on a `Mutex` plus a few counters and two semaphores:

- Readers do an atomic add on `readerCount`. If it stays non-negative, no
  writer is involved and the reader proceeds without touching the mutex.
- A writer first takes the inner `Mutex` to exclude other writers, then
  subtracts a large constant (`rwmutexMaxReaders`) from `readerCount`. That
  makes the count negative, which tells new readers that a writer is pending.
  The writer then waits on a semaphore until the readers that were already in
  have left.
- New readers that arrive while a writer is pending wait for it. This is why
  a recursive read lock can deadlock: if the goroutine holding one read lock
  takes a second while a writer waits between them, neither can proceed.

The example tests this with `TryRLock`: with one reader inside and a writer
blocked in `Lock`, new `TryRLock` calls fail.

## Simplifications in this chapter

- The toy mutex has no spinning, no woken flag and no starvation mode, and it
  parks on a channel instead of the runtime semaphore. It shows the state word,
  the CAS fast path and the hand-off, not the exact algorithm.
- The slow path in the real code is a loop of CAS retries that computes the new
  state from several flags at once; the flow chart shows the decisions, not
  every branch.
- The spin limits (4 rounds, 30 `PAUSE` instructions per round) and the 1 ms
  threshold are implementation details of go1.25.0 and may change.
- The runtime semaphore table, its treap of waiters per address and the
  `Semrelease` wake-up details are not covered.
- The race detector hooks, `TryLock` internals and lock profiling
  (`runtime.SetMutexProfileFraction`) are left out.
- `RWMutex` is summarised; the real code also handles `RUnlock` wake-ups and
  the reader departure count.
- Fairness in the example is not tested, because it depends on timing. Tests
  check only state values that follow from the code, and loop until a state is
  reached instead of sleeping.

## Common misconceptions

- **"A blocked `Lock` blocks an OS thread."** The goroutine parks and the
  thread runs other goroutines. Only a spinning goroutine uses the CPU, and
  only briefly.
- **"`sync.Mutex` is a first in, first out lock."** In normal mode a newly
  arriving goroutine can beat a woken waiter. Starvation mode adds the
  fairness after 1 ms.
- **"Starvation mode is the default."** It is entered only after a waiter has
  waited over 1 ms and is left again when the queue drains or waits get short.
- **"A mutex must be unlocked by the goroutine that locked it."** It is not
  tied to a goroutine. The rule is only that `Unlock` needs a locked mutex.
- **"`RWMutex` lets readers always in."** A pending writer blocks new readers.

## Check yourself

<details markdown="1">
<summary>1. What does <code>Lock</code> do when the mutex is free?</summary>

It does one CAS from `0` to `mutexLocked` and returns. There is no spinning,
parking or runtime call.
</details>

<details markdown="1">
<summary>2. Why does a woken waiter in normal mode sometimes lose the lock?</summary>

It has to compete with goroutines that are already running and calling `Lock`.
The running ones are on a CPU and may take the lock before the woken one is
scheduled. Starvation mode exists for the case where this repeats for over
1 ms.
</details>

<details markdown="1">
<summary>3. What changes in starvation mode?</summary>

`Unlock` hands the lock directly to the front waiter, and new arrivals neither
spin nor take the lock; they queue at the tail.
</details>

<details markdown="1">
<summary>4. A goroutine holds <code>RLock</code> and calls <code>RLock</code> again while another goroutine is blocked in <code>Lock</code>. What happens?</summary>

Deadlock. The pending writer makes new readers wait, the writer waits for the
first read lock to be released, and the first goroutine waits in its second
`RLock`.
</details>

## References

- Go source at go1.25.0: [`sync/mutex.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/mutex.go), [`internal/sync/mutex.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/sync/mutex.go), [`sync/rwmutex.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/rwmutex.go), [`runtime/sema.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/sema.go)
- [`sync` package documentation](https://pkg.go.dev/sync@go1.25.0): `Mutex`, `RWMutex`, `TryLock`
- [The Go memory model](https://go.dev/ref/mem): the synchronisation guarantees of `Unlock` and `Lock`

Next: [chapter 14](14-context.md) covers how context cancellation works, another place where goroutines are parked and woken.
