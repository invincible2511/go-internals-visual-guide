package main

import "testing"

// These tests are meant to be run with -race as well. They pass because
// every shared access is ordered by a happens-before edge.

func TestPublishViaChannel(t *testing.T) {
	if got := publishViaChannel(); got.name != "channel" || got.retries != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestPublishViaMutex(t *testing.T) {
	if got := publishViaMutex(); got.name != "mutex" || got.retries != 5 {
		t.Fatalf("got %+v", got)
	}
}

func TestPublishViaAtomic(t *testing.T) {
	if got := publishViaAtomic(); got.name != "atomic" || got.retries != 7 {
		t.Fatalf("got %+v", got)
	}
}

func TestAtomicCounterLosesNothing(t *testing.T) {
	if got := countAtomic(8, 10_000); got != 80_000 {
		t.Fatalf("count = %d, want 80000", got)
	}
}
