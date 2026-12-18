// Command 17-profiling shows what each Go profile records.
package main

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
)

// Sink keeps allocations reachable so the compiler cannot remove them.
var Sink [][]byte

// AllocSite is the allocation site the heap profile should report.
//
//go:noinline
func AllocSite(n int) {
	for range n {
		Sink = append(Sink, make([]byte, 1024))
	}
}

// heapHas reports whether the heap profile has a record whose stack
// mentions the function name fn.
func heapHas(fn string) bool {
	runtime.GC() // publish allocations into the profile
	n, _ := runtime.MemProfile(nil, true)
	recs := make([]runtime.MemProfileRecord, n+50)
	n, ok := runtime.MemProfile(recs, true)
	if !ok {
		return false
	}
	for _, r := range recs[:n] {
		frames := runtime.CallersFrames(r.Stack())
		for {
			f, more := frames.Next()
			if strings.Contains(f.Function, fn) {
				return true
			}
			if !more {
				break
			}
		}
	}
	return false
}

// GoroutineProfileText returns the debug=2 text form of the goroutine profile.
func GoroutineProfileText() string {
	var b bytes.Buffer
	pprof.Lookup("goroutine").WriteTo(&b, 2)
	return b.String()
}

func main() {
	old := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	AllocSite(100)
	fmt.Println("heap profile has AllocSite:", heapHas("AllocSite"))
	runtime.MemProfileRate = old

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 3 {
		wg.Add(1)
		go func() { defer wg.Done(); <-stop }()
	}
	fmt.Println("goroutine profile lists parked goroutines:", strings.Contains(GoroutineProfileText(), "goroutine "))
	close(stop)
	wg.Wait()
}
