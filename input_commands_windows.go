package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/Viniciuspxf/simbind/internal/input"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

type inputTargets struct {
	controllers []int
	console     input.Options
}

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
	optionsForInput := targets.console
	optionsForInput.Controllers = targets.controllers
	optionsForInput.AxisThreshold = *threshold
	optionsForInput.Kind = kind
	prefix := false
	optionsForInput.OnNotice = func(message string) { fmt.Fprintln(out, message) }
	optionsForInput.OnReady = func(sources []input.Device) {
		names := make([]string, 0, len(sources))
		for _, source := range sources {
			names = append(names, source.Label())
		}
		prefix = len(names) > 1
		if capture {
			fmt.Fprintf(out, "Waiting for input from %s. Ctrl+C cancels.\n", strings.Join(names, ", "))
		} else {
			fmt.Fprintf(out, "Monitoring %s. Press Ctrl+C to stop.\n", strings.Join(names, ", "))
			if len(targets.controllers) > 0 && *threshold > 0 {
				fmt.Fprintf(out, "Axis threshold is %g%% of full travel.\n", *threshold)
			}
		}
	}
	if capture {
		event, err := input.Capture(ctx, optionsForInput)
		if err != nil {
			return err
		}
		if event.Kind == input.Unknown {
			fmt.Fprintln(out, "Capture canceled.")
			return nil
		}
		description := event.Label()
		if event.Device.Number != 0 {
			description += " = " + event.DisplayValue()
		}
		fmt.Fprintf(out, "Captured %s from %s.\n", description, sourceName(event))
		return nil
	}
	return input.Watch(ctx, optionsForInput, func(event input.Event) {
		label := event.Label()
		if prefix {
			label = event.Device.Label() + " / " + label
		}
		if event.Kind == input.MouseWheel {
			fmt.Fprintln(out, label)
			return
		}
		fmt.Fprintf(out, "%s = %s\n", label, event.DisplayValue())
	})
}

func sourceName(event input.Event) string {
	if event.Device.Number != 0 {
		return event.Device.Label()
	}
	return strings.ToLower(event.Device.Name)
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
		switch name {
		case "controller":
			wantController = true
		case "keyboard":
			targets.console.Keyboard = true
		case "mouse":
			targets.console.Mouse = true
		case "mouse-axis":
			targets.console.MouseAxis = true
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
	if len(targets.controllers) == 0 && !targets.console.Keyboard && !targets.console.Mouse && !targets.console.MouseAxis {
		return inputTargets{}, fmt.Errorf("select at least one input target. Run simbind capture --help")
	}
	return targets, nil
}
