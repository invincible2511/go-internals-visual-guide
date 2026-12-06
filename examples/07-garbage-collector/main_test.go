package main

import (
	"math"
	"runtime"
	"testing"
	"weak"
)

// A lower GOGC lets the heap grow less past the live set before the next
// cycle, so the same workload needs more cycles.
func TestLowerGOGCMeansMoreCycles(t *testing.T) {
	low := runWith(25, math.MaxInt64)
	high := runWith(400, math.MaxInt64)
	t.Logf("GOGC=25: %d cycles, goal %d MiB; GOGC=400: %d cycles, goal %d MiB",
		low.cycles, low.heapGoal>>20, high.cycles, high.heapGoal>>20)
	if low.cycles <= high.cycles {
		t.Fatalf("expected more cycles with GOGC=25 (%d) than with GOGC=400 (%d)", low.cycles, high.cycles)
	}
	if low.heapGoal >= high.heapGoal {
		t.Fatalf("expected a smaller heap goal with GOGC=25")
	}
}

// With GOGC=off the only trigger left is the memory limit.
func TestMemoryLimitStillTriggersGCWhenGOGCIsOff(t *testing.T) {
	r := runWith(-1, 64<<20)
	if r.cycles == 0 {
		t.Fatal("expected the memory limit to trigger at least one cycle")
	}
}

// An object reachable only through a weak pointer is collected; the weak
// pointer then returns nil. (package weak was added in Go 1.24.)
func TestUnreachableObjectIsCollected(t *testing.T) {
	obj := new([1 << 10]byte)
	wp := weak.Make(obj)
	if wp.Value() == nil {
		t.Fatal("object should still be alive")
	}
	runtime.KeepAlive(obj)
	obj = nil
	runtime.GC()
	if wp.Value() != nil {
		t.Fatal("object should have been collected")
	}
}
