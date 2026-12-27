---
title: How sync.Once, WaitGroup and atomic work
description: Inside sync.Once (atomic flag plus mutex), WaitGroup's packed state word and semaphore, the sync/atomic types and their memory-model guarantees, and common misuse.
---

# How sync.Once, WaitGroup and atomic work: small tools on one primitive

> [!TIP]
> **In one minute**
>
> - `sync.Once` is an atomic flag plus a mutex: after the first run, `Do` is one atomic load. A panic inside the function still counts as done.
> - `sync.WaitGroup` packs its counter and its number of waiters into one 64-bit word, and parks waiters on a semaphore. Writes made before `Done` are visible after `Wait`.
> - All atomic operations happen in one order every goroutine agrees on, so an atomic flag can safely publish data written before it. Separate atomics do not change together.
> - So call `Add` before starting the goroutine (or use Go 1.25's `WaitGroup.Go`), and never copy a `Once`, `WaitGroup` or atomic value after first use.

Three of the most used synchronization tools in Go are tiny. `sync.Once` is an
atomic flag and a mutex. `sync.WaitGroup` is one 64-bit word and a semaphore.
`sync/atomic` is the hardware instruction set exposed as typed values. This
chapter shows how each is built, what ordering the Go memory model promises for
them, and the mistakes that break them.

Example code: [`examples/15-sync-once-waitgroup-atomic`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/15-sync-once-waitgroup-atomic)

## What the example shows

```text
$ go run ./examples/15-sync-once-waitgroup-atomic
Once ran: 1
counter: 100
pointer before store is nil: true
swapped out: v1 now: v2
first CAS: true
second CAS: false
```

(Go 1.25.0, windows/amd64.) Eight goroutines call `once.Do` and the function
runs once. One hundred goroutines add to an `atomic.Int64` and a `WaitGroup`
waits for them, so the total is exactly 100. The rest shows `atomic.Pointer`
swap and a `CompareAndSwap` that succeeds only the first time.

## sync.Once: a flag in front of a mutex

`Once` ([`sync/once.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/once.go))
has two fields: `done atomic.Uint32` and `m Mutex`. `Do` has a fast path small
enough to be inlined:

```go
func (o *Once) Do(f func()) {
	if o.done.Load() == 0 {
		o.doSlow(f)
	}
}
```

`doSlow` locks `m`, checks `done` again, and if it is still 0 runs `f` with a
deferred `o.done.Store(1)`. The second check matters: two goroutines can both
see 0, but only the first to get the lock runs `f`. The other waits on the
mutex, then sees 1 and returns.

```mermaid
flowchart TD
    A["once.Do(f)"] --> B{"done.Load() == 1?"}
    B -- "yes" --> R["return: one atomic load, no lock"]
    B -- "no" --> L["doSlow: m.Lock()"]
    L --> C{"done == 0 still?"}
    C -- "no" --> U["m.Unlock(), return"]
    C -- "yes" --> F["run f()"]
    F --> S["defer: done.Store(1), then m.Unlock()"]
```

Two consequences follow from the `defer`:

- **A panic in `f` still counts as done.** `Do` will not call `f` again.
  `OnceFunc`, `OnceValue` and `OnceValues` (Go 1.21) instead remember the panic
  and re-raise it on every call.
- **`f` must not call `Do` on the same `Once`.** The mutex is held while `f`
  runs, so that deadlocks.

The memory model says the completion of `f` is synchronized before any call of
`Do` returns. So every caller, including the ones that took the fast path, sees
what `f` wrote.

## sync.WaitGroup: one word, one semaphore

A `WaitGroup` counts outstanding work. In Go 1.25
([`sync/waitgroup.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/waitgroup.go))
it holds an `atomic.Uint64` named `state` and a `uint32` semaphore `sema`. The
state word packs two counters:

| Bits | Meaning |
| --- | --- |
| high 32 | counter: `Add` total minus `Done` calls |
| low 32 | waiters: goroutines blocked in `Wait` |

(Go 1.25 also reserves a flag bit for use with `testing/synctest`; it is left
out here.)

`Add(delta)` is one atomic add of `delta << 32`. If the counter goes negative
it panics with "negative WaitGroup counter". If the counter reaches zero while
the waiter count is above zero, `Add` resets the state to 0 and releases the
semaphore once per waiter. `Done` is `Add(-1)`. `Wait` loads the state: if the
counter is 0 it returns at once. Otherwise it CASes the waiter count up by one
and sleeps on the semaphore, the same parking mechanism described in
[chapter 13](13-mutex.md).

```mermaid
flowchart TD
    subgraph state["state: atomic.Uint64"]
        CNT["high 32 bits: counter"]
        WTR["low 32 bits: waiters"]
    end
    ADD["Add(n) / Done()"] -- "atomic add n<<32" --> CNT
    WAIT["Wait()"] -- "CAS waiters + 1, then park" --> WTR
    CNT -- "counter hits 0 and waiters > 0" --> REL["state = 0, release sema once per waiter"]
    REL --> WAKE["all waiters wake and return"]
```

The memory model says a call to `Done` is synchronized before the return of any
`Wait` that it unblocks. Writes made before `Done` are visible after `Wait`.

Go 1.25 adds `WaitGroup.Go(f)`, which is `Add(1)` followed by a goroutine that
runs `f` and then `Done`. It removes the usual way to forget the `Add`.

## sync/atomic: typed values and the memory model

The package has two layers. The old functions (`atomic.AddInt64(&x, 1)`) work
on plain variables. The typed API (Go 1.19) wraps the value:
`atomic.Int32`, `Int64`, `Uint32`, `Uint64`, `Uintptr`, `Bool`, `Pointer[T]` and
`Value`. The typed form is safer: the value cannot be touched non-atomically by
accident, and 64-bit values are aligned correctly on 32-bit platforms, where
the old functions needed manual alignment.

The operations are `Load`, `Store`, `Add`, `Swap`, `CompareAndSwap`, and since
Go 1.23 `And` and `Or`. On amd64 they compile to single instructions (`LOCK
XADD`, `XCHG`, `LOCK CMPXCHG`), so they are intrinsics and not function calls.

The memory model section on atomic values is short and strong: all atomic
operations behave as if executed in some single sequentially consistent order.
If the effect of an atomic operation A is observed by atomic operation B, then A
is synchronized before B. So an atomic store of a flag after writing data, and
an atomic load that sees the flag, give a happens-before edge for the data
([chapter 8](08-memory-model.md)). This is exactly how `Once` publishes the
work of `f` through `done`.

Atomics order only what is atomic, plus what they synchronize. They do not make
a group of separate atomic variables change together.

## Common misuse

- **Copying a `Once`, `WaitGroup` or atomic type after first use.** The copy
  has its own state, so a copied `Once` runs again and a copied `WaitGroup`
  waits on nothing. These types contain a `noCopy` marker, so the `copylocks`
  check in `go vet` reports passing them by value. Pass pointers.
- **`Add` after `Wait` has started.** If the counter may be zero while
  `Wait` is running, an `Add` can race with it. The docs require that an `Add`
  starting from zero happens before `Wait`. Call `Add` before starting the
  goroutine, not inside it. Reusing a `WaitGroup` is fine only after all earlier
  `Wait` calls have returned.
- **More `Done` than `Add`.** It panics with a negative counter.
- **Mixing atomic and plain access** to the same variable. One plain read or
  write is a data race even if every other access is atomic. The typed API
  makes this hard to write.
- **Check then act with two atomics.** `if x.Load() == 0 { x.Store(1) }` is not
  atomic as a pair. Use `CompareAndSwap`.
- **Using `Once` for something that must retry.** Because `done` is set even
  after a panic, and `Once` has no reset, use a mutex around the retry logic.
- **`atomic.Value` type changes.** `Store` panics if the concrete type differs
  from the first stored value, and storing `nil` panics. Prefer
  `atomic.Pointer[T]`.

## Simplifications in this chapter

- Go 1.25's `synctest` bubble flag in the `WaitGroup` state and the race
  detector hooks are left out.
- The exact panic checks in `WaitGroup.Add` (misuse of `Add` concurrent with
  `Wait`, reuse before the previous `Wait` returned) are summarised.
- Per-architecture assembly and the 32-bit alignment rules are not covered.
- `atomic.Value`'s internal two-word store is not shown.
- The tests avoid sleeps: they assert counts and values only after a
  `WaitGroup` has joined every goroutine.

## Common misconceptions

- **"`Once.Do` is a mutex lock on every call."** After the first run it is a
  single atomic load.
- **"If `f` panics, `Do` tries again next time."** It does not.
- **"`WaitGroup` is a counter I can read."** There is no getter, and the
  counter shares a word with the waiter count.
- **"Atomic means ordered with everything."** It orders atomics with each other
  and the data they publish. Plain variables still need a synchronizing edge.
- **"Atomics are always faster than a mutex."** A contended atomic still bounces
  a cache line between cores; it is cheaper, not free.

## Check yourself

<details markdown="1">
<summary>1. Why does <code>doSlow</code> check <code>done</code> again after taking the lock?</summary>

Two goroutines can both see `done == 0` on the fast path. The second one to
get the mutex must see that the first already ran `f`.
</details>

<details markdown="1">
<summary>2. What two values share the WaitGroup state word?</summary>

The counter in the high 32 bits and the number of waiters in the low 32 bits.
The semaphore is a separate field.
</details>

<details markdown="1">
<summary>3. Why must <code>Add</code> run before the goroutine starts?</summary>

If the goroutine calls `Add` itself, `Wait` may see a zero counter and return
before the work was registered.
</details>

<details markdown="1">
<summary>4. What does an atomic store followed by an atomic load that sees it guarantee?</summary>

The store is synchronized before the load, so writes made before the store are
visible after the load.
</details>

## References

- Go source at go1.25.0: [`sync/once.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/once.go), [`sync/waitgroup.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/waitgroup.go), [`sync/atomic/type.go`](https://github.com/golang/go/blob/go1.25.0/src/sync/atomic/type.go)
- [`sync` package documentation](https://pkg.go.dev/sync@go1.25.0): `Once`, `WaitGroup`, `OnceFunc`
- [`sync/atomic` package documentation](https://pkg.go.dev/sync/atomic@go1.25.0)
- [The Go Memory Model](https://go.dev/ref/mem): see "Once" and "Atomic Values"

## Next

Next: [How Go package initialization order works](16-package-init-order.md), which
covers the order packages, variables and `init` functions run before `main`.
