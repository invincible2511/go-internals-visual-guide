// Command escape contains small functions whose allocation decisions you can
// inspect with:
//
//	go build -gcflags=-m ./examples/06-escape-analysis
//
// The functions are marked //go:noinline so that each decision is made inside
// the function itself. Without that, inlining often lets the caller keep the
// value on its stack, which is good for performance but hides the lesson.
package main

import "fmt"

type point struct{ X, Y int }

// Returned by value: the result is copied to the caller, nothing escapes.
//
//go:noinline
func newPointValue(x, y int) point {
	return point{x, y}
}

// Returning the address of a local: p must outlive the call, so it moves
// to the heap.
//
//go:noinline
func newPointPtr(x, y int) *point {
	p := point{x, y}
	return &p
}

// A pointer that is only used inside the function does not escape.
//
//go:noinline
func sumViaPointer(x, y int) int {
	p := &point{x, y}
	return p.X + p.Y
}

// Constant size known at compile time and the slice does not escape:
// the backing array can live on the stack.
//
//go:noinline
func sumFixed() int {
	buf := make([]int, 64)
	for i := range buf {
		buf[i] = i
	}
	return buf[63]
}

// Size only known at run time. The slice does not escape, but the compiler
// cannot reserve an unknown amount of stack. Go 1.25 reserves a 32-byte stack
// buffer and uses it when n is small enough; otherwise the array is
// allocated on the heap.
//
//go:noinline
func sumDynamic(n int) int {
	buf := make([]int, n)
	for i := range buf {
		buf[i] = i
	}
	return buf[n-1]
}

// Storing a pointer in a package-level variable makes it reachable after
// the call returns.
var global *point

//go:noinline
func storeGlobal(x, y int) {
	global = &point{x, y}
}

// A closure that outlives its function captures variables by reference,
// so the captured counter moves to the heap.
//
//go:noinline
func makeCounter() func() int {
	n := 0
	return func() int { n++; return n }
}

func main() {
	v := newPointValue(1, 2)
	p := newPointPtr(3, 4)
	c := makeCounter()
	c()
	storeGlobal(5, 6)
	fmt.Println(v, *p, sumViaPointer(1, 2), sumFixed(), sumDynamic(1000), c(), *global)
}
