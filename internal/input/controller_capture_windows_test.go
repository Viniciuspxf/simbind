package input

import (
	"encoding/binary"
	"testing"
)

func TestControllerCaptureAxisAndDigital(t *testing.T) {
	controls := []control{{id: buttonObject}, {id: axisObject}, {id: povObject}}
	state := make([]byte, len(controls)*slotSize)
	readings := []captureReading{
		{value: 1, enabled: true},
		{value: 3000, minDelta: 100, enabled: true},
		{value: -1, enabled: true},
	}
	state[0] = 0x80
	binary.LittleEndian.PutUint32(state[slotSize:], 3050)
	binary.LittleEndian.PutUint32(state[2*slotSize:], 0xffffffff)
	if index, _ := controllerCaptureEvent(controls, readings, state); index != -1 {
		t.Fatalf("held button or small axis movement captured at index %d", index)
	}
	state[0] = 0
	if index, _ := controllerCaptureEvent(controls, readings, state); index != -1 {
		t.Fatalf("button release captured at index %d", index)
	}
	state[0] = 0x80
	binary.LittleEndian.PutUint32(state[slotSize:], 3100)
	if index, value := controllerCaptureEvent(controls, readings, state); index != 1 || value != 3100 {
		t.Fatalf("trigger reported as both axis and button = (%d, %d), want the axis", index, value)
	}
	readings[0].value = 0
	readings[1].enabled = false
	if index, value := controllerCaptureEvent(controls, readings, state); index != 0 || value != 1 {
		t.Fatalf("digital-only trigger = (%d, %d), want the button", index, value)
	}
	state[0] = 0
	binary.LittleEndian.PutUint32(state[2*slotSize:], 0)
	if index, value := controllerCaptureEvent(controls, readings, state); index != 2 || value != 0 {
		t.Fatalf("POV from center to up = (%d, %d), want the POV", index, value)
	}

	readings[0].enabled, readings[1].enabled, readings[2].enabled = false, true, false
	state[0] = 0x80
	binary.LittleEndian.PutUint32(state[slotSize:], 2990)
	if index, _ := controllerCaptureEvent(controls, readings, state); index != -1 {
		t.Fatalf("axis-only capture selected index %d before the axis crossed the threshold", index)
	}
}
