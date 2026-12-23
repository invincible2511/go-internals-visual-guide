package main

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

const sample = "hé世"

func TestLenIsBytes(t *testing.T) {
	if len(sample) != 6 || utf8.RuneCountInString(sample) != 3 {
		t.Fatalf("len=%d runes=%d", len(sample), utf8.RuneCountInString(sample))
	}
	want := []int{104, 195, 169, 228, 184, 150}
	if got := Bytes(sample); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestRangeDecodesRunes(t *testing.T) {
	want := []rune{'h', 0xe9, 0x4e16}
	if got := Runes(sample); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	for i, r := range sample {
		if i == 3 && r != 0x4e16 {
			t.Fatalf("index 3 should start the third rune, got %U", r)
		}
	}
}

func TestInvalidBecomesReplacement(t *testing.T) {
	got := Runes("a\xffb")
	want := []rune{'a', utf8.RuneError, 'b'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	r, size := utf8.DecodeRuneInString("\xff")
	if r != utf8.RuneError || size != 1 {
		t.Fatalf("got %U size %d", r, size)
	}
	if utf8.ValidString("a\xffb") {
		t.Fatal("must be invalid")
	}
	if string([]rune("a\xffb")) != "a�b" {
		t.Fatal("rune conversion must replace invalid bytes")
	}
}

func TestSubstringShares(t *testing.T) {
	if !SameData(sample[1:], sample[1:3]) {
		t.Fatal("substrings must share the same data")
	}
}

func TestByteConversionCopies(t *testing.T) {
	s := strings.Repeat("x", 8)
	b := []byte(s)
	b[0] = 'y'
	if s[0] != 'x' {
		t.Fatal("string must be unchanged")
	}
	if string(b)[0] != 'y' {
		t.Fatal("copy must carry the change")
	}
}

func TestBuilder(t *testing.T) {
	if got := Join([]string{"go", "-", "str"}); got != "go-str" {
		t.Fatalf("got %q", got)
	}
}

func TestBuilderCopyPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("writing to a copied non-zero Builder must panic")
		}
	}()
	var a strings.Builder
	a.WriteString("x")
	b := a
	b.WriteString("y")
}
