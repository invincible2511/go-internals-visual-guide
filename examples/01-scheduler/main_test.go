package main

import (
	"runtime"
	"testing"
)

// If asynchronous preemption did not exist (or is disabled with
// GODEBUG=asyncpreemptoff=1), this test would hang until the test timeout.
func TestTightLoopIsPreempted(t *testing.T) {
	elapsed := preemptTightLoop()
	t.Logf("main resumed after %v", elapsed)
}

func TestGOMAXPROCSIsRestored(t *testing.T) {
	before := runtime.GOMAXPROCS(0)
	preemptTightLoop()
	if after := runtime.GOMAXPROCS(0); after != before {
		t.Fatalf("GOMAXPROCS = %d after the demo, want %d", after, before)
	}
}
