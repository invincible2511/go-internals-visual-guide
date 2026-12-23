// Command 20-strings-utf8 shows string bytes, runes, invalid UTF-8 and Builder.
package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
	"unsafe"
)

// Bytes returns the bytes of s as decimal values, by indexing.
func Bytes(s string) []int {
	out := make([]int, 0, len(s))
	for i := 0; i < len(s); i++ {
		out = append(out, int(s[i]))
	}
	return out
}

// Runes returns the code points of s, by ranging. Invalid bytes become U+FFFD.
func Runes(s string) []rune {
	var out []rune
	for _, r := range s {
		out = append(out, r)
	}
	return out
}

// Join concatenates parts with a pre-sized strings.Builder.
func Join(parts []string) string {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	var b strings.Builder
	b.Grow(n)
	for _, p := range parts {
		b.WriteString(p)
	}
	return b.String()
}

// SameData reports whether a and b point at the same first byte.
func SameData(a, b string) bool {
	return unsafe.StringData(a) == unsafe.StringData(b)
}

func main() {
	s := "hé世"
	fmt.Println(len(s), utf8.RuneCountInString(s))
	fmt.Println(Bytes(s))
	fmt.Println(Runes(s))
	fmt.Println(Runes("a\xffb"))
	sub := s[1:3]
	fmt.Println(sub, SameData(s[1:], sub))
	fmt.Println(Join([]string{"go", "-", "str"}))
}
