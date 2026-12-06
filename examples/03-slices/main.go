// Command slices shows the slice header, how append grows capacity, and the
// aliasing bug that appears when two slices share a backing array.
package main

import (
	"fmt"
	"unsafe"
)

func main() {
	showHeader()
	showGrowth()
	showAliasing()
}

func showHeader() {
	s := make([]int, 3, 8)
	fmt.Printf("header: len=%d cap=%d, header size=%d bytes (pointer, len, cap)\n",
		len(s), cap(s), unsafe.Sizeof(s))
}

var sink []int

// showGrowth prints each capacity change while appending one element at a
// time. Exact numbers depend on element size, the allocator's size classes
// and the compiler version, so do not rely on them.
func showGrowth() {
	var s []int
	fmt.Print("growth of []int (escapes to heap):")
	for i := range 2000 {
		before := cap(s)
		s = append(s, i)
		if cap(s) != before {
			fmt.Printf(" %d", cap(s))
		}
	}
	fmt.Println()
	sink = s // forces s to the heap

	// This slice never escapes. Go 1.25 can give it a small stack buffer
	// for its first appends, so the first capacity differs.
	var local []int
	fmt.Print("growth of []int (does not escape):")
	for i := range 2000 {
		before := cap(local)
		local = append(local, i)
		if cap(local) != before {
			fmt.Printf(" %d", cap(local))
		}
	}
	fmt.Println()
}

func showAliasing() {
	base := []int{1, 2, 3, 4, 5}
	head := base[:2] // len 2, cap 5: shares base's array

	head = appendItem(head, 99)
	fmt.Println("aliasing: base after append to head:", base, "(base[2] was overwritten)")

	base = []int{1, 2, 3, 4, 5}
	safe := base[:2:2] // full slice expression: cap 2, so append must copy
	safe = appendItem(safe, 99)
	fmt.Println("aliasing: base after append to base[:2:2]:", base, "(unchanged)")
	_ = head
	_ = safe
}

func appendItem(s []int, v int) []int {
	return append(s, v)
}
