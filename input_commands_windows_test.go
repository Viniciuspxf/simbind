package main

import (
	"bytes"
	"context"
	"flag"
	"slices"
	"testing"
	"time"
)

func TestMixedInputTargets(t *testing.T) {
	options := flag.NewFlagSet("capture", flag.ContinueOnError)
	kind := options.String("kind", "any", "")
	flags, names := splitInputArgs(options, []string{"controller", "2", "1", "keyboard", "-kind", "digital", "2", "mouse", "mouse-axis"})
	if err := options.Parse(flags); err != nil || *kind != "digital" {
		t.Fatalf("kind = %q, parse error = %v", *kind, err)
	}
	targets, err := parseInputTargets(names, true)
	if err != nil || !slices.Equal(targets.controllers, []int{2, 1}) || targets.console != (consoleTargets{keyboard: true, mouse: true, axis: true}) {
		t.Fatalf("targets = %+v, error = %v", targets, err)
	}
}

func TestCapturePollsSelectedSources(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ticks := 0
	var output bytes.Buffer
	polls := []inputPoll{
		func() (string, error) { ticks++; return "", nil },
		func() (string, error) {
			if ticks == 2 {
				return "Button 7 = pressed from Controller 2 (Gamepad)", nil
			}
			return "", nil
		},
		func() (string, error) {
			if ticks == 2 {
				t.Fatal("a later source was polled after capture finished")
			}
			return "", nil
		},
	}
	if err := pollInputs(ctx, &output, polls, true); err != nil {
		t.Fatal(err)
	}
	if want := "Captured Button 7 = pressed from Controller 2 (Gamepad).\n"; output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}
