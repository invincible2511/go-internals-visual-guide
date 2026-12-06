// Command memorymodel shows three correct ways to publish data from one
// goroutine to another. Each relies on a happens-before edge defined by the
// Go memory model. The broken version lives in racy_test.go behind the
// racedemo build tag; see the chapter for how to run it.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type config struct {
	name    string
	retries int
}

// A send on a channel happens before the corresponding receive completes.
func publishViaChannel() config {
	var cfg config
	done := make(chan struct{})
	go func() {
		cfg = config{"channel", 3}
		close(done) // the close happens before the receive below returns
	}()
	<-done
	return cfg
}

// For a Mutex, the n-th Unlock happens before the (n+1)-th Lock returns.
type guarded struct {
	mu  sync.Mutex
	cfg config
}

func publishViaMutex() config {
	var g guarded
	var wg sync.WaitGroup
	wg.Go(func() {
		g.mu.Lock()
		g.cfg = config{"mutex", 5}
		g.mu.Unlock()
	})
	wg.Wait() // Wait also synchronizes; the mutex shows the pattern for shared state
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cfg
}

// An atomic store that is observed by an atomic load creates a
// happens-before edge, so the fields written before Store are visible.
func publishViaAtomic() config {
	var p atomic.Pointer[config]
	go func() {
		c := &config{"atomic", 7}
		p.Store(c)
	}()
	for {
		if c := p.Load(); c != nil {
			return *c
		}
	}
}

// Counting with an atomic: no increments are lost.
func countAtomic(workers, perWorker int) int64 {
	var n atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				n.Add(1)
			}
		})
	}
	wg.Wait()
	return n.Load()
}

func main() {
	fmt.Println(publishViaChannel())
	fmt.Println(publishViaMutex())
	fmt.Println(publishViaAtomic())
	fmt.Println("atomic counter:", countAtomic(8, 100_000), "(want 800000)")
	fmt.Println("to see the race detector catch the broken version, run:")
	fmt.Println("  go test -race -tags racedemo ./examples/08-memory-model")
}
