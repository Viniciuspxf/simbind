package input

import (
	"context"
	"fmt"
	"syscall"
	"time"
)

// Options selects Windows input sources. Controller number 0 selects the only
// connected controller. Keyboard and mouse refer to the current console input.
type Options struct {
	Controllers                []int
	Keyboard, Mouse, MouseAxis bool
	AxisThreshold              float64
	Kind                       string // Capture filter for controllers: any, axis or digital.
	OnReady                    func([]Device)
	OnNotice                   func(string)
}

type inputPoll func() (Event, error)

// Watch delivers initial controller states and subsequent input changes on the
// calling goroutine until the caller cancels ctx or a backend reports an error.
func Watch(ctx context.Context, options Options, onEvent func(Event)) error {
	_, err := run(ctx, options, false, onEvent)
	return err
}

// Capture returns the first matching input. A zero event indicates cancellation.
func Capture(ctx context.Context, options Options) (Event, error) {
	return run(ctx, options, true, nil)
}

func run(ctx context.Context, options Options, capture bool, emit func(Event)) (Event, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	notice := options.OnNotice
	if notice == nil {
		notice = func(string) {}
	}
	if emit == nil {
		emit = func(Event) {}
	}
	ready := options.OnReady
	if ready == nil {
		ready = func([]Device) {}
	}
	kind := options.Kind
	if kind == "" {
		kind = "any"
	}
	console := consoleTargets{options.Keyboard, options.Mouse, options.MouseAxis}
	var result Event
	err := withControllers(ctx, options.Controllers, func(sessions []controllerSession) error {
		run := func(handle syscall.Handle) error {
			sources := make([]Device, 0, len(sessions)+2)
			for _, session := range sessions {
				sources = append(sources, session.source)
			}
			if console.keyboard {
				sources = append(sources, Device{Name: "keyboard"})
			}
			if console.mouse {
				sources = append(sources, Device{Name: "mouse"})
			} else if console.axis {
				sources = append(sources, Device{Name: "mouse axes"})
			}
			polls := make([]inputPoll, 0, len(sessions)+1)
			if console.any() {
				polls = append(polls, prepareConsolePoll(handle, console, capture, cancel, emit))
			}
			if !capture {
				ready(sources)
			}
			for _, session := range sessions {
				if capture {
					if poll := prepareControllerCapture(session, kind, options.AxisThreshold, notice); poll != nil {
						polls = append(polls, poll)
					}
				} else {
					polls = append(polls, prepareControllerWatch(session, options.AxisThreshold, notice, emit))
				}
			}
			if len(polls) == 0 {
				if capture {
					return fmt.Errorf("none of the selected controllers have an input available for %s capture", kind)
				}
				return fmt.Errorf("no input sources selected")
			}
			if capture {
				ready(sources)
			}
			var err error
			result, err = pollInputs(ctx, polls)
			return err
		}
		if console.any() {
			return withConsoleInput(console.useMouse(), run)
		}
		return run(0)
	})
	return result, err
}

func pollInputs(ctx context.Context, polls []inputPoll) (Event, error) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return Event{}, nil
		case <-ticker.C:
		}
		for _, poll := range polls {
			if ctx.Err() != nil {
				return Event{}, nil
			}
			event, err := poll()
			if err != nil || event.Kind != Unknown {
				return event, err
			}
		}
	}
}
