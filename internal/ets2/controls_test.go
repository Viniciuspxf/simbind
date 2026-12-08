package ets2

import (
	"slices"
	"testing"
)

func TestParseControlsKeepsNativeExpressions(t *testing.T) {
	content := "\ufeffSiiNunit\r\n{\r\n config_lines: 3\r\n" +
		" config_lines[2]: \"mix horn `keyboard.h?0 | joy.b4?0`\"\r\n" +
		" config_lines[0]: \"device joy `di8.example`\"\r\n" +
		" config_lines[1]: \"constant c_steer_dz 0.025\"\r\n}\r\n"
	got, err := ParseControls([]byte(content))
	want := []Definition{
		{Index: 0, Kind: "device", Name: "joy", Expression: "`di8.example`"},
		{Index: 1, Kind: "constant", Name: "c_steer_dz", Expression: "0.025"},
		{Index: 2, Kind: "mix", Name: "horn", Expression: "`keyboard.h?0 | joy.b4?0`"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("definitions = %+v, error = %v", got, err)
	}
}

func TestParseControlsRejectsInvalidFiles(t *testing.T) {
	for name, value := range map[string]string{
		"header":        "not SII",
		"count":         "SiiNunit\n config_lines: 2\n config_lines[0]: \"device joy\"",
		"index":         "SiiNunit\n config_lines: 1\n config_lines[2]: \"device joy\"",
		"duplicate":     "SiiNunit\n config_lines: 1\n config_lines[0]: \"device joy\"\n config_lines[0]: \"device joy\"",
		"invalid quote": "SiiNunit\n config_lines: 1\n config_lines[0]: \"device joy",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseControls([]byte(value)); err == nil {
				t.Fatal("expected invalid input error")
			}
		})
	}
}
