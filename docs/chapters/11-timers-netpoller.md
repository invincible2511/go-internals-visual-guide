---
title: How timers and the network poller work
description: How Go parks goroutines on time.Sleep, timers and network I/O without blocking threads - per-P timer heaps, Go 1.23 timer channels, the netpoller.
---

# How timers and the network poller work: waiting without a thread

> [!TIP]
> **In one minute**
>
> - A goroutine in `time.Sleep`, on a timer, or reading a socket holds no OS thread. It is parked with a note of what will wake it.
> - Timers live in per-processor heaps (the earliest always on top) that the scheduler checks while looking for work. Since Go 1.23, a channel timer is in a heap only while a goroutine waits on it.
> - Sockets are registered with the OS (epoll, kqueue, IOCP). When data arrives, the network poller wakes only the goroutine waiting on that socket.
> - So thousands of idle connections cost a few threads, not thousands. Regular file reads and cgo calls are different: each still holds a thread while it waits.

A Go server can have thousands of goroutines in `time.Sleep`, in a `select`
with a timeout, or in `conn.Read` waiting for a client. None of them holds an
OS thread while it waits. The scheduler parks each one and keeps a note of
what would make it runnable again: a point in time, or a socket becoming
ready. Two runtime mechanisms hold those notes: per-P timer heaps and the
network poller. They meet in one place, the scheduler loop, and this chapter
follows a goroutine through both.

Example code: [`examples/11-timers-netpoller`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/11-timers-netpoller)

## What the example shows

```text
$ go run ./examples/11-timers-netpoller
sleep: 10000 goroutines slept at the same time: true; shortest sleep 100ms; OS threads created meanwhile: 6
netpoller: 1000 goroutines parked in [IO wait] on TCP reads; OS threads created meanwhile: 0
netpoller: a write to connection 500 woke reader 500; 999 readers still parked
deadline: Read returned "read tcp 127.0.0.1:46507->127.0.0.1:49270: i/o timeout" after 51ms; os.ErrDeadlineExceeded: true
timer: Stop after expiry returned true; stale value received afterwards: false
timer: Reset after expiry returned true; stale value received afterwards: false
timer: len(t.C) = 0, cap(t.C) = 0
timer: an unreferenced, unstopped one-hour timer was garbage collected: true
```

