package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	consoleKeyEvent      = 0x0001
	consoleMouseEvent    = 0x0002
	consoleFocusEvent    = 0x0010
	processedInput       = 0x0001
	mouseInput           = 0x0010
	quickEditMode        = 0x0040
	extendedFlags        = 0x0080
	virtualTerminalInput = 0x0200
	enhancedKey          = 0x0100
	escapeKey            = 0x001b
	controlKey           = 0x0011
	leftControlKey       = 0x00a2
	rightControlKey      = 0x00a3
	controlPressed       = 0x000c
	packetKey            = 0x00e7
	mouseMoved           = 0x0001
	mouseDoubleClick     = 0x0002
	mouseWheeled         = 0x0004
	mouseHorizontalWheel = 0x0008
	mouseButtons         = 0x001f
	waitTimeout          = 258
)

var (
	setConsoleMode   = kernel32.NewProc("SetConsoleMode")
	readConsoleInput = kernel32.NewProc("ReadConsoleInputW")
	waitForInput     = kernel32.NewProc("WaitForSingleObject")
	getKeyName       = user32.NewProc("GetKeyNameTextW")
	mapVirtualKey    = user32.NewProc("MapVirtualKeyW")
)

type captureMode string

const (
	captureKeyboard  captureMode = "keyboard"
	captureMouse     captureMode = "mouse"
	captureMouseAxis captureMode = "mouse-axis"
)

func withConsoleInput(includeMouse bool, use func(syscall.Handle) error) error {
	input := syscall.Handle(os.Stdin.Fd())
	var previousMode uint32
	if err := syscall.GetConsoleMode(input, &previousMode); err != nil {
		return fmt.Errorf("keyboard and mouse input requires an interactive Windows terminal (%w)", err)
	}
	// Handle Ctrl+C in the input loop so the command can restore the console mode before exiting.
	consoleMode := previousMode &^ (processedInput | virtualTerminalInput)
	if includeMouse {
		consoleMode = (consoleMode | mouseInput | extendedFlags) &^ quickEditMode
	}
	if err := updateConsoleMode(input, consoleMode); err != nil {
		return err
	}
	inputErr := use(input)
	restoreErr := updateConsoleMode(input, previousMode)
	if inputErr != nil {
		return inputErr
	}
	return restoreErr
}

func updateConsoleMode(input syscall.Handle, mode uint32) error {
	ok, _, err := setConsoleMode.Call(uintptr(input), uintptr(mode))
	if ok == 0 {
		return fmt.Errorf("could not set the console input mode (%w)", err)
	}
	return nil
}

// INPUT_RECORD contains a WORD followed by a DWORD-aligned union.
type consoleEvent struct {
	kind uint16
	_    uint16
	data [4]uint32
}

func nextConsoleEvent(input syscall.Handle) (consoleEvent, bool, error) {
	ready, _, err := waitForInput.Call(uintptr(input), 0)
	if ready == waitTimeout {
		return consoleEvent{}, false, nil
	}
	if ready != 0 {
		return consoleEvent{}, false, fmt.Errorf("could not wait for console input (%w)", err)
	}
	var event consoleEvent
	var count uint32
	ok, _, err := readConsoleInput.Call(uintptr(input), uintptr(unsafe.Pointer(&event)), 1, uintptr(unsafe.Pointer(&count)))
	if ok == 0 {
		return consoleEvent{}, false, fmt.Errorf("could not read console input (%w)", err)
	}
	return event, count != 0, nil
}

type capturedKey struct{ virtual, scan uint16 }

func (key capturedKey) isControl() bool {
	return key.virtual == controlKey || key.virtual == leftControlKey || key.virtual == rightControlKey
}

func consoleCancel(data [4]uint32) bool {
	return data[0] != 0 && (uint16(data[2]>>16) == 3 || (uint16(data[1]>>16) == 'C' && data[3]&controlPressed != 0))
}

func keyboardPress(data [4]uint32) (capturedKey, bool) {
	if data[0] == 0 {
		return capturedKey{}, false
	}
	return keyboardKey(data)
}

func keyboardKey(data [4]uint32) (capturedKey, bool) {
	virtual := uint16(data[1] >> 16)
	if virtual == 0 || virtual == packetKey || virtual >= 0xff {
		return capturedKey{}, false
	}
	scan := uint16(data[2])
	if scan != 0 && data[3]&enhancedKey != 0 {
		scan |= 0xe000
	}
	return capturedKey{virtual, scan}, true
}

func (key capturedKey) describe() string {
	if key.scan == 0 {
		scan, _, _ := mapVirtualKey.Call(uintptr(key.virtual), 4) // MAPVK_VK_TO_VSC_EX
		key.scan = uint16(scan)
	}
	var name [64]uint16
	keyNameParam := uintptr(key.scan&0xff) << 16
	if key.scan&0xff00 != 0 {
		keyNameParam |= 1 << 24
	}
	count, _, _ := getKeyName.Call(keyNameParam, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if count != 0 {
		return fmt.Sprintf("key %s (VK 0x%02X, scan 0x%02X)", syscall.UTF16ToString(name[:]), key.virtual, key.scan)
	}
	return fmt.Sprintf("key VK 0x%02X (scan 0x%02X)", key.virtual, key.scan)
}

type consoleMouse struct {
	buttons       uint32
	positionKnown bool
	x, y          int32
}

var mouseButtonNames = [...]string{"left button", "right button", "middle button", "mouse button 4", "mouse button 5"}

func consoleMousePosition(data [4]uint32) (int32, int32) {
	return int32(int16(data[0])), int32(int16(data[0] >> 16))
}

func consoleWheelDirection(data [4]uint32) string {
	flags, delta := data[3], int16(data[1]>>16)
	switch {
	case flags == mouseWheeled && delta > 0:
		return "wheel up"
	case flags == mouseWheeled && delta < 0:
		return "wheel down"
	case flags == mouseHorizontalWheel && delta > 0:
		return "wheel right"
	case flags == mouseHorizontalWheel && delta < 0:
		return "wheel left"
	}
	return ""
}

func (mouse *consoleMouse) capture(mode captureMode, data [4]uint32) string {
	flags := data[3]
	if mode == captureMouseAxis && flags == mouseMoved {
		x, y := consoleMousePosition(data)
		if !mouse.positionKnown {
			mouse.x, mouse.y, mouse.positionKnown = x, y, true
			return ""
		}
		dx, dy := x-mouse.x, y-mouse.y
		horizontal, vertical := max(dx, -dx), max(dy, -dy)
		if horizontal >= 2 && horizontal >= vertical {
			return "mouse X axis"
		}
		if vertical >= 2 {
			return "mouse Y axis"
		}
		return ""
	}
	if mode != captureMouse {
		return ""
	}
	buttons := data[1] & mouseButtons
	pressed := buttons &^ mouse.buttons
	mouse.buttons = buttons
	if flags == 0 || flags == mouseDoubleClick {
		for index, button := range mouseButtonNames {
			if pressed&(1<<index) != 0 {
				return button
			}
		}
	}
	return consoleWheelDirection(data)
}
