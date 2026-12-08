// Command deferpanic shows the rules of defer, panic and recover, and the
// three ways the compiler implements a defer statement. Build it with
// -gcflags=-d=defer to see which way each defer statement got:
//
//	go build -gcflags=-d=defer ./examples/10-defer-panic-recover
//
// Run with -crash=repanic, -crash=goroutine, -crash=fatal or -crash=exit to
// see four ways a program ends even though a deferred function calls
// recover or has work to do (the program stops on purpose).
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"sync"
)

func main() {
	crash := flag.String("crash", "", "stop the program on purpose: repanic, goroutine, fatal or exit")
	flag.Parse()
	if *crash != "" {
		crashDemo(*crash)
		fmt.Fprintln(os.Stderr, "unknown -crash value:", *crash)
		os.Exit(1)
	}

	fmt.Println("defers run last in, first out:", deferOrder(3))
	fmt.Println("nine defer statements, same order:", nineDefers())
	seen, final := argsEvaluatedEarly()
	fmt.Printf("deferred call saw x = %d; x was %d at return\n", seen, final)
	fmt.Println("a deferred closure changed the named result: double(21) =", double(21))

	_, err := safeIndex([]int{1, 2, 3}, 5)
	fmt.Println("recover turned a run-time panic into an error:", err)
	fmt.Println("recover through a helper, the panic carried on:", tryRecover(helperRecovers))
	fmt.Println("defer recover(), the panic carried on:", tryRecover(deferRecover))
	fmt.Println("a panic in a deferred call replaces the first, recover sees:", nestedPanic())
	fmt.Printf("panic(nil) is recovered as %T\n", tryRecover(func() { panic(nil) }))

	ran, recovered, continued := goexitDemo()
	fmt.Printf("runtime.Goexit: deferred call ran = %v, recover returned %v, code after Goexit ran = %v\n",
		ran, recovered, continued)
}

// deferOrder defers a call on every loop iteration. A defer statement in a
// loop can run any number of times, so each one gets a defer record
// allocated at run time and linked into the goroutine's defer chain.
func deferOrder(n int) (order []int) {
	for i := range n {
		defer func() { order = append(order, i) }()
	}
	return nil
}

// nineDefers has one more defer statement than open-coded defers support
// (8), so each defer gets a defer record in this function's stack frame.
// The return statement sets order to nil first; the deferred calls run after.
func nineDefers() (order []int) {
	push := func(n int) { order = append(order, n) }
	defer push(1)
	defer push(2)
	defer push(3)
	defer push(4)
	defer push(5)
	defer push(6)
	defer push(7)
	defer push(8)
	defer push(9)
	return nil
}

// argsEvaluatedEarly shows that a deferred call's arguments are evaluated
// when the defer statement runs, not when the deferred call runs.
func argsEvaluatedEarly() (seen, final int) {
	x := 1
	defer func(v int) { seen = v }(x)
	x = 2
	return 0, x
}

// double returns 2*n by changing its named result after return has set it.
func double(n int) (result int) {
	defer func() { result *= 2 }()
	return n
}

// safeIndex turns an index-out-of-range panic into an error. It recovers
// only run-time errors and lets any other panic carry on.
func safeIndex(s []int, i int) (v int, err error) {
	defer func() {
		if r := recover(); r != nil {
			re, ok := r.(runtime.Error)
			if !ok {
				panic(r) // not ours to handle
			}
			err = fmt.Errorf("safeIndex: %w", re)
		}
	}()
	return s[i], nil
}

// tryRecover calls f and returns the value a deferred recover saw, or nil
// if f did not panic.
func tryRecover(f func()) (r any) {
	defer func() { r = recover() }()
	f()
	return nil
}

func recoverInHelper() any { return recover() }

// helperRecovers calls recover from a function that the deferred function
// calls. recover is not called directly by the deferred function, so it
// returns nil and the panic carries on to the caller.
func helperRecovers() {
	defer func() { recoverInHelper() }()
	panic("helper did not stop me")
}

// deferRecover defers recover itself. recover is then the deferred function
// rather than being called by one, so it returns nil and the panic carries
// on to the caller.
func deferRecover() {
	defer recover()
	panic("defer recover() did not stop me")
}

// nestedPanic panics, and a deferred call panics again while the first
// panic runs it. The recover in the remaining deferred call sees the newer
// value, and stops both panics.
func nestedPanic() (r any) {
	defer func() { r = recover() }()
	defer func() { panic("second") }()
	panic("first")
}

// goexitDemo ends a goroutine with runtime.Goexit. Deferred calls run, but
// Goexit is not a panic, so recover returns nil and cannot stop it.
func goexitDemo() (deferRan bool, recovered any, continued bool) {
	done := make(chan struct{})
	go func() {
		defer close(done) // deferred first, so it runs last
		defer func() {
			deferRan = true
			recovered = recover()
		}()
		runtime.Goexit()
		continued = true
	}()
	<-done
	return deferRan, recovered, continued
}

var (
	mu      sync.Mutex
	counter int
)

func incDirect() {
	mu.Lock()
	counter++
	mu.Unlock()
}

// incDeferred gets an open-coded defer: no defer record, just a bit set in
// the frame and a direct call to mu.Unlock at the return.
func incDeferred() {
	mu.Lock()
	defer mu.Unlock()
	counter++
}

// incDeferredInLoop does the same work, but its defer statement sits in a
// loop (of one iteration), so the compiler cannot open-code it.
func incDeferredInLoop() {
	for range 1 {
		mu.Lock()
		defer mu.Unlock()
	}
	counter++
}

// crashDemo ends the process in one of four ways. In each, a deferred
// function that would print "never printed" does not get to do its job.
func crashDemo(mode string) {
	switch mode {
	case "repanic":
		repanic()
	case "goroutine":
		panicInGoroutine()
	case "fatal":
		unlockUnlocked()
	case "exit":
		exitWithDefer()
	}
}

// repanic recovers a panic, does some cleanup and panics again with the
// same value. Since Go 1.25 the crash report prints the value once, marked
// [recovered, repanicked].
func repanic() {
	defer func() {
		r := recover()
		fmt.Fprintln(os.Stderr, "cleaning up after:", r)
		panic(r)
	}()
	panic("boom")
}

// panicInGoroutine has a deferred recover, but the panic happens on another
// goroutine. recover only sees panics of its own goroutine, and an
// unrecovered panic on any goroutine ends the whole program.
func panicInGoroutine() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered (never printed):", r)
		}
	}()
	done := make(chan struct{})
	go func() {
		work()
		close(done)
	}()
	<-done
}

func work() { panic("worker failed") }

// unlockUnlocked triggers a fatal error, not a panic. Deferred calls do not
// run and recover never sees it.
func unlockUnlocked() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered (never printed):", r)
		}
	}()
	var m sync.Mutex
	m.Unlock()
}

// exitWithDefer calls os.Exit, which ends the process at once. Deferred
// calls do not run; log.Fatal behaves the same because it calls os.Exit.
func exitWithDefer() {
	defer fmt.Println("deferred (never printed)")
	os.Exit(3)
}
