---
title: How context cancellation works
description: Inside Go's context package, the context tree, cancelCtx and its children map, propagateCancel, lazy Done channels, WithDeadline timers, AfterFunc, Cause, and common leaks.
---

# How context cancellation works: a tree of cancelers

> [!TIP]
> **In one minute**
>
> - Contexts form a tree. Each cancelable context keeps a map of its cancelable children, so cancelling one reaches everything below it, but never its parent.
> - Linking a child to a standard parent costs a map insert, with no goroutine. The `Done` channel is only created when someone asks for it.
> - A timeout is a timer with a callback, not a sleeping goroutine. `Cause` tells you why a context was cancelled; `Err` only says which kind.
> - So always call the cancel function, even when a timeout will fire anyway: it stops the timer and detaches the child from its parent right away.

A `context.Context` looks like an interface with four methods, but cancelling
one context can cancel thousands of others, close channels, stop timers and
start callbacks. This chapter explains the data structure behind that: a tree
where each cancelable node remembers its children. It covers how a child is
attached to its parent, when the `Done` channel is created, how deadlines use
timers, what `AfterFunc` and `Cause` add, and the mistakes that leak resources.

Example code: [`examples/14-context`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/14-context)

## What the example shows

```text
$ go run ./examples/14-context
before cancel, child err: <nil>
grandchild err: context canceled
grandchild cause: shutdown requested
AfterFunc ran: true
child of cancelled parent err: context canceled
past deadline err: context deadline exceeded
```

(Go 1.25.0, windows/amd64.) The example builds root, child and grandchild
contexts, registers an `AfterFunc` on the grandchild, then cancels only the
root with a cause. The grandchild sees the cancellation, reports the root's
cause, and runs the callback. A context created under an already cancelled
parent is cancelled at once, and a deadline in the past expires at once.

## The context tree

