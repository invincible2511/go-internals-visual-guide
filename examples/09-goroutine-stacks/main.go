// Command stacks makes goroutine stack growth and shrinking visible from
// ordinary code. It watches the address of one local variable: when the
// runtime copies a stack to a new block of memory, that address changes,
// and every pointer to the variable is updated to follow it.
//
// The addresses are read with unsafe.Pointer -> uintptr conversions, only to
// print and compare them. A uintptr is not a pointer, which is the point: the
// runtime adjusts pointers into a moved stack, but not integers.
//
// Run with -overflow to see what happens when a stack hits its limit (the
// program crashes on purpose).
package main

import (
	"flag"
	"fmt"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"unsafe"
)

func main() {
	overflowFlag := flag.Bool("overflow", false, "recurse until the stack limit is hit (crashes)")
	flag.Parse()
	if *overflowFlag {
		overflow(1 << 20)
	}

	fmt.Printf("new goroutines start with a %d-byte stack (/gc/stack/starting-size:bytes)\n", startingStackSize())

	g := growDemo(100_000)
	fmt.Printf("growth: 100000 nested calls copied the stack %d times; x moved %#x -> %#x and still holds %d\n",
		g.copies, g.first, g.last, g.x)

	before, after := shrinkDemo(100_000)
	fmt.Printf("shrink: after runtime.GC, an idle goroutine's stack moved %#x -> %#x\n", before, after)
}

// startingStackSize reads the size the runtime currently gives new
// goroutines. It is at least the minimum stack size and can grow with the
// average stack use the GC observes (Go 1.19 and later).
func startingStackSize() uint64 {
	s := []metrics.Sample{{Name: "/gc/stack/starting-size:bytes"}}
	metrics.Read(s)
	return s[0].Value.Uint64()
}

// probe lives on a goroutine stack. Deeper frames reach it only through a
// pointer, so they see wherever the runtime has moved it.
type probe struct {
	x      int
	first  uintptr // address of the probe when the goroutine started
	last   uintptr // address seen most recently
	copies int     // how many times the address changed
}

func addr(p *probe) uintptr { return uintptr(unsafe.Pointer(p)) }

// descend recurses n levels. At every level it compares the probe's current
// address (read through the pointer p, which the runtime adjusts) with the
// last one recorded (a uintptr, which the runtime does not adjust).
//
//go:noinline
func descend(p *probe, n int) {
	if a := addr(p); a != p.last {
		p.copies++
		p.last = a
	}
	if n == 0 {
		p.x = 42 // written through a pointer created before every copy
		return
	}
	descend(p, n-1)
}

// growDemo runs descend on a fresh goroutine and returns the probe.
func growDemo(depth int) probe {
	result := make(chan probe)
	go func() {
		var p probe
		p.first = addr(&p)
		p.last = p.first
		descend(&p, depth)
		result <- p
	}()
	return <-result
}

// shrinkDemo grows a goroutine's stack, lets the goroutine return to a
// shallow depth and block, runs the GC, and reports the address of a local
// variable before and after.
func shrinkDemo(depth int) (before, after uintptr) {
	addrs := make(chan uintptr)
	proceed := make(chan struct{})
	go func() {
		var p probe
		p.last = addr(&p)
		descend(&p, depth) // the stack is now large
		// Back at the top: almost all of the large stack is unused.
		addrs <- addr(&p)
		<-proceed
		addrs <- addr(&p)
	}()
	before = <-addrs
	// The GC considers shrinking each stack it scans. Two cycles make sure
	// the goroutine has finished parking on proceed when one of them scans
	// it; a stack can only be shrunk at a point where its frames are known.
	runtime.GC()
	runtime.GC()
	proceed <- struct{}{}
	after = <-addrs
	return before, after
}

// overflow lowers the per-goroutine stack limit and recurses without end.
// The runtime reports "goroutine stack exceeds ... limit" and exits with a
// fatal error. The deferred recover does not help: this is not a panic.
func overflow(limit int) {
	debug.SetMaxStack(limit)
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered (this line is never printed):", r)
		}
	}()
	fmt.Println(recurse(0))
}

func recurse(n int) int {
	return recurse(n+1) + 1
}
