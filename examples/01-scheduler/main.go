// Command scheduler shows three things the Go scheduler does that you can
// observe from ordinary code: how many Ps exist, how cheap a blocked
// goroutine is, and that a goroutine spinning in a tight loop is still
// preempted so others can run.
package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	fmt.Printf("NumCPU=%d GOMAXPROCS=%d (number of Ps)\n", runtime.NumCPU(), runtime.GOMAXPROCS(0))

	blockedGoroutineCost(10_000)

	elapsed := preemptTightLoop()
	fmt.Printf("with GOMAXPROCS=1, main got the CPU back from a spinning goroutine after %v\n", elapsed.Round(time.Millisecond))
}

// blockedGoroutineCost parks n goroutines on a channel and reports how much
// stack memory they use. Parked goroutines cost memory, not CPU or threads.
func blockedGoroutineCost(n int) {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	release := make(chan struct{})
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-release
		}()
	}
	// Give the goroutines a chance to start and park.
	for runtime.NumGoroutine() < n+1 {
		runtime.Gosched()
	}
	runtime.ReadMemStats(&after)

	perG := float64(after.StackInuse-before.StackInuse) / float64(n)
	fmt.Printf("%d parked goroutines: about %.1f KiB of stack each, %d goroutines total\n",
		n, perG/1024, runtime.NumGoroutine())

	close(release)
	wg.Wait()
}

// preemptTightLoop runs a goroutine that never calls a function, never
// allocates and never blocks, on a single P. Before Go 1.14 this could starve
// every other goroutine. Asynchronous preemption lets main run again.
func preemptTightLoop() time.Duration {
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)

	var stop atomic.Bool
	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		close(started)
		n := 0
		for !stop.Load() {
			n++
		}
		_ = n
		close(done)
	}()
	<-started

	// The spinner now owns the only P. Sleeping parks main; to wake up it
	// needs that P back, which only preemption can give it.
	start := time.Now()
	time.Sleep(time.Millisecond)
	elapsed := time.Since(start)
	stop.Store(true)
	<-done
	return elapsed
}
