// Package alpha imports beta, so beta must initialize first even though
// "alpha" sorts before "beta".
package alpha

import (
	"github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/beta"
	"github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/trace"
)

// Name is set by a package-level variable initializer.
var Name = trace.Add("alpha var (after " + beta.Name + ")")

func init() {
	trace.Add("alpha init")
}
