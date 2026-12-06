package input

import (
	"syscall"
)

type consoleTargets struct {
	keyboard bool
	mouse    bool
	axis     bool
}

func (targets consoleTargets) useMouse() bool { return targets.mouse || targets.axis }

func (targets consoleTargets) any() bool { return targets.keyboard || targets.useMouse() }

func prepareConsolePoll(input syscall.Handle, targets consoleTargets, capture bool, cancel func(), emit func(Event)) inputPoll {
	keys := make(map[capturedKey]bool)
	var mouse consoleMouse
	var pendingControl capturedKey
	return func() (Event, error) {
		// Bound the console work per poll so busy mouse input does not starve controllers.
		for range 32 {
			event, available, err := nextConsoleEvent(input)
			if err != nil || !available {
				return Event{}, err
			}
			switch event.kind {
			case consoleFocusEvent:
				clear(keys)
				mouse = consoleMouse{}
				pendingControl = capturedKey{}
			case consoleKeyEvent:
				if consoleCancel(event.data) {
					cancel()
					return Event{}, nil
				}
				key, valid := keyboardKey(event.data)
				if !valid {
					continue
				}
				down := event.data[0] != 0
				if !targets.keyboard {
					if key.virtual == escapeKey && down {
						cancel()
						return Event{}, nil
					}
					continue
				}
				if capture {
					if key.isControl() {
						if down {
							pendingControl = key
						} else if pendingControl == key {
							return key.event(true), nil
						}
					} else if key, pressed := keyboardPress(event.data); pressed {
						return key.event(true), nil
					}
					continue
				}
				if keys[key] != down {
					keys[key] = down
					emit(key.event(down))
				}
			case consoleMouseEvent:
				if !targets.useMouse() {
					continue
				}
				if capture {
					if targets.mouse {
						if result := mouse.capture(captureMouse, event.data); result.Kind != Unknown {
							return result, nil
						}
					}
					if targets.axis {
						if result := mouse.capture(captureMouseAxis, event.data); result.Kind != Unknown {
							return result, nil
						}
					}
				} else {
					emitConsoleMouse(&mouse, targets.mouse, event.data, emit)
				}
			}
		}
		return Event{}, nil
	}
}

func emitConsoleMouse(mouse *consoleMouse, buttonsAndWheel bool, data [4]uint32, emit func(Event)) {
	if data[3] == mouseMoved {
		x, y := consoleMousePosition(data)
		if mouse.positionKnown && (x != mouse.x || y != mouse.y) {
			emit(Event{Device: Device{Name: "Mouse"}, Kind: MouseMotion, X: x - mouse.x, Y: y - mouse.y})
		}
		mouse.x, mouse.y, mouse.positionKnown = x, y, true
	}
	if !buttonsAndWheel {
		return
	}
	buttons := data[1] & mouseButtons
	changed := buttons ^ mouse.buttons
	mouse.buttons = buttons
	for index := range mouseButtonNames {
		if bit := uint32(1) << index; changed&bit != 0 {
			emit(mouseButtonEvent(index, buttons&bit != 0))
		}
	}
	if direction := consoleWheelDirection(data); direction.Kind != Unknown {
		emit(direction)
	}
}
