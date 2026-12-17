// Package trace records the order in which initialization steps run.
package trace

var events []string

// Add records s and returns it, so it can be used in a variable initializer.
func Add(s string) string {
	events = append(events, s)
	return s
}

// Events returns a copy of the recorded steps.
func Events() []string {
	return append([]string(nil), events...)
}