(Linux, Go 1.25.0. Thread counts come from the
[`threadcreate` profile](https://pkg.go.dev/runtime/pprof#Profile) and depend
on the machine and `GOMAXPROCS`; Windows gives similar numbers.) Ten thousand
sleeping goroutines and a thousand goroutines blocked on sockets need a
handful of threads, not one each. The rest of the chapter explains why, and
where the last four lines come from.

## Parking: what "blocked" means for a goroutine

When a goroutine has to wait, the runtime calls `gopark`: the goroutine's
state becomes waiting, it is taken off the thread, and the thread's P picks
another goroutine to run (see
[How the Go scheduler works](01-scheduler.md#blocking-does-not-waste-a-threads-p)).
Parking is cheap, but something must later call `goready` to put the
goroutine back in a run queue. For a channel, that is the goroutine on the
other end. For `time.Sleep`, it is a timer. For `conn.Read`, it is the network
poller. The wait reason appears in goroutine dumps: `[sleep]`, `[select]`,
`[IO wait]`. The example counts readers in `[IO wait]` by reading such a dump.

## Timers live in per-P heaps

The runtime's
[`timer`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L45-L118)
is small: a time `when`, an optional `period`, and a function `f` with an
argument to call at that time. Every P owns a
[`timers`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L130-L159)
set: a heap ordered by `when`, so the earliest timer is always at the top. It
is a 4-ary heap
([`timerHeapN = 4`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L1340)),
which is shallower than a binary heap. A new timer goes into the heap of the P
that is running the goroutine that set it
([`maybeAdd`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L690-L754)).

Per-P heaps date from Go 1.14. Before that, timers lived in 64 global buckets,
each served by its own `timerproc` goroutine
([Go 1.13 `time.go`](https://github.com/golang/go/blob/go1.13/src/runtime/time.go#L39-L57)),
so firing a timer meant waking that goroutine and switching to it. The
[Go 1.14 release notes](https://go.dev/doc/go1.14#runtime) describe the
result of the change as "less lock contention and fewer context switches".

**`time.Sleep`** is
[`timeSleep`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L327-L374)
in the runtime. Each goroutine has one timer of its own (`gp.timer`),
allocated on its first sleep and reused after that. Its function is
`goroutineReady`, which calls `goready` on the sleeping goroutine. The timer
is put in the heap only after the goroutine is parked, by `resetForSleep`;
the comment explains that with a very short sleep, the timer could otherwise
fire before the goroutine had finished parking.

**Who runs timers.** No thread or goroutine is dedicated to them. The
scheduler checks timers whenever it looks for work. `findRunnable` first runs
the expired timers of its own P
([`proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L3389)),
and a thread that is about to steal work also runs expired timers of other
Ps (`stealWork`). Timer functions run inside the scheduler on the system
stack, so they must not block: they make a goroutine runnable, send on a
buffered channel, or start a goroutine (`time.AfterFunc` runs its function
in a new goroutine).

**Who waits for the next timer.** When no P has anything to run, one thread
blocks in the network poller with a timeout equal to the time until the
earliest timer across all Ps
([`proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L3705-L3763)).
The other idle threads sleep until woken. If a goroutine then adds a timer
that should fire earlier than that timeout,
[`wakeNetPoller`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L3973-L3993)
interrupts the poller (`netpollBreak`) so it can recompute.

```mermaid
flowchart TD
    A["findRunnable: this P needs a goroutine"] --> T["run this P's expired timers<br/>(a fired sleep timer makes its goroutine runnable)"]
    T --> Q{"a runnable goroutine in a run queue?"}
    Q -- yes --> RUN["run it"]
    Q -- no --> NP{"goroutines waiting on the network?"}
    NP -- yes --> POLL0["poll without blocking:<br/>make ready readers and writers runnable"]
    POLL0 --> Q2{"got one?"}
    Q2 -- yes --> RUN
    Q2 -- no --> ST
    NP -- no --> ST["steal goroutines from other Ps,<br/>and run their expired timers"]
    ST --> Q3{"found work?"}
    Q3 -- yes --> RUN
    Q3 -- no --> IDLE["release the P"]
    IDLE --> BLK["one thread blocks in the poller until<br/>a socket is ready or the earliest timer is due"]
    BLK --> A
```

Stopping or resetting a timer cannot always touch the heap that holds it,
because the heap may belong to another P. `stop` marks the timer as a
"zombie" and leaves it in place
([`stop`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L493-L541)).
The owning P drops zombies when they reach the top of its heap, and cleans
the whole heap when more than a quarter of it is zombies
([`check`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L1020-L1031)).

## Timer channels since Go 1.23

`time.NewTimer`, `time.After`, `time.NewTicker` and `time.Tick` deliver on a
channel. Go 1.23 changed how those channels work, and the change has
user-visible effects
([Go 1.23 release notes](https://go.dev/doc/go1.23#timer-changes)).

The trick is that **a channel timer is only in a timer heap while some
goroutine is blocked receiving from its channel.**
[`needsAdd`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L677-L688)
says so directly: a timer with a channel is added only if `t.blocked > 0`.
A goroutine that blocks on the channel, alone or in a `select`, adds the
timer to its P's heap
([`blockTimerChan`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L1467-L1505));
when the last such goroutine stops waiting, the timer is marked for removal
([`unblockTimerChan`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L1507-L1529)).
If nobody is waiting when the time comes, nothing happens until someone looks
at the channel. A receive, including a non-blocking one in a `select` with
`default`, first checks whether the timer has expired and, if so, sends the
value right then
([`maybeRunChan`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go#L1436-L1465)).
The value is back-dated to the moment the timer was due
([`sendTime`](https://github.com/golang/go/blob/go1.25.0/src/time/sleep.go#L179-L190)),
so the receiver cannot tell that the send happened late.

```mermaid
flowchart TD
    NEW["t := time.NewTimer(d)<br/>not in any timer heap"] --> WAIT{"what does the program do with t.C?"}
    WAIT -- "blocks on it, alone or in select" --> HEAP["blockTimerChan: add t to this P's heap"]
    HEAP --> FIRE["timer due: send the time, receiver runs"]
    HEAP -- "select took another case" --> Z["unblockTimerChan: mark t for removal"]
    Z --> WAIT
    WAIT -- "receives after the due time" --> LATE["maybeRunChan: send now, back-dated"]
    WAIT -- "Stop or Reset" --> STOP["discard any value not yet received"]
    WAIT -- "drops every reference" --> GC["nothing in the runtime points to t:<br/>the GC frees it"]
```

Three consequences follow, and the example tests each one:

- **Unreferenced timers are garbage collected**, even if they were never
  stopped and have not fired. Before Go 1.23 an unstopped timer stayed in a
  heap until it fired, so `time.After(time.Hour)` in a loop kept every timer
  alive for an hour, and a `time.Tick` ticker was never freed
  ([`time.NewTimer`](https://pkg.go.dev/time#NewTimer),
  [`time.Tick`](https://pkg.go.dev/time#Tick)). The example creates a
  one-hour timer, drops it, and sees a cleanup registered with
  [`runtime.AddCleanup`](https://pkg.go.dev/runtime#AddCleanup) run after a
  GC.
- **No stale values after `Stop` or `Reset`.** The channel is created with a
  one-element buffer, but `Stop` and `Reset` drain it and bump a sequence
  number that cancels any send in progress, under the timer's send lock.
  "Any receive from t.C after Stop has returned is guaranteed to block
  rather than receive a stale time value"
  ([`Timer.Stop`](https://pkg.go.dev/time#Timer.Stop)), and the same holds for
  [`Reset`](https://pkg.go.dev/time#Timer.Reset). The old advice to drain
  `t.C` after a `Stop` that returned false is no longer needed. In the
  example, a timer expires unreceived, and `Stop` still returns true.
- **`len` and `cap` of a timer channel are 0.** Since the runtime may take a
  value back out of the buffer, it presents the channel as unbuffered
  ([`chanlen`, `chancap`](https://github.com/golang/go/blob/go1.25.0/src/runtime/chan.go#L818-L850)).
  Code that polled `len(t.C)` should use a non-blocking receive.

The new behaviour applies when the main module's `go.mod` says `go 1.23` or
later; this repository says `go 1.25.0`. `GODEBUG=asynctimerchan=1` restores
the old behaviour, and the example's timer tests fail with it.

## The network poller

The network poller (netpoller) is the runtime's interface to the operating
system's readiness or completion APIs: epoll on Linux, kqueue on macOS and the
BSDs, I/O completion ports on Windows, and a few others
([`netpoll.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L15-L40)).

Every socket the `net` package opens is put in non-blocking mode and
registered with the poller once. On Linux,
[`netpollopen`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll_epoll.go#L49-L55)
asks epoll for read, write and hang-up events in edge-triggered mode, so the
registration does not need to be renewed after each event. The runtime's
record for the descriptor is a
[`pollDesc`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L71-L115).
Besides the descriptor, it has two slots, `rg` and `wg`, each holding at
most one parked goroutine: the reader and the writer. A slot is in one of
four states: empty, "ready" (an event arrived that nobody has consumed yet),
"about to park", or a pointer to the parked goroutine
([comment](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L51-L67)).

A `conn.Read` on Linux goes like this:

```mermaid
sequenceDiagram
    participant G as goroutine
    participant FD as internal/poll
    participant RT as runtime
    participant K as kernel (epoll)
    G->>FD: conn.Read(buf)
    FD->>K: read(fd): no data, EAGAIN
    FD->>RT: runtime_pollWait(pd, 'r')
    RT->>RT: netpollblock: rg = this goroutine, gopark [IO wait]
    Note over RT: the thread runs other goroutines
    K-->>RT: data arrives: epoll_wait, called from the scheduler, returns pd
    RT->>RT: netpollready: take the goroutine from rg, make it runnable
    RT->>FD: runtime_pollWait returns
    FD->>K: read(fd) again: returns the data
    FD-->>G: n, nil
```

The loop on the left is
[`FD.Read`](https://github.com/golang/go/blob/go1.25.0/src/internal/poll/fd_unix.go#L141-L173):
try the system call, and on `EAGAIN` wait for readiness and try again. The
waiting is
[`poll_runtime_pollWait`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L342-L361)
and
[`netpollblock`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L544-L583).
On the right, whoever calls `netpoll` turns each event into a runnable
goroutine through
[`netpollready`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L483-L510).
Three places in the runtime call it:

- `findRunnable` polls without blocking before it tries to steal work
  ([`proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L3460-L3484)),
  one thread at a time.
- A thread with nothing to do blocks in `netpoll` until the next timer, as
  in the first diagram. This is the same call: timers and sockets share one
  wait.
- `sysmon`, the background monitor thread, polls without blocking if nobody
  has polled for more than 10 ms
  ([`proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L6295-L6311)),
  so ready sockets are not missed while every P is busy running goroutines.

In the example, 1,000 goroutines block reading idle loopback connections.
A goroutine dump shows all of them in `[IO wait]`, and in the run above no
new thread was created while they parked. A write to connection 500 makes the poller report that one socket,
and only reader 500 returns; the other 999 stay parked.

**Windows** uses completion instead of readiness. `internal/poll` starts an
overlapped read, and if it is pending, waits on the same `pollDesc`
([`execIO`](https://github.com/golang/go/blob/go1.25.0/src/internal/poll/fd_windows.go#L217-L250));
the poller learns that the read finished from the I/O completion port
([`netpoll_windows.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll_windows.go#L154-L200)).
The goroutine still parks in `[IO wait]` and the example behaves the same.

## Deadlines are timers on the poll descriptor

`SetReadDeadline` and `SetWriteDeadline` connect the two mechanisms. Each
`pollDesc` has a read timer `rt` and a write timer `wt`.
[`poll_runtime_pollSetDeadline`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L372-L449)
sets the timer to fire at the deadline, with a sequence number so that a
timer from an earlier deadline is ignored if it fires late. When the timer
fires,
[`netpolldeadlineimpl`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go#L622-L662)
marks the deadline as expired and unparks the reader. `runtime_pollWait`
returns a timeout code, which `internal/poll` turns into
[`os.ErrDeadlineExceeded`](https://pkg.go.dev/os#ErrDeadlineExceeded)
([`convertErr`](https://github.com/golang/go/blob/go1.25.0/src/internal/poll/fd_poll_runtime.go#L116-L129)).
The example sets a 50 ms read deadline on a connection that never receives
data, and `Read` returns `i/o timeout` after about 50 ms. A reader waiting
for data and a reader waiting for its deadline are the same parked goroutine;
whichever event comes first wakes it.

## What still blocks a thread

The poller only handles descriptors it can register. A goroutine in any
other blocking system call takes its thread into the kernel with it, and the
scheduler hands that thread's P to another thread so the rest of the program
keeps running (see
[How the Go scheduler works](01-scheduler.md#blocking-does-not-waste-a-threads-p)).
Common cases:

- **Regular files.** The `os` package uses the poller for pipes and similar
  descriptors since [Go 1.9](https://go.dev/doc/go1.9#ospkgos). epoll
  rejects regular files, and `os` falls back to blocking I/O for them
  ([`os/file_unix.go`](https://github.com/golang/go/blob/go1.25.0/src/os/file_unix.go#L194-L218));
  on macOS and the BSDs, regular files are not even tried.
- **cgo calls**, including the cgo DNS resolver when it is selected
  ([`net` package docs](https://pkg.go.dev/net#hdr-Name_Resolution)).
- **Other system calls** that wait, such as `syscall.Flock`, or a read on a
  descriptor opened outside the `os` and `net` packages.

A program that runs many of these at once can end up with many threads. The
limit is set by [`debug.SetMaxThreads`](https://pkg.go.dev/runtime/debug#SetMaxThreads)
(10,000 by default); a program that needs more crashes.

## Simplifications in this chapter

- The scheduler loop in the first diagram is condensed; chapter 1 shows the
  run queue order in more detail. GC work and tracing are left out.
- Timers are shown with two states, in a heap or not. The runtime also
  tracks timers that were modified but not yet moved within the heap
  (`timerModified`), and fixes them up lazily (`adjust`).
- A Ticker's channel follows the same rules as a Timer's channel. The timers
  behind `time.Sleep`, `time.AfterFunc` and read and write deadlines have no
  channel, so they stay in a heap until they fire or are stopped.
- When the number of Ps shrinks, the timers of the removed Ps are moved to
  other Ps (`timers.take`). The fake-time timers of `testing/synctest`
  bubbles are kept in the bubble, not in a P. Neither is shown.
- The poller on Solaris, illumos and AIX is level-triggered and re-arms on
  each wait; only edge-triggered epoll and kqueue are described.
- `netpollblock` has a race-free handshake (the "about to park" state) with
  a concurrent event, timeout or close; its details are left out.

## Common misconceptions

- **"`time.Sleep` blocks a thread."** It parks the goroutine with a timer.
  The thread runs other goroutines.
- **"Every timer has its own goroutine."** Timers are entries in per-P heaps,
  run by the scheduler. Only `time.AfterFunc` starts a goroutine, and only
  when the timer fires.
- **"One goroutine per connection means one thread per connection."**
  Goroutines blocked on sockets are parked in the netpoller. Thread count
  depends on `GOMAXPROCS` and on blocking system calls, not on connections.
- **"`time.After` in a `select` loop leaks timers; always use `NewTimer` and
  `Stop`."** True before Go 1.23. Since Go 1.23, a timer nobody references is
  collected; the docs now say "There is no reason to prefer NewTimer when
  After will do" ([`time.After`](https://pkg.go.dev/time#After)).
- **"After `Stop` returns false, drain the channel with `<-t.C`."** That was
  the pre-Go 1.23 pattern. Today it blocks forever if the value was already
  received or discarded, because `Stop` guarantees no stale value remains.
- **"Timers fire exactly on time."** `time.Sleep` pauses "for at least the
  duration d" ([`time.Sleep`](https://pkg.go.dev/time#Sleep)). The goroutine
  then has to be scheduled, and an idle program waits in the poller, whose
  timeout on Linux is a whole number of milliseconds
  ([`netpoll_epoll.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll_epoll.go#L99-L118)).

## Check yourself

<details markdown="1">
<summary>1. Nothing is runnable, one goroutine sleeps for 2 s, and another waits in <code>conn.Read</code>. What is the program's thread doing?</summary>

Blocked in the poller (`epoll_wait` on Linux) with a timeout of about 2 s.
It returns when the socket gets data or when the timeout ends, then runs the
expired sleep timer or makes the reader runnable. The other threads are
asleep.
</details>

<details markdown="1">
<summary>2. In Go 1.25, a loop runs <code>select { case v := &lt;-ch: ...; case &lt;-time.After(time.Minute): ... }</code> a million times, and <code>ch</code> always wins. How many timers are alive at the end?</summary>

None that anything still references. Each timer was in a heap only while
the `select` was blocked, and was marked for removal when `ch` won. After
that it is ordinary garbage, which the GC frees. Before Go 1.23, each one
would have stayed in a heap, and in memory, for a minute.
</details>

<details markdown="1">
<summary>3. Why does the netpoller register each socket once in edge-triggered mode instead of asking for one event per read?</summary>

A goroutine waits only after a read has failed with `EAGAIN`, so the
socket's buffer is empty and the next arrival of data is an edge. Registering
once at creation avoids one system call per wait. The `pollDesc` remembers an
event that arrives before the goroutine has parked (the "ready" state), so
it is not lost.
</details>

<details markdown="1">
<summary>4. A service reads 500 large files from disk concurrently, each in its own goroutine. Do the goroutines park in the netpoller?</summary>

No. Regular files cannot be registered with epoll or kqueue, so each read is
a blocking system call that holds a thread while it runs. The scheduler hands
off the P, so other goroutines keep running, but the program may create many
threads.
</details>

## References

- Go source: [`runtime/time.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/time.go) (`timer`, `timers`, `timeSleep`, `needsAdd`, `blockTimerChan`, `maybeRunChan`, `stop`), [`runtime/netpoll.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll.go) (`pollDesc`, `netpollblock`, `netpollready`, deadlines), [`runtime/netpoll_epoll.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll_epoll.go), [`runtime/netpoll_windows.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/netpoll_windows.go), [`runtime/proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go) (`findRunnable`, `wakeNetPoller`, `sysmon`), [`internal/poll/fd_unix.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/poll/fd_unix.go), [`time/sleep.go`](https://github.com/golang/go/blob/go1.25.0/src/time/sleep.go)
- [Go 1.23 release notes: timer changes](https://go.dev/doc/go1.23#timer-changes), [Go 1.14 release notes: runtime](https://go.dev/doc/go1.14#runtime), [Go 1.9 release notes: os](https://go.dev/doc/go1.9#ospkgos)
- Package docs: [`time.NewTimer`](https://pkg.go.dev/time#NewTimer), [`time.Timer.Stop`](https://pkg.go.dev/time#Timer.Stop), [`time.Timer.Reset`](https://pkg.go.dev/time#Timer.Reset), [`time.After`](https://pkg.go.dev/time#After), [`time.Sleep`](https://pkg.go.dev/time#Sleep), [`net.Conn`](https://pkg.go.dev/net#Conn) (deadlines), [`os.ErrDeadlineExceeded`](https://pkg.go.dev/os#ErrDeadlineExceeded), [`runtime.AddCleanup`](https://pkg.go.dev/runtime#AddCleanup), [`runtime/debug.SetMaxThreads`](https://pkg.go.dev/runtime/debug#SetMaxThreads), [`runtime/pprof.Profile`](https://pkg.go.dev/runtime/pprof#Profile)
- [GODEBUG settings](https://go.dev/doc/godebug) (`asynctimerchan`)

Next chapter: [How Go generics are implemented](12-generics.md).
