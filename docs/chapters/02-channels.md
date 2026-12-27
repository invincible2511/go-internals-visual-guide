---
title: How Go channels work
description: How Go channels work inside the runtime - hchan, buffered vs unbuffered channels, send and receive, close semantics and select, with diagrams.
---

# How Go channels work: hchan, buffering, close and select

> [!TIP]
> **In one minute**
>
> - A channel is a pointer to a small runtime structure: a queue, a lock, and two waiting lists for senders and receivers. It is not lock-free.
> - An unbuffered channel only completes a send when a receiver takes the value, so it syncs two goroutines. A buffered one lets senders run ahead until it fills.
> - Sending on a closed channel panics, and so does closing it twice. Receivers get the leftover values, then zero values. So only the sending side should close.
> - In `select`, ready cases are picked at random, so the first has no priority. A nil channel is never ready, which switches its case off.

A channel is a pointer to a runtime structure called `hchan`. Knowing what is
inside it explains which operations block, which panic, and why `select`
behaves the way it does.

Example code: [`examples/02-channels`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/02-channels)

## Inside `hchan`

From [`runtime/chan.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/chan.go), trimmed:

```go
type hchan struct {
    qcount   uint           // values currently in the buffer
    dataqsiz uint           // buffer capacity (0 for unbuffered)
    buf      unsafe.Pointer // ring buffer of dataqsiz elements
    elemsize uint16
    closed   uint32
    sendx    uint   // next slot to write
    recvx    uint   // next slot to read
    recvq    waitq  // goroutines blocked in receive
    sendq    waitq  // goroutines blocked in send
    lock     mutex
}
```

```mermaid
flowchart LR
    subgraph H["hchan (make(chan int, 4))"]
        direction TB
        L["lock"]
        Q["qcount=2, dataqsiz=4"]
        X["recvx=1, sendx=3"]
        RQ["recvq: waiting receivers"]
        SQ["sendq: waiting senders"]
    end
    subgraph B["buf (ring)"]
        direction LR
        s0["[0] empty"] --- s1["[1] 10"] --- s2["[2] 20"] --- s3["[3] empty"]
    end
    H -->|buf| B
```

Every operation takes `lock`. A channel is a queue with a mutex and two wait
lists, not a lock-free structure.

## Send and receive, step by step

A send `ch <- v`:

1. If a receiver is waiting in `recvq`, copy `v` **directly** into that
   receiver's variable (even onto its stack) and make it runnable. The buffer
   is not touched.
2. Else, if the buffer has room, copy `v` into `buf[sendx]` and return.
3. Else, park the sender in `sendq` until a receiver arrives.

A receive `<-ch` is the mirror image. One detail: when the buffer is full and
senders are waiting, the receiver takes the value at the head of the buffer
and moves the first waiting sender's value into the freed slot, so FIFO order
is kept.

```mermaid
sequenceDiagram
    participant S as Sender G
    participant C as hchan (unbuffered)
    participant R as Receiver G
    S->>C: ch <- v (no receiver waiting)
    Note over S: parked in sendq
    R->>C: <-ch
    C-->>R: value copied from sender
    C-->>S: sender made runnable
    Note over S,R: the handoff is the synchronization point
```

For an unbuffered channel there is no buffer, so a send only completes when a
receiver takes the value. That is why an unbuffered channel synchronizes two
goroutines and a buffered one decouples them up to its capacity.

## The rules worth memorizing

| Operation | nil channel | open channel | closed channel |
|---|---|---|---|
| send | blocks forever | blocks or proceeds | **panics** |
| receive | blocks forever | blocks or proceeds | buffered values, then zero value and `ok == false` |
| close | **panics** | closes, wakes all waiters | **panics** |
| `len`, `cap` | 0 | current values | current values |

Closing wakes every goroutine in `recvq` (they get zero values) and every
goroutine in `sendq` (they panic). That is why only the sender side should
close.

## `select`

When `select` runs, the runtime:

1. Shuffles the cases into a random **poll order** and sorts them by channel
   address into a **lock order** (locking in a consistent order avoids
   deadlock between two selects).
2. Locks all the channels and checks the cases in poll order. The first ready
   case wins. Because the order is random, no case is favoured when several
   are ready.
3. If none are ready and there is a `default`, it runs.
4. Otherwise it enqueues the goroutine on every channel's wait queue and
   parks. The first channel to fire wakes it, and it removes itself from the
   others.

The test `TestSelectChoosesRandomlyAmongReadyCases` shows the random choice:
over 10,000 rounds with both channels ready, each case wins about half of the
time.

A nil channel is never ready. Setting a channel variable to `nil` is the
idiomatic way to switch off one case of a `select` after that channel is
closed (see `nilChannelDisablesCase` in the example).

## Common misconceptions

- **"Buffered channels are asynchronous, so they cannot block."** They block
  when full (send) or empty (receive).
- **"Closing a channel frees it."** Closing is a signal to receivers. The
  channel is freed by the garbage collector when unreachable, closed or not.
  You do not need to close a channel that nobody ranges over.
- **"The first case in `select` has priority."** Ready cases are chosen
  uniformly at random.
- **"Channels are lock-free."** Each `hchan` has a mutex. For a simple shared
  counter, `sync/atomic` or `sync.Mutex` is cheaper.

## Check yourself

<details markdown="1">
<summary>1. What does <code>v, ok := &lt;-ch</code> return on a closed channel that still has two buffered values?</summary>

The two buffered values with `ok == true`, then the zero value with
`ok == false` on every receive after that.
</details>

<details markdown="1">
<summary>2. Why can a send on an unbuffered channel copy straight into the receiver's stack?</summary>

The receiver is parked, so its stack cannot move or change while the sender
writes. The runtime does this copy while holding the channel lock and with
the appropriate write barriers.
</details>

<details markdown="1">
<summary>3. Why does closing a channel from the receiver side cause problems?</summary>

Senders that are blocked or that send later will panic with "send on closed
channel". Only the side that knows no more values will be sent can close
safely.
</details>

<details markdown="1">
<summary>4. How do you stop receiving from one channel in a <code>select</code> loop while still receiving from another?</summary>

Set that channel variable to `nil`. A nil channel is never ready, so its case
is never chosen.
</details>

## References

- [The Go Programming Language Specification: Channel types, Send statements, Receive operator, Select statements](https://go.dev/ref/spec#Channel_types)
- Go source: [`runtime/chan.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/chan.go) and [`runtime/select.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/select.go)
- [The Go Memory Model: Channel communication](https://go.dev/ref/mem#chan)
- [Effective Go: Channels](https://go.dev/doc/effective_go#channels)
