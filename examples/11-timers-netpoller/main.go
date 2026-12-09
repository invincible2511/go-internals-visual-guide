// Command timers shows that goroutines waiting for time or for the network
// are parked by the runtime instead of holding an OS thread, and shows the
// timer channel guarantees that Go 1.23 introduced.
//
// Thread counts come from the "threadcreate" profile: the number of OS
// threads the runtime has created so far. They depend on the machine and on
// GOMAXPROCS, but not on how many goroutines are waiting.
package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"time"
)

func main() {
	s := sleepers(10_000, 100*time.Millisecond)
	fmt.Printf("sleep: %d goroutines slept at the same time: %v; shortest sleep %v; OS threads created meanwhile: %d\n",
		s.n, s.overlapped, s.shortest.Round(time.Millisecond), s.threads)

	p, err := pollers(1000)
	if err != nil {
		fmt.Fprintln(os.Stderr, "netpoller demo:", err)
		os.Exit(1)
	}
	fmt.Printf("netpoller: %d goroutines parked in [IO wait] on TCP reads; OS threads created meanwhile: %d\n",
		p.parked, p.threads)
	fmt.Printf("netpoller: a write to connection %d woke reader %d; %d readers still parked\n", p.wrote, p.woke, p.still)

	elapsed, err := readWithDeadline(50 * time.Millisecond)
	fmt.Printf("deadline: Read returned %q after %v; os.ErrDeadlineExceeded: %v\n",
		err, elapsed.Round(time.Millisecond), errors.Is(err, os.ErrDeadlineExceeded))

	stopped, stale := stopAfterExpiry()
	fmt.Printf("timer: Stop after expiry returned %v; stale value received afterwards: %v\n", stopped, stale)
	active, stale := resetAfterExpiry()
	fmt.Printf("timer: Reset after expiry returned %v; stale value received afterwards: %v\n", active, stale)
	l, c := timerChanLenCap()
	fmt.Printf("timer: len(t.C) = %d, cap(t.C) = %d\n", l, c)
	fmt.Println("timer: an unreferenced, unstopped one-hour timer was garbage collected:", timerCollected())
}

// threadsCreated returns the number of OS threads the runtime has created.
func threadsCreated() int {
	return pprof.Lookup("threadcreate").Count()
}

type sleepResult struct {
	n          int
	overlapped bool          // every sleep started before any sleep ended
	shortest   time.Duration // time.Sleep(d) promises at least d
	threads    int           // OS threads created while the goroutines ran
}

// sleepers starts n goroutines that each call time.Sleep(d). A sleeping
// goroutine is parked with a timer in its P's timer heap; it holds no thread.
func sleepers(n int, d time.Duration) sleepResult {
	before := threadsCreated()
	starts := make([]time.Time, n)
	ends := make([]time.Time, n)
	gate := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-gate // start sleeping together, not as each goroutine is created
			starts[i] = time.Now()
			time.Sleep(d)
			ends[i] = time.Now()
		})
	}
	close(gate)
	wg.Wait()

	r := sleepResult{n: n, threads: threadsCreated() - before, shortest: ends[0].Sub(starts[0])}
	lastStart, firstEnd := starts[0], ends[0]
	for i := range n {
		if starts[i].After(lastStart) {
			lastStart = starts[i]
		}
		if ends[i].Before(firstEnd) {
			firstEnd = ends[i]
		}
		r.shortest = min(r.shortest, ends[i].Sub(starts[i]))
	}
	r.overlapped = lastStart.Before(firstEnd)
	return r
}

type pollResult struct {
	parked  int // goroutines seen in state "IO wait" inside readOne
	threads int // OS threads created while they were set up and parked
	wrote   int // the connection that got one byte
	woke    int // the reader that returned
	still   int // readers still parked after that
}

