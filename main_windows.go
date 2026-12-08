package main

import (
	"context"
	"fmt"
	"github.com/Viniciuspxf/simbind/internal/input"
	"io"

	"os"
	"os/signal"
)

const defaultAxisThreshold = 10.0

const usage = `Usage:
  simbind list
  simbind ets2 read <profile-directory>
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
	case "ets2":
		return runETS2(ctx, out, args[1:])
	case "watch", "capture":
		return runInputCommand(ctx, out, args[0], args[1:])
	default:
		return fmt.Errorf("unknown command %q. Run simbind --help for usage", args[0])
	}
}

func listInputs(out io.Writer) error {
	devices, err := input.List()
	fmt.Fprintln(out, "Game controllers")
	if len(devices.Controllers) == 0 && err == nil {
		fmt.Fprintln(out, "DirectInput found no game controllers.")
	}
	for _, controller := range devices.Controllers {
		fmt.Fprintf(out, "%d  %s\n", controller.Number, controller.Name)
	}
	if err != nil {
		return err
	}
	for _, group := range []struct {
		heading string
		names   []string
	}{{"Keyboards", devices.Keyboards}, {"Mice", devices.Mice}} {
		fmt.Fprintf(out, "\n%s\n", group.heading)
		if len(group.names) == 0 {
			fmt.Fprintln(out, "None found by Raw Input.")
		}
		for index, name := range group.names {
			fmt.Fprintf(out, "%d  %s\n", index+1, name)
		}
	}
	return nil
}
