// Command 14-context shows how a context tree propagates cancellation:
// parent to child, Cause, AfterFunc, and an already expired deadline.
package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var errShutdown = errors.New("shutdown requested")

func main() {
	root, cancelRoot := context.WithCancelCause(context.Background())
	child, cancelChild := context.WithCancel(root)
	defer cancelChild()
	grandchild, cancelGrand := context.WithCancel(child)
	defer cancelGrand()

	fmt.Println("before cancel, child err:", child.Err())

	ran := make(chan struct{})
	stop := context.AfterFunc(grandchild, func() { close(ran) })
	_ = stop

	cancelRoot(errShutdown)
	<-grandchild.Done()
	<-ran

	fmt.Println("grandchild err:", grandchild.Err())
	fmt.Println("grandchild cause:", context.Cause(grandchild))
	fmt.Println("AfterFunc ran: true")

	late, cancelLate := context.WithCancel(root)
	defer cancelLate()
	fmt.Println("child of cancelled parent err:", late.Err())

	expired, cancelExp := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExp()
	fmt.Println("past deadline err:", expired.Err())
}
