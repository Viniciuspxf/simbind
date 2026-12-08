// Package ets2 reads Euro Truck Simulator 2 input configuration from a profile.
package ets2

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/Viniciuspxf/simbind/internal/config"
)

const ControlsFile = "controls.sii"

// Profile reads an existing profile directory, including Steam Cloud profiles.
type Profile struct {
	Directory string
}

var _ config.Reader = Profile{}

func (profile Profile) Read(ctx context.Context) (config.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(profile.Directory)
	if err != nil {
		return nil, fmt.Errorf("open ETS2 profile: %w", err)
	}
	defer root.Close()

	controls, err := root.ReadFile(ControlsFile)
	if err != nil {
		return nil, fmt.Errorf("read ETS2 %s: %w", ControlsFile, err)
	}
	files := config.Snapshot{ControlsFile: controls}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("list ETS2 profile files: %w", err)
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "gearbox") || !strings.HasSuffix(name, ".sii") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("inspect ETS2 %s: %w", name, err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		content, err := root.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read ETS2 %s: %w", name, err)
		}
		files[name] = content
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return files, nil
}