Each `WithCancel`, `WithTimeout`, `WithDeadline` or `WithCancelCause` call
returns a new context that points at its parent. The main implementation type is
`cancelCtx` ([`context/context.go`](https://github.com/golang/go/blob/go1.25.0/src/context/context.go)):

| Field | Purpose |
| --- | --- |
| `Context` | the embedded parent |
| `mu` | protects the fields below |
| `done` | an `atomic.Value` holding a `chan struct{}`, created lazily |
| `children` | a `map[canceler]struct{}` of cancelable descendants that must be told |
| `err` | `Canceled` or `DeadlineExceeded` once cancelled |
| `cause` | the error from `WithCancelCause`, or `err` if none was given |

`timerCtx` embeds a `cancelCtx` and adds a `*time.Timer` and a deadline.
`valueCtx` (from `WithValue`) is not a canceler: it only adds a key and a value
and forwards everything else to its parent. So `children` holds only nodes
that can actually be cancelled, and values do not take part in cancellation.

`Background` and `TODO` are empty contexts. Their `Done` returns `nil`, which
means "never cancelled", and that fact is used as a shortcut below.

## Attaching a child: propagateCancel

When `WithCancel(parent)` builds a child it calls `propagateCancel`, which has
four outcomes:

1. **Parent can never be cancelled** (`parent.Done()` is `nil`): nothing to do.
   The child is a root of its own tree.
2. **Parent is already cancelled**: the child is cancelled immediately with the
   parent's error and cause.
3. **Parent is a standard `cancelCtx`** (found with `parentCancelCtx`, even
   through `valueCtx` wrappers): the child is added to the parent's `children`
   map. This is the common case and costs a map insert under a mutex, with no
   goroutine.
4. **Parent is a custom context**: if it has an `AfterFunc(func()) func() bool`
   method, that is used to register the cancel. Otherwise the runtime starts a
   goroutine that waits on `select` for either `parent.Done()` or
   `child.Done()`.

Case 4 is the expensive one: a goroutine per child, alive until one of the two
channels closes.

```mermaid
flowchart TD
    W["WithCancel(parent)"] --> P{"parent.Done() is nil?"}
    P -- "yes" --> R["no link: child is a new root"]
    P -- "no" --> D{"parent already cancelled?"}
    D -- "yes" --> C["cancel child now with parent's err and cause"]
    D -- "no" --> S{"parent is a standard cancelCtx?"}
    S -- "yes" --> M["add child to parent.children map"]
    S -- "no" --> A{"parent has AfterFunc method?"}
    A -- "yes" --> AF["register cancel through it"]
    A -- "no" --> G["start goroutine: select on parent.Done and child.Done"]
```

## Cancelling: walking the map

`cancel(removeFromParent, err, cause)` locks the node, records `err` and
`cause` (the first call wins; later calls return at once), closes the `done`
channel, then calls `cancel(false, err, cause)` on every entry in `children`
and sets the map to `nil`. The recursion is depth first. If `removeFromParent`
is true (the usual case when the user calls the returned `CancelFunc`), the
node also deletes itself from its parent's map, so a cancelled child does not
stay referenced by a long-lived parent.

```mermaid
flowchart TD
    ROOT["root cancelCtx: children = child"] --> CH["child cancelCtx: children = grandchild, timerCtx"]
    CH --> GC["grandchild cancelCtx"]
    CH --> TC["timerCtx: timer, deadline"]
    ROOT -. "cancel(root)" .-> X["close root.done, then cancel each child, clear map"]
```

Cancelling a child never affects its parent or siblings; the link is one way,
downward. The example's tests check this.

## The Done channel is lazy

`Done()` creates the channel on first use under the mutex and stores it in the
atomic value; later calls load it without locking and always return the same
channel. If a context is cancelled before anyone called `Done`, `cancel` stores
a shared package level `closedchan` instead of allocating a new channel. So a
context nobody waits on costs no channel at all. Reading `Err()` takes the
mutex and does not create a channel.

## WithDeadline and WithTimeout

`WithTimeout(parent, d)` is `WithDeadline(parent, time.Now().Add(d))`.
`WithDeadline` does these steps:

- If the parent's deadline is already earlier, it returns a plain `WithCancel`
  child, since the parent will fire first.
- It builds a `timerCtx` and calls `propagateCancel`.
- If the deadline has already passed, it cancels with `DeadlineExceeded` and
  returns, so no timer is created.
- Otherwise it starts `time.AfterFunc(dur, ...)` that cancels the context with
  `DeadlineExceeded`. See [chapter 11](11-timers-netpoller.md) for how timers
  run.

`timerCtx.cancel` also stops the timer, which is why you must call the
`CancelFunc` even when the deadline will fire on its own: it releases the timer
early. Since Go 1.23 an unreferenced timer is collected anyway, but the child
would still sit in the parent's map until the deadline.

## AfterFunc

`context.AfterFunc(ctx, f)` runs `f` in its own goroutine after `ctx` is
cancelled. Internally it creates an `afterFuncCtx`, which is a `cancelCtx`
attached to `ctx` with `propagateCancel`, so it lives in the same `children`
map. When the parent cancels, the node starts `f` once. The returned `stop`
function removes the node and reports whether it prevented the call. If `f`
already started, `stop` returns `false` and does not wait for `f` to finish.

## Cause

`Err()` returns only `Canceled` or `DeadlineExceeded`. `WithCancelCause` gives
the `CancelCauseFunc` a second argument, and `context.Cause(ctx)` returns it.
A child inherits the cause of the ancestor that was cancelled. If no cause was
given, `Cause` returns `Err()`. `WithDeadlineCause` and `WithTimeoutCause` set
the cause that is used when the timer fires.

## Common leaks

- **Not calling `cancel`.** The child stays in the parent's `children` map, and
  its timer, if any, stays armed, until the parent is cancelled. With a
  `Background` parent that is forever. `go vet` reports the lost cancel
  function.
- **A custom context without an `AfterFunc` method** costs a goroutine per
  derived child until one side is cancelled.
- **Waiting on `Done` in a goroutine that is never cancelled.** The goroutine
  blocks forever. Every goroutine started for a context needs a path that
  ends.
- **Storing contexts in structs with a long life.** It keeps the whole parent
  chain, and its values, reachable.
- **`WithoutCancel`** detaches a context from its parent's cancellation, so
  work started from it survives the request. That is sometimes wanted, and
  sometimes a leak.

## Simplifications in this chapter

- The `canceler` interface, the `cancelCtxKey` lookup in `parentCancelCtx`
  and the check that the parent's `done` channel matches are summarised.
- `WithoutCancel`, `WithValue` internals and `contextName` for `String()` are
  left out.
- Lock ordering, where `cancel` holds the parent lock while locking children,
  is not shown.
- The example avoids timers firing: tests use a deadline already in the past
  so nothing depends on timing.

## Common misconceptions

- **"Cancelling a child cancels the parent."** The link only goes downward.
- **"Every `Done()` call allocates a channel."** It is created once, lazily, and
  may never be created.
- **"`WithTimeout` makes a goroutine that sleeps."** It uses a timer with a
  callback, not a sleeping goroutine.
- **"I can skip `defer cancel()` because the timeout will fire."** The timeout
  frees the context eventually, but calling `cancel` frees it now.
- **"`ctx.Err()` tells me why."** It tells only which kind. Use `Cause`.

## Check yourself

<details markdown="1">
<summary>1. Which structure lets one cancel reach all descendants?</summary>

Each `cancelCtx` has a `children` map. `cancel` closes its own channel and
calls `cancel` on every child, recursively.
</details>

<details markdown="1">
<summary>2. When does <code>WithCancel</code> start a goroutine?</summary>

Only when the parent is a custom context that is not a standard `cancelCtx`
and has no `AfterFunc` method.
</details>

<details markdown="1">
<summary>3. What happens if you create a child of an already cancelled parent?</summary>

It is cancelled immediately with the parent's error and cause, and is never
added to the parent's map.
</details>

<details markdown="1">
<summary>4. Why call <code>cancel</code> when a timeout would fire anyway?</summary>

It stops the timer and removes the child from the parent's map now instead of
at the deadline.
</details>

Next: [chapter 15](15-sync-once-waitgroup-atomic.md) covers `sync.Once`, `sync.WaitGroup` and `sync/atomic`.

## References

- Go source at go1.25.0: [`context/context.go`](https://github.com/golang/go/blob/go1.25.0/src/context/context.go)
- [`context` package documentation](https://pkg.go.dev/context@go1.25.0): `WithCancel`, `WithDeadline`, `AfterFunc`, `Cause`
- [Go Concurrency Patterns: Context](https://go.dev/blog/context) and [Contexts and structs](https://go.dev/blog/context-and-structs)
