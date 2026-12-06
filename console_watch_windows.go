package main

import (
	"fmt"
	"io"
	"syscall"
)

type consoleTargets struct {
	keyboard bool
	mouse    bool
	axis     bool
}

func (targets consoleTargets) useMouse() bool { return targets.mouse || targets.axis }

func (targets consoleTargets) any() bool { return targets.keyboard || targets.useMouse() }

func prepareConsolePoll(out io.Writer, input syscall.Handle, targets consoleTargets, capture, prefix bool, cancel func()) inputPoll {
	keys := make(map[capturedKey]bool)
	var mouse consoleMouse
	var pendingControl capturedKey
	return func() (string, error) {
		// Bound the console work per poll so busy mouse input does not starve controllers.
		for range 32 {
			event, available, err := nextConsoleEvent(input)
			if err != nil || !available {
				return "", err
			}
			switch event.kind {
			case consoleFocusEvent:
				clear(keys)
				mouse = consoleMouse{}
				pendingControl = capturedKey{}
			case consoleKeyEvent:
				if consoleCancel(event.data) {
					cancel()
					return "", nil
				}
				key, valid := keyboardKey(event.data)
				if !valid {
					continue
				}
				down := event.data[0] != 0
				if !targets.keyboard {
					if key.virtual == escapeKey && down {
						cancel()
						return "", nil
					}
					continue
				}
				if capture {
					if key.isControl() {
						if down {
							pendingControl = key
						} else if pendingControl == key {
							return key.describe() + " from keyboard", nil
						}
					} else if key, pressed := keyboardPress(event.data); pressed {
						return key.describe() + " from keyboard", nil
					}
					continue
				}
				if keys[key] != down {
					keys[key] = down
					fmt.Fprintf(out, "%s%s = %s\n", sourcePrefix("Keyboard", prefix), key.describe(), buttonState(down))
				}
			case consoleMouseEvent:
				if !targets.useMouse() {
					continue
				}
				if capture {
					if targets.mouse {
						if result := mouse.capture(captureMouse, event.data); result != "" {
							return result + " from mouse", nil
						}
					}
					if targets.axis {
						if result := mouse.capture(captureMouseAxis, event.data); result != "" {
							return result + " from mouse", nil
						}
					}
				} else {
					printConsoleMouse(out, &mouse, targets.mouse, event.data, sourcePrefix("Mouse", prefix))
				}
			}
		}
		return "", nil
	}
}

func printConsoleMouse(out io.Writer, mouse *consoleMouse, buttonsAndWheel bool, data [4]uint32, prefix string) {
	if data[3] == mouseMoved {
		x, y := consoleMousePosition(data)
		if mouse.positionKnown && (x != mouse.x || y != mouse.y) {
			fmt.Fprintf(out, "%smouse movement (terminal cells) = X %+d, Y %+d\n", prefix, x-mouse.x, y-mouse.y)
		}
		mouse.x, mouse.y, mouse.positionKnown = x, y, true
	}
	if !buttonsAndWheel {
		return
	}
	buttons := data[1] & mouseButtons
	changed := buttons ^ mouse.buttons
	mouse.buttons = buttons
	for index, button := range mouseButtonNames {
		if bit := uint32(1) << index; changed&bit != 0 {
			fmt.Fprintf(out, "%s%s = %s\n", prefix, button, buttonState(buttons&bit != 0))
		}
	}
	if direction := consoleWheelDirection(data); direction != "" {
		fmt.Fprintln(out, prefix+direction)
	}
}

func buttonState(down bool) string {
	if down {
		return "pressed"
	}
	return "released"
}
