// Command maps shows behaviour of Go maps that follows from how they are
// built: randomized iteration order, reference-like sharing, nil maps, and
// what a size hint buys you.
package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func main() {
	m := map[string]int{"a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6}

	for i := range 3 {
		fmt.Printf("iteration %d: %s\n", i+1, keysInRangeOrder(m))
	}
	fmt.Println("sorted keys:", slices.Sorted(maps.Keys(m)))

	// A map value is a pointer to the runtime's map structure, so a callee
	// sees and changes the same entries.
	addKey(m, "z")
	fmt.Println("after addKey, len =", len(m))

	var nilMap map[string]int
	fmt.Println("read from nil map:", nilMap["missing"], "len:", len(nilMap))
	fmt.Println("writing to a nil map panics; see TestWriteToNilMapPanics")
}

func keysInRangeOrder(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return strings.Join(keys, " ")
}

func addKey(m map[string]int, k string) { m[k] = 0 }
