package main

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// Sleeping goroutines are parked on timers. If each one held an OS thread,
// creating them would create thousands of threads.
func TestSleepingGoroutinesDoNotHoldThreads(t *testing.T) {
	// The race detector allows at most 8128 live goroutines, so this stays
	// below that.
	const n, d = 5000, 50 * time.Millisecond
	r := sleepers(n, d)
	t.Logf("%d sleepers, overlapped: %v, shortest sleep %v, threads created: %d", n, r.overlapped, r.shortest, r.threads)
	if r.shortest < d {
		t.Errorf("a goroutine slept %v, want at least %v", r.shortest, d)
	}
	if r.threads >= n/10 {
		t.Errorf("%d threads created for %d sleeping goroutines, want far fewer", r.threads, n)
	}
}

// Goroutines blocked reading idle sockets are parked in the network poller.
// A write to one connection makes the poller wake exactly that reader.
func TestBlockedReadersAreParkedInTheNetpoller(t *testing.T) {
	const n = 1000
	r, err := pollers(n)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d readers in IO wait, threads created: %d", r.parked, r.threads)
	if r.parked != n {
		t.Errorf("%d readers in IO wait, want %d", r.parked, n)
	}
	if r.threads >= n/4 {
		t.Errorf("%d threads created for %d blocked readers, want far fewer", r.threads, n)
	}
	if r.woke != r.wrote {
		t.Errorf("write to connection %d woke reader %d", r.wrote, r.woke)
	}
	if r.still != n-1 {
		t.Errorf("%d readers still parked after one write, want %d", r.still, n-1)
	}
}

// A read deadline is a runtime timer. When it fires, it unparks the reader,
// and Read reports a timeout.
func TestReadDeadlineUnparksTheReader(t *testing.T) {
	_, err := readWithDeadline(20 * time.Millisecond)
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("err = %v, want os.ErrDeadlineExceeded", err)
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Errorf("err = %v, want a net.Error with Timeout() true", err)
	}
}

// The tests below rely on Go 1.23 timer semantics, which apply because
// go.mod says go 1.25.0. With GODEBUG=asynctimerchan=1 they fail.

func TestStopAfterExpiryDiscardsTheValue(t *testing.T) {
	stopped, stale := stopAfterExpiry()
	if !stopped {
		t.Error("Stop returned false for an expired timer whose value was never received")
	}
	if stale {
		t.Error("received a value from t.C after Stop returned")
	}
}

func TestResetAfterExpiryDiscardsTheValue(t *testing.T) {
	active, stale := resetAfterExpiry()
	if !active {
		t.Error("Reset returned false for an expired timer whose value was never received")
	}
	if stale {
		t.Error("received a value from the old expiry after Reset returned")
	}
}

func TestTimerChannelLooksUnbuffered(t *testing.T) {
	if l, c := timerChanLenCap(); l != 0 || c != 0 {
		t.Errorf("len, cap = %d, %d; want 0, 0", l, c)
	}
}

func TestUnstoppedTimerIsGarbageCollected(t *testing.T) {
	if !timerCollected() {
		t.Error("an unreferenced one-hour timer was not collected after 100 GC cycles")
	}
}
