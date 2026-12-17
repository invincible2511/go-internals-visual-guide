// Package gamma records its initialization steps.
package gamma

import "github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/trace"

// Name is set by a package-level variable initializer.
var Name = trace.Add("gamma var")

func init() {
	trace.Add("gamma init")
}
