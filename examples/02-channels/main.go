// Command channels walks through the observable rules of Go channels:
// unbuffered handoff, buffer capacity, close semantics and select.
package main

import (
	"fmt"
	"time"
)

func main() {
	unbufferedHandoff()
	bufferedCapacity()
	closeSemantics()
	nilChannelDisablesCase()
}

// An unbuffered send completes only when a receiver takes the value.
func unbufferedHandoff() {
	ch := make(chan string)
	go func() {
		time.Sleep(50 * time.Millisecond)
		fmt.Println("receiver: ready, receiving")
		fmt.Println("receiver: got", <-ch)
	}()
	start := time.Now()
	ch <- "hello"
	fmt.Printf("sender: send returned after ~%v (it waited for the receiver)\n",
		time.Since(start).Round(10*time.Millisecond))
	time.Sleep(10 * time.Millisecond) // let the receiver print before moving on
}

// A buffered send completes immediately while there is room in the buffer.
func bufferedCapacity() {
	ch := make(chan int, 3)
	for i := range 3 {
		ch <- i
		fmt.Printf("buffered: sent %d without a receiver, len=%d cap=%d\n", i, len(ch), cap(ch))
	}
	select {
	case ch <- 99:
		fmt.Println("buffered: unexpected room")
	default:
		fmt.Println("buffered: fourth send would block, buffer is full")
	}
}

// After close, receivers drain what is buffered, then get zero values.
func closeSemantics() {
	ch := make(chan int, 2)
	ch <- 1
	ch <- 2
	close(ch)
	for range 3 {
		v, ok := <-ch
		fmt.Printf("closed: v=%d ok=%v\n", v, ok)
	}
}

// A nil channel is never ready, so setting a channel variable to nil
// switches its select case off.
func nilChannelDisablesCase() {
	a := make(chan int)
	b := make(chan int)
	go func() {
		for i := range 2 {
			a <- i
		}
		close(a)
	}()
	go func() {
		for i := range 2 {
			b <- i * 10
		}
		close(b)
	}()

	for a != nil || b != nil {
		select {
		case v, ok := <-a:
			if !ok {
				a = nil
				fmt.Println("select: a closed, disabling its case")
				continue
			}
			fmt.Println("select: from a", v)
		case v, ok := <-b:
			if !ok {
				b = nil
				fmt.Println("select: b closed, disabling its case")
				continue
			}
			fmt.Println("select: from b", v)
		}
	}
}
