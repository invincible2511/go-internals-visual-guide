// Command 18-unsafe-zero-copy shows struct layout and zero-copy conversions.
package main

import (
	"fmt"
	"unsafe"
)

// Padded wastes space: the int64 forces 8 byte alignment.
type Padded struct {
	A bool
	B int64
	C bool
}

// Packed orders fields from largest to smallest alignment.
type Packed struct {
	B int64
	A bool
	C bool
}

// StringToBytes returns a slice sharing the string's memory. The caller must
// not modify the result.
func StringToBytes(s string) []byte {
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

// BytesToString returns a string sharing the slice's memory. The caller must
// not modify b afterwards.
func BytesToString(b []byte) string {
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func main() {
	fmt.Println("Padded size:", unsafe.Sizeof(Padded{}))
	fmt.Println("Packed size:", unsafe.Sizeof(Packed{}))

	b := []byte("hello")
	s := BytesToString(b)
	fmt.Println("string shares bytes:", unsafe.StringData(s) == unsafe.SliceData(b))
}