// pollers opens n loopback TCP connections and starts one goroutine per
// connection that reads from it. No data is sent, so every reader parks in
// the network poller. Then one byte is written to one connection.
func pollers(n int) (pollResult, error) {
	var r pollResult
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return r, err
	}
	defer ln.Close()

	before := threadsCreated()
	woke := make(chan int, n)
	var wg sync.WaitGroup
	var conns []net.Conn // both ends of every connection
	defer func() {
		for _, c := range conns {
			c.Close() // readers get an error and return
		}
		wg.Wait()
	}()
	clients := make([]net.Conn, 0, n)
	for i := range n {
		client, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			return r, err
		}
		conns = append(conns, client)
		server, err := ln.Accept()
		if err != nil {
			return r, err
		}
		conns = append(conns, server)
		clients = append(clients, client)
		wg.Go(func() { readOne(i, server, woke) })
	}

	// Wait until every reader is parked. This polls a goroutine dump, so it
	// does not depend on how long parking takes.
	deadline := time.Now().Add(30 * time.Second)
	for r.parked = parkedIn("IO wait", "readOne("); r.parked < n; r.parked = parkedIn("IO wait", "readOne(") {
		if time.Now().After(deadline) {
			return r, fmt.Errorf("only %d of %d readers parked", r.parked, n)
		}
		time.Sleep(time.Millisecond)
	}
	r.threads = threadsCreated() - before

	r.wrote = n / 2
	if _, err := clients[r.wrote].Write([]byte{1}); err != nil {
		return r, err
	}
	r.woke = <-woke
	r.still = parkedIn("IO wait", "readOne(")
	return r, nil
}

// readOne blocks in conn.Read. On a socket with no data, the read system call
// fails with EAGAIN (or, on Windows, the overlapped read is pending) and the
// goroutine parks until the poller reports the socket ready.
func readOne(i int, conn net.Conn, woke chan<- int) {
	var buf [1]byte
	if _, err := conn.Read(buf[:]); err == nil {
		woke <- i
	}
}

// parkedIn counts goroutines whose header shows the wait reason and whose
// stack contains frame, by reading a dump of all goroutines.
func parkedIn(reason, frame string) int {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	count := 0
	for g := range strings.SplitSeq(string(buf), "\n\n") {
		header, _, _ := strings.Cut(g, "\n")
		if strings.Contains(header, "["+reason) && strings.Contains(g, frame) {
			count++
		}
	}
	return count
}

// readWithDeadline reads from a connection that never receives data, with
// a read deadline. The deadline is a runtime timer that unparks the reader.
func readWithDeadline(d time.Duration) (time.Duration, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		return 0, err
	}
	defer client.Close()
	server, err := ln.Accept()
	if err != nil {
		return 0, err
	}
	defer server.Close()

	start := time.Now()
	if err := server.SetReadDeadline(start.Add(d)); err != nil {
		return 0, err
	}
	var buf [1]byte
	_, err = server.Read(buf[:])
	return time.Since(start), err
}

// stopAfterExpiry lets a timer expire without receiving from it, then stops
// it. Since Go 1.23, the expired but unreceived value is discarded and Stop
// reports that it stopped the timer.
func stopAfterExpiry() (stopped, staleReceived bool) {
	t := time.NewTimer(time.Millisecond)
	time.Sleep(10 * time.Millisecond) // sleeps at least 10ms: the timer has expired
	stopped = t.Stop()
	select {
	case <-t.C:
		staleReceived = true
	default:
	}
	return stopped, staleReceived
}

// resetAfterExpiry is the same with Reset: no value from the old expiry can
// be received after Reset returns.
func resetAfterExpiry() (wasActive, staleReceived bool) {
	t := time.NewTimer(time.Millisecond)
	defer t.Stop()
	time.Sleep(10 * time.Millisecond)
	wasActive = t.Reset(time.Hour)
	select {
	case <-t.C:
		staleReceived = true
	default:
	}
	return wasActive, staleReceived
}

// timerChanLenCap reports len and cap of a timer channel. The runtime
// presents timer channels as unbuffered since Go 1.23.
func timerChanLenCap() (int, int) {
	t := time.NewTimer(time.Hour)
	defer t.Stop()
	return len(t.C), cap(t.C)
}

// timerCollected creates a one-hour timer, never stops it, drops every
// reference to it, and reports whether the garbage collector freed it.
func timerCollected() bool {
	freed := make(chan struct{})
	newDroppedTimer(freed)
	for range 100 {
		runtime.GC()
		select {
		case <-freed:
			return true
		case <-time.After(10 * time.Millisecond):
		}
	}
	return false
}

// newDroppedTimer is a separate function so that no stack slot in the
// caller can still hold the timer.
//
//go:noinline
func newDroppedTimer(freed chan struct{}) {
	t := time.NewTimer(time.Hour)
	runtime.AddCleanup(t, func(freed chan struct{}) { close(freed) }, freed)
}
