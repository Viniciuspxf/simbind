package input

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestPrintChanges(t *testing.T) {
	controls := []control{{id: axisObject, name: "Steering wheel"}, {id: 7<<8 | buttonObject, name: "Button 7"}, {id: povObject}}
	readings := make([]reading, len(controls))
	current := make([]byte, len(controls)*slotSize)
	var output bytes.Buffer
	binary.LittleEndian.PutUint32(current[2*slotSize:], 0x0000ffff)
	printChanges(&output, controls, readings, current, true, "")
	if want := "Axis 1 (Steering wheel) = 0\nButton 8 = released\nPOV 1 = centered\n"; output.String() != want {
		t.Fatalf("initial state = %q, want %q", output.String(), want)
	}

	output.Reset()
	axisValue := int32(-100)
	binary.LittleEndian.PutUint32(current, uint32(axisValue))
	binary.LittleEndian.PutUint32(current[2*slotSize:], 0xffffffff)
	current[slotSize] = 0x80
	printChanges(&output, controls, readings, current, false, "")
	if want := "Axis 1 (Steering wheel) = -100\nButton 8 = pressed\n"; output.String() != want {
		t.Fatalf("changes = %q, want %q", output.String(), want)
	}

	current[slotSize] = 0x01
	binary.LittleEndian.PutUint32(current[2*slotSize:], 4500)
	output.Reset()
	printChanges(&output, controls, readings, current, false, "")
	if want := "Button 8 = released\nPOV 1 = 45.00°\n"; output.String() != want {
		t.Fatalf("changes = %q, want %q", output.String(), want)
	}
}

func TestAxisThresholdUsesLastReportedValue(t *testing.T) {
	controls := []control{{id: axisObject}, {id: buttonObject, name: "Cross"}, {id: povObject}}
	readings := []reading{{threshold: 100}, {}, {}}
	state := make([]byte, len(controls)*slotSize)
	var output bytes.Buffer
	binary.LittleEndian.PutUint32(state, 1000)
	printChanges(&output, controls, readings, state, true, "")

	output.Reset()
	binary.LittleEndian.PutUint32(state, 1020)
	state[slotSize] = 0x80
	binary.LittleEndian.PutUint32(state[2*slotSize:], 4500)
	printChanges(&output, controls, readings, state, false, "")
	if want := "Button 1 (Cross) = pressed\nPOV 1 = 45.00°\n"; output.String() != want {
		t.Fatalf("changes during axis jitter = %q, want %q", output.String(), want)
	}

	output.Reset()
	for _, value := range []uint32{970, 1050, 1080, 1100, 1050, 1020, 1000} {
		binary.LittleEndian.PutUint32(state, value)
		printChanges(&output, controls, readings, state, false, "")
	}
	if want := "Axis 1 = 1100\nAxis 1 = 1000\n"; output.String() != want {
		t.Fatalf("gradual movement = %q, want %q", output.String(), want)
	}

	output.Reset()
	readings[0].threshold = 0
	binary.LittleEndian.PutUint32(state, 1001)
	printChanges(&output, controls, readings, state, false, "")
	if want := "Axis 1 = 1001\n"; output.String() != want {
		t.Fatalf("movement with filtering disabled = %q, want %q", output.String(), want)
	}
}

func printChanges(out *bytes.Buffer, controls []control, readings []reading, state []byte, initial bool, prefix string) {
	reportChanges(Device{}, controls, readings, state, initial, func(event Event) {
		fmt.Fprintf(out, "%s%s = %s\n", prefix, event.Label(), event.DisplayValue())
	})
}
