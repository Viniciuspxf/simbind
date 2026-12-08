package ets2

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestProfileReadsOnlyInputFiles(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range map[string]string{
		ControlsFile:        "SiiNunit\r\n",
		"gearbox_range.sii": "gearbox contents",
		"config.cfg":        "other settings",
		"profile.sii":       "profile data",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := (Profile{Directory: dir}).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot) != 2 || string(snapshot[ControlsFile]) != "SiiNunit\r\n" || string(snapshot["gearbox_range.sii"]) != "gearbox contents" {
		t.Fatalf("unexpected snapshot: %q", snapshot)
	}
}

func TestProfileRequiresControlsFile(t *testing.T) {
	_, err := (Profile{Directory: t.TempDir()}).Read(context.Background())
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing controls.sii: %v", err)
	}
}
