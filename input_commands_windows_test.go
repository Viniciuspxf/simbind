package main

import (
	"flag"
	"slices"
	"testing"
)

func TestMixedInputTargets(t *testing.T) {
	options := flag.NewFlagSet("capture", flag.ContinueOnError)
	kind := options.String("kind", "any", "")
	flags, names := splitInputArgs(options, []string{"controller", "2", "1", "keyboard", "-kind", "digital", "2", "mouse", "mouse-axis"})
	if err := options.Parse(flags); err != nil || *kind != "digital" {
		t.Fatalf("kind = %q, parse error = %v", *kind, err)
	}
	targets, err := parseInputTargets(names, true)
	if err != nil || !slices.Equal(targets.controllers, []int{2, 1}) || !targets.console.Keyboard || !targets.console.Mouse || !targets.console.MouseAxis {
		t.Fatalf("targets = %+v, error = %v", targets, err)
	}
}
