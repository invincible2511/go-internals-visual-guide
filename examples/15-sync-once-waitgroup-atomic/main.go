// Command 15-sync-once-waitgroup-atomic shows sync.Once running a function
// once, a WaitGroup joining goroutines, and atomic counters and pointers.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type config struct{ name string }

// initOnce runs load exactly once across n goroutines and returns how many
// times it ran.
func initOnce(n int) int32 {
	var once sync.Once
	var runs atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			once.Do(func() { runs.Add(1) })
		}()
	}
	wg.Wait()
	return runs.Load()
}

// countTo adds 1 from n goroutines to an atomic counter.
func countTo(n int) int64 {
	var c atomic.Int64
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			c.Add(1)
		}()
	}
	wg.Wait()
	return c.Load()
}

func main() {
	fmt.Println("Once ran:", initOnce(8))
	fmt.Println("counter:", countTo(100))

	var p atomic.Pointer[config]
	fmt.Println("pointer before store is nil:", p.Load() == nil)
	p.Store(&config{name: "v1"})
	old := p.Swap(&config{name: "v2"})
	fmt.Println("swapped out:", old.name, "now:", p.Load().name)

	var flag atomic.Bool
	fmt.Println("first CAS:", flag.CompareAndSwap(false, true))
	fmt.Println("second CAS:", flag.CompareAndSwap(false, true))
}
