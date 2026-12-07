package input

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"time"
)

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

type controllerSession struct {
	source Device

	device   *inputDevice
	controls []control
	state    []byte
}

func (session controllerSession) label() string {
	return session.source.Label()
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
			sessions = append(sessions, controllerSession{controllerIdentity(number, selected), device, controls, state})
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

func prepareControllerWatch(session controllerSession, threshold float64, notice func(string), emit func(Event)) inputPoll {
	readings := make([]reading, len(session.controls))
	if threshold > 0 {
		for index, control := range session.controls {
			if control.id&axisObject == 0 {
				continue
			}
			units, ok := axisThresholdUnits(session.device, index, threshold)
			if !ok {
				notice(fmt.Sprintf("Showing all changes for %s because DirectInput did not report its range.", control.event(session.source, 0).Label()))
				continue
			}
			readings[index].threshold = units
		}
	}
	reportChanges(session.source, session.controls, readings, session.state, true, emit)
	return func() (Event, error) {
		if err := session.device.read(session.state); err != nil {
			return Event{}, fmt.Errorf("could not read %s (%w)", session.label(), err)
		}
		reportChanges(session.source, session.controls, readings, session.state, false, emit)
		return Event{}, nil
	}
}

func controllerIdentity(number int, controller controller) Device {
	id := controller.id
	return Device{Number: number, Name: controller.name, ID: fmt.Sprintf("%08x-%04x-%04x-%x-%x", id.Data1, id.Data2, id.Data3, id.Data4[:2], id.Data4[2:])}
}

type reading struct {
	lastReported int32
	threshold    int64
}

func reportChanges(source Device, controls []control, readings []reading, state []byte, initial bool, emit func(Event)) {
	for index, control := range controls {
		offset := index * slotSize
		value := control.value(state[offset : offset+slotSize])
		reading := &readings[index]
		delta := int64(value) - int64(reading.lastReported)
		if !initial && (delta == 0 || max(delta, -delta) < reading.threshold) {
			continue
		}
		reading.lastReported = value
		emit(control.event(source, value))
	}
}
