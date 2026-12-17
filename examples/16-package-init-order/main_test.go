package main

import (
	"slices"
	"testing"

	"github.com/invincible2511/go-internals-visual-guide/examples/16-package-init-order/trace"
)

func TestInitializationOrder(t *testing.T) {
	want := []string{
		"beta var",
		"beta init",
		"alpha var (after beta var)",
		"alpha init",
		"gamma var",
		"gamma init",
		"main var x",
		"main var y",
		"main var total",
		"main var w",
		"main var viaFunc",
		"main init 1",
		"main init 2",
	}
	if got := trace.Events(); !slices.Equal(got, want) {
		t.Fatalf("order mismatch\n got: %q\nwant: %q", got, want)
	}
}

func TestVariablesSeeTheirDependencies(t *testing.T) {
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if viaFunc != 3 {
		t.Fatalf("viaFunc = %d, want 3", viaFunc)
	}
}
