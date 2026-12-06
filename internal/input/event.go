package input

import (
	"fmt"
	"regexp"
)

type Kind uint8

const (
	Unknown Kind = iota
	Axis
	Button
	POV
	Key
	MouseButton
	MouseWheel
	MouseMotion
	MouseAxis
)

// Device identifies a controller or the combined keyboard or mouse console source.
// Number is a session selector. ID holds the DirectInput instance GUID.
type Device struct {
	Number int
	ID     string
	Name   string
}

// Event holds input data independently of presentation. Code is a DirectInput
// object ID, virtual key, or mouse control number. Value is the position,
// digital state, POV angle in hundredths of a degree (-1 for center), or wheel
// delta. X and Y are mouse movement in console cells.
type Event struct {
	Device   Device
	Kind     Kind
	Code     uint32
	ScanCode uint16
	Name     string
	Value    int32
	X, Y     int32
}

var genericButtonName = regexp.MustCompile(`(?i)^\s*(?:button\s*#?\s*)?[0-9]+\s*$`)
var mouseButtonNames = [...]string{"left button", "right button", "middle button", "mouse button 4", "mouse button 5"}

func (device Device) Label() string {
	if device.Number != 0 {
		return fmt.Sprintf("Controller %d (%s)", device.Number, device.Name)
	}
	return device.Name
}

func (event Event) Label() string {
	switch event.Kind {
	case Axis, Button, POV:
		kind := [...]string{"", "Axis", "Button", "POV"}[event.Kind]
		label := fmt.Sprintf("%s %d", kind, (event.Code>>8)+1)
		if event.Name != "" && !(event.Kind == Button && genericButtonName.MatchString(event.Name)) {
			return fmt.Sprintf("%s (%s)", label, event.Name)
		}
		return label
	case Key:
		if event.Name != "" {
			return fmt.Sprintf("key %s (VK 0x%02X, scan 0x%02X)", event.Name, event.Code, event.ScanCode)
		}
		return fmt.Sprintf("key VK 0x%02X (scan 0x%02X)", event.Code, event.ScanCode)
	case MouseButton:
		if event.Code >= 1 && event.Code <= uint32(len(mouseButtonNames)) {
			return mouseButtonNames[event.Code-1]
		}
	case MouseWheel:
		if event.Code == 2 {
			if event.Value < 0 {
				return "wheel left"
			}
			return "wheel right"
		}
		if event.Value < 0 {
			return "wheel down"
		}
		return "wheel up"
	case MouseAxis:
		if event.Code == 1 {
			return "mouse X axis"
		}
		return "mouse Y axis"
	case MouseMotion:
		return "mouse movement (terminal cells)"
	}
	return ""
}

func (event Event) DisplayValue() string {
	switch event.Kind {
	case Button, Key, MouseButton:
		if event.Value != 0 {
			return "pressed"
		}
		return "released"
	case POV:
		if event.Value == -1 {
			return "centered"
		}
		return fmt.Sprintf("%.2f°", float64(event.Value)/100)
	case MouseMotion:
		return fmt.Sprintf("X %+d, Y %+d", event.X, event.Y)
	default:
		return fmt.Sprint(event.Value)
	}
}
