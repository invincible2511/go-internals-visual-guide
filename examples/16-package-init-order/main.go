// Command 16-package-init-order shows the order in which Go initializes
// packages, package-level variables and init functions.
package main

import (
	"fmt"

	"github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/alpha"
	"github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/gamma"
	"github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/trace"
)

// Declared first, but it depends on x and y, so it runs after both.
var total = note("main var total", x+y)

var x = note("main var x", 1)

var y = note("main var y", 2)

// Depends on w through readW, a reference the compiler follows.
var viaFunc = note("main var viaFunc", readW())

var w = note("main var w", 3)

func readW() int { return w }

func note(name string, v int) int {
	trace.Add(name)
	return v
}

func init() {
	trace.Add("main init 1")
}

func init() {
	trace.Add("main init 2")
}

func main() {
	_ = alpha.Name
	_ = gamma.Name
	for i, e := range trace.Events() {
		fmt.Printf("%2d %s\n", i+1, e)
	}
}
