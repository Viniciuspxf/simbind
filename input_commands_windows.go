package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type inputTargets struct {
	controllers []int
	console     consoleTargets
}

type inputPoll func() (string, error)

func runInputCommand(ctx context.Context, out io.Writer, command string, args []string) error {
	capture := command == "capture"
	options := flag.NewFlagSet(command, flag.ContinueOnError)
	options.SetOutput(io.Discard)
	threshold := options.Float64("axis-threshold", defaultAxisThreshold, "controller threshold as a percentage of full axis travel")
	kind := "any"
	if capture {
		options.StringVar(&kind, "kind", "any", "type of game controller input to capture")
	}
	flags, names := splitInputArgs(options, args)
	if err := options.Parse(flags); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintf(out, usage, defaultAxisThreshold)
			return nil
		}
		return fmt.Errorf("invalid %s option (%w)", command, err)
	}
	if *threshold < 0 || *threshold > 100 || math.IsNaN(*threshold) {
		return fmt.Errorf("the axis threshold must be between 0 and 100%%")
	}
	if kind != "any" && kind != "axis" && kind != "digital" {
		return fmt.Errorf("the capture kind must be any, axis, or digital")
	}
	targets, err := parseInputTargets(names, capture)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return withControllers(ctx, targets.controllers, func(sessions []controllerSession) error {
		run := func(input syscall.Handle) error {
			return pollSelectedInputs(ctx, out, sessions, targets.console, input, capture, kind, *threshold, cancel)
		}
		if targets.console.any() {
			return withConsoleInput(targets.console.useMouse(), run)
		}
		return run(0)
	})
}

func splitInputArgs(options *flag.FlagSet, args []string) (flags, targets []string) {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return flags, append(targets, args[index+1:]...)
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			targets = append(targets, arg)
			continue
		}
		flags = append(flags, arg)
		name, _, inline := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if !inline && options.Lookup(name) != nil && index+1 < len(args) {
			index++
			flags = append(flags, args[index])
		}
	}
	return flags, targets
}

func parseInputTargets(names []string, capture bool) (inputTargets, error) {
	var targets inputTargets
	wantController := len(names) == 0 && !capture
	for _, name := range names {
		switch captureMode(name) {
		case "controller":
			wantController = true
		case captureKeyboard:
			targets.console.keyboard = true
		case captureMouse:
			targets.console.mouse = true
		case captureMouseAxis:
			targets.console.axis = true
		default:
			number, err := strconv.Atoi(name)
			if err != nil || number < 1 {
				return inputTargets{}, fmt.Errorf("invalid input target %q. Use a positive controller number, keyboard, mouse, or mouse-axis", name)
			}
			if !slices.Contains(targets.controllers, number) {
				targets.controllers = append(targets.controllers, number)
			}
		}
	}
	if wantController && len(targets.controllers) == 0 {
		targets.controllers = []int{0}
	}
	if len(targets.controllers) == 0 && !targets.console.any() {
		return inputTargets{}, fmt.Errorf("select at least one input target. Run simbind capture --help")
	}
	return targets, nil
}

func pollSelectedInputs(ctx context.Context, out io.Writer, sessions []controllerSession, console consoleTargets, input syscall.Handle, capture bool, kind string, threshold float64, cancel func()) error {
	var names []string
	for _, session := range sessions {
		names = append(names, session.label())
	}
	if console.keyboard {
		names = append(names, "keyboard")
	}
	if console.mouse {
		names = append(names, "mouse")
	} else if console.axis {
		names = append(names, "mouse axes")
	}
	prefix := len(names) > 1
	sources := strings.Join(names, ", ")
	if !capture {
		fmt.Fprintf(out, "Monitoring %s. Press Ctrl+C to stop.\n", sources)
		if len(sessions) != 0 && threshold > 0 {
			fmt.Fprintf(out, "Axis threshold is %g%% of full travel.\n", threshold)
		}
	}

	polls := make([]inputPoll, 0, len(sessions)+1)
	if console.any() {
		polls = append(polls, prepareConsolePoll(out, input, console, capture, prefix, cancel))
	}
	for _, session := range sessions {
		if capture {
			if poll := prepareControllerCapture(out, session, kind, threshold); poll != nil {
				polls = append(polls, poll)
			}
		} else {
			polls = append(polls, prepareControllerWatch(out, session, sourcePrefix(session.label(), prefix), threshold))
		}
	}
	if len(polls) == 0 {
		return fmt.Errorf("none of the selected controllers have an input available for %s capture", kind)
	}
	if capture {
		fmt.Fprintf(out, "Waiting for input from %s. Ctrl+C cancels.\n", sources)
	}
	return pollInputs(ctx, out, polls, capture)
}

func sourcePrefix(label string, enabled bool) string {
	if enabled {
		return label + " / "
	}
	return ""
}

func pollInputs(ctx context.Context, out io.Writer, polls []inputPoll, capture bool) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			continue
		case <-ticker.C:
		}
		for _, poll := range polls {
			if ctx.Err() != nil {
				break
			}
			result, err := poll()
			if err != nil {
				return err
			}
			if result != "" {
				fmt.Fprintf(out, "Captured %s.\n", result)
				return nil
			}
		}
	}
	if capture {
		fmt.Fprintln(out, "Capture canceled.")
	}
	return nil
}
