package input

import (
	"context"
	"testing"
	"time"
)

func TestCaptureReturnsFirstStructuredEvent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	want := Event{Device: Device{Number: 2, ID: "instance-guid", Name: "Gamepad"}, Kind: Button, Code: 0x704, Value: 1}
	polls := []inputPoll{
		func() (Event, error) { return Event{}, nil },
		func() (Event, error) { return want, nil },
		func() (Event, error) { t.Fatal("read another source after capture"); return Event{}, nil },
	}
	got, err := pollInputs(ctx, polls)
	if err != nil || got != want {
		t.Fatalf("capture = %+v, %v, want %+v", got, err, want)
	}
}

func TestReportChangesDeliversStructuredPressAndRelease(t *testing.T) {
	source := Device{Number: 2, ID: "instance-guid", Name: "Gamepad"}
	controls := []control{{id: 0x704, name: "Button 7"}}
	readings := make([]reading, 1)
	raw := []byte{0, 0, 0, 0}
	var events []Event
	emit := func(event Event) { events = append(events, event) }
	reportChanges(source, controls, readings, raw, true, emit)
	raw[0] = 0x80
	reportChanges(source, controls, readings, raw, false, emit)
	reportChanges(source, controls, readings, raw, false, emit)
	raw[0] = 0
	reportChanges(source, controls, readings, raw, false, emit)
	if len(events) != 3 {
		t.Fatalf("events = %+v", events)
	}
	for i, value := range []int32{0, 1, 0} {
		want := Event{Device: source, Kind: Button, Code: 0x704, Name: "Button 7", Value: value}
		if events[i] != want {
			t.Errorf("event %d = %+v, want %+v", i, events[i], want)
		}
	}
}
