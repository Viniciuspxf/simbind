package input

import "testing"

func TestKeyboardPress(t *testing.T) {
	event := [4]uint32{1, 0x0d << 16, 0x1c, enhancedKey}
	if got, ok := keyboardPress(event); !ok || got != (capturedKey{virtual: 0x0d, scan: 0xe01c}) {
		t.Fatalf("extended Enter press = %#v, %t", got, ok)
	}
	event[0] = 0
	if _, ok := keyboardPress(event); ok {
		t.Fatal("captured a key release")
	}
	event[0], event[1] = 1, packetKey<<16
	if _, ok := keyboardPress(event); ok {
		t.Fatal("captured a pasted character without a physical key code")
	}
}

func TestConsoleMouseActions(t *testing.T) {
	for _, test := range []struct {
		buttons uint32
		flags   uint32
		delta   int16
		want    string
	}{
		{buttons: 1, want: "left button"},
		{buttons: 2, want: "right button"},
		{buttons: 4, want: "middle button"},
		{buttons: 16, want: "mouse button 5"},
		{buttons: 1, flags: mouseMoved},
		{flags: mouseWheeled, delta: -120, want: "wheel down"},
		{flags: mouseHorizontalWheel, delta: 40, want: "wheel right"},
	} {
		var mouse consoleMouse
		data := [4]uint32{0, test.buttons | uint32(uint16(test.delta))<<16, 0, test.flags}
		if got := mouse.capture(captureMouse, data).Label(); got != test.want {
			t.Errorf("buttons %#x, flags %#x, delta %d = %q, want %q", test.buttons, test.flags, test.delta, got, test.want)
		}
	}
	var mouse consoleMouse
	mouse.capture(captureMouse, [4]uint32{0, 1, 0, mouseMoved})
	if got := mouse.capture(captureMouse, [4]uint32{}).Label(); got != "" {
		t.Fatalf("button release = %q, want no capture", got)
	}
}

func TestConsoleMouseMotion(t *testing.T) {
	var mouse consoleMouse
	if got := mouse.capture(captureMouseAxis, [4]uint32{1 | 5<<16, 0, 0, mouseMoved}).Label(); got != "" {
		t.Fatalf("first position = %q, want no capture", got)
	}
	if got := mouse.capture(captureMouseAxis, [4]uint32{1 | 4<<16, 0, 0, mouseMoved}).Label(); got != "" {
		t.Fatalf("small movement = %q, want no capture", got)
	}
	if got := mouse.capture(captureMouseAxis, [4]uint32{2 | 3<<16, 0, 0, mouseMoved}).Label(); got != "mouse Y axis" {
		t.Fatalf("accumulated movement = %q, want mouse Y axis", got)
	}
}
