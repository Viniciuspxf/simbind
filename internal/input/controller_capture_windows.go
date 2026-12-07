package input

import (
	"fmt"
)

type captureReading struct {
	value    int32
	minDelta int64
	enabled  bool
}

func prepareControllerCapture(session controllerSession, kind string, threshold float64, notice func(string)) inputPoll {
	readings := make([]captureReading, len(session.controls))
	eligible := 0
	for index, control := range session.controls {
		isAxis := control.id&axisObject != 0
		if (kind == "axis" && !isAxis) || (kind == "digital" && isAxis) {
			continue
		}
		var minDelta int64
		if isAxis {
			var ok bool
			minDelta, ok = axisThresholdUnits(session.device, index, threshold)
			if !ok {
				notice(fmt.Sprintf("Skipping %s on %s because DirectInput did not report its range. Use -axis-threshold 0 to capture any movement on that axis.", control.event(session.source, 0).Label(), session.label()))
				continue
			}
		}
		offset := index * slotSize
		readings[index] = captureReading{value: control.value(session.state[offset : offset+slotSize]), minDelta: minDelta, enabled: true}
		eligible++
	}
	if eligible == 0 {
		notice(fmt.Sprintf("%s has no inputs available for %s capture.", session.label(), kind))
		return nil
	}
	return func() (Event, error) {
		if err := session.device.read(session.state); err != nil {
			return Event{}, fmt.Errorf("could not read %s (%w)", session.label(), err)
		}
		index, value := controllerCaptureEvent(session.controls, readings, session.state)
		if index < 0 {
			return Event{}, nil
		}
		input := session.controls[index]
		return input.event(session.source, value), nil
	}
}

func controllerCaptureEvent(controls []control, readings []captureReading, state []byte) (int, int32) {
	digitalIndex := -1
	var digitalValue int32
	for index, input := range controls {
		reading := &readings[index]
		if !reading.enabled {
			continue
		}
		offset := index * slotSize
		value := input.value(state[offset : offset+slotSize])
		if input.id&axisObject != 0 {
			delta := int64(value) - int64(reading.value)
			if delta != 0 && max(delta, -delta) >= reading.minDelta {
				// Prefer an axis when a trigger reports both kinds in the same sample.
				return index, value
			}
			continue
		}
		previous := reading.value
		reading.value = value
		active := value != 0
		if input.id&povObject != 0 {
			active = value != -1
		}
		if digitalIndex == -1 && active && value != previous {
			digitalIndex, digitalValue = index, value
		}
	}
	return digitalIndex, digitalValue
}
