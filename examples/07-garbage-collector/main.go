// Command gc runs the same allocation workload under different GOGC and
// memory-limit settings and reports how many GC cycles each one triggered and
// what heap goal the pacer chose.
//
// For a per-cycle log, run it with:
//
//	GODEBUG=gctrace=1 go run ./examples/07-garbage-collector
package main

import (
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
)

const (
	liveBytes  = 16 << 20  // kept reachable for the whole run
	allocBytes = 256 << 20 // total short-lived garbage
	chunk      = 32 << 10
)

var live [][]byte

// sink keeps the most recent garbage chunk reachable through a global so
// the compiler cannot prove it dead and remove or stack-allocate it.
var sink []byte

// workload keeps a fixed live heap and churns through short-lived garbage.
func workload() {
	live = live[:0]
	for range liveBytes / chunk {
		live = append(live, make([]byte, chunk))
	}
	for range allocBytes / chunk {
		sink = make([]byte, chunk)
	}
}

type result struct {
	cycles   uint64
	heapGoal uint64
}

func measure() result {
	samples := []metrics.Sample{
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/gc/heap/goal:bytes"},
	}
	runtime.GC() // start from a clean, comparable state
	metrics.Read(samples)
	before := samples[0].Value.Uint64()

	workload()

	metrics.Read(samples)
	return result{
		cycles:   samples[0].Value.Uint64() - before,
		heapGoal: samples[1].Value.Uint64(),
	}
}

// runWith applies a GOGC percentage and a memory limit for one measurement
// and restores the previous settings afterwards.
func runWith(gogc int, limit int64) result {
	oldGOGC := debug.SetGCPercent(gogc)
	oldLimit := debug.SetMemoryLimit(limit)
	defer func() {
		debug.SetGCPercent(oldGOGC)
		debug.SetMemoryLimit(oldLimit)
	}()
	return measure()
}

func main() {
	fmt.Printf("live heap ~%d MiB, %d MiB of garbage allocated per run\n\n", liveBytes>>20, allocBytes>>20)
	fmt.Printf("%-32s %8s %14s\n", "setting", "cycles", "heap goal MiB")
	for _, tc := range []struct {
		name  string
		gogc  int
		limit int64
	}{
		{"GOGC=50", 50, math.MaxInt64},
		{"GOGC=100 (default)", 100, math.MaxInt64},
		{"GOGC=400", 400, math.MaxInt64},
		{"GOGC=off, GOMEMLIMIT=64MiB", -1, 64 << 20},
	} {
		r := runWith(tc.gogc, tc.limit)
		fmt.Printf("%-32s %8d %14d\n", tc.name, r.cycles, r.heapGoal>>20)
	}
}
