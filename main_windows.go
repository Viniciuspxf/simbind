package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"runtime"
	"time"
)

const defaultAxisThreshold = 10.0

const usage = `Usage:
  simbind list
  simbind watch [-axis-threshold PCT] [targets...]
  simbind capture [-kind any|axis|digital] [-axis-threshold PCT] targets...

Targets: controller N [N ...], keyboard, mouse, and mouse-axis.
Examples: simbind watch controller 1 2
          simbind capture controller 1 keyboard mouse

Controller numbers come from simbind list. The controller keyword is optional before numbers.
You can omit the number when only one game controller is connected.
The default controller axis threshold is %g%% of full travel. Use 0 to disable filtering.
Press Ctrl+C to stop.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, args []string) error {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "-h" || args[0] == "--help")) {
		fmt.Fprintf(out, usage, defaultAxisThreshold)
		return nil
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return fmt.Errorf("simbind list takes no arguments")
		}
		return listInputs(out)
	case "watch", "capture":
		return runInputCommand(ctx, out, args[0], args[1:])
	default:
		return fmt.Errorf("unknown command %q. Run simbind --help for usage", args[0])
	}
}

func withDirectInput(use func(*directInput, []controller) error) error {
	// The DirectInput cooperative window and all acquired devices share this OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	input, err := openDirectInput()
	if err != nil {
		return err
	}
	defer input.close()
	controllers, err := input.controllers()
	if err != nil {
		return err
	}
	return use(input, controllers)
}

func listInputs(out io.Writer) error {
	return withDirectInput(func(_ *directInput, controllers []controller) error {
		fmt.Fprintln(out, "Game controllers")
		if len(controllers) == 0 {
			fmt.Fprintln(out, "DirectInput found no game controllers.")
		}
		for index, controller := range controllers {
			fmt.Fprintf(out, "%d  %s\n", index+1, controller.name)
		}
		devices, err := listDesktopDevices()
		if err != nil {
			return err
		}
		devices.print(out)
		return nil
	})
}

type controllerSession struct {
	number   int
	name     string
	device   *inputDevice
	controls []control
	state    []byte
}

func (session controllerSession) label() string {
	return fmt.Sprintf("Controller %d (%s)", session.number, session.name)
}

func withControllers(ctx context.Context, numbers []int, use func([]controllerSession) error) error {
	if len(numbers) == 0 {
		return use(nil)
	}
	return withDirectInput(func(input *directInput, controllers []controller) error {
		if len(controllers) == 0 {
			return fmt.Errorf("DirectInput found no game controllers")
		}
		if numbers[0] == 0 {
			if len(controllers) != 1 {
				return fmt.Errorf("multiple controllers are connected. Run simbind list and specify their numbers")
			}
			numbers = []int{1}
		}
		for _, number := range numbers {
			if number < 1 || number > len(controllers) {
				return fmt.Errorf("controller %d was not found. Run simbind list", number)
			}
		}
		window, err := createInputWindow(input.instance)
		if err != nil {
			return err
		}
		defer destroyWindow.Call(window)
		sessions := make([]controllerSession, 0, len(numbers))
		for _, number := range numbers {
			selected := controllers[number-1]
			device, controls, err := input.openController(selected.id, window)
			if err != nil {
				return fmt.Errorf("could not open controller %d (%s) (%w)", number, selected.name, err)
			}
			defer device.close()
			state := make([]byte, len(controls)*slotSize)
			if err := device.read(state); err != nil {
				return fmt.Errorf("could not read controller %d (%s) (%w)", number, selected.name, err)
			}
			sessions = append(sessions, controllerSession{number, selected.name, device, controls, state})
		}
		// Early samples may contain default values before a controller reports its state.
		settle := time.NewTimer(100 * time.Millisecond)
		defer settle.Stop()
		select {
		case <-ctx.Done():
			return nil
		case <-settle.C:
		}
		for _, session := range sessions {
			if err := session.device.read(session.state); err != nil {
				return fmt.Errorf("could not read %s (%w)", session.label(), err)
			}
		}
		return use(sessions)
	})
}

func axisThresholdUnits(device *inputDevice, index int, percent float64) (int64, bool) {
	if percent == 0 {
		return 0, true
	}
	span := device.axisSpan(index * slotSize)
	return int64(math.Ceil(float64(span) * (percent / 100))), span > 0
}

func prepareControllerWatch(out io.Writer, session controllerSession, prefix string, threshold float64) inputPoll {
	readings := make([]reading, len(session.controls))
	if threshold > 0 {
		for index, control := range session.controls {
			if control.id&axisObject == 0 {
				continue
			}
			units, ok := axisThresholdUnits(session.device, index, threshold)
			if !ok {
				fmt.Fprintf(out, "Showing all changes for %s%s because DirectInput did not report its range.\n", prefix, control.label())
				continue
			}
			readings[index].threshold = units
		}
	}
	printChanges(out, session.controls, readings, session.state, true, prefix)
	return func() (string, error) {
		if err := session.device.read(session.state); err != nil {
			return "", fmt.Errorf("could not read %s (%w)", session.label(), err)
		}
		printChanges(out, session.controls, readings, session.state, false, prefix)
		return "", nil
	}
}

type reading struct {
	lastReported int32
	threshold    int64
}

func printChanges(out io.Writer, controls []control, readings []reading, state []byte, initial bool, prefix string) {
	for index, control := range controls {
		offset := index * slotSize
		value := control.value(state[offset : offset+slotSize])
		reading := &readings[index]
		delta := int64(value) - int64(reading.lastReported)
		if !initial && (delta == 0 || max(delta, -delta) < reading.threshold) {
			continue
		}
		reading.lastReported = value
		fmt.Fprintf(out, "%s%s = %s\n", prefix, control.label(), control.display(value))
	}
}
