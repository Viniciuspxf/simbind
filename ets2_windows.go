package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/Viniciuspxf/simbind/internal/ets2"
)

func runETS2(ctx context.Context, out io.Writer, args []string) error {
	if len(args) != 2 || args[0] != "read" {
		return fmt.Errorf("use simbind ets2 read <profile-directory>")
	}
	files, err := (ets2.Profile{Directory: args[1]}).Read(ctx)
	if err != nil {
		return err
	}
	definitions, err := ets2.ParseControls(files[ets2.ControlsFile])
	if err != nil {
		return fmt.Errorf("parse ETS2 %s: %w", ets2.ControlsFile, err)
	}
	report := struct {
		Files       []string          `json:"files"`
		Definitions []ets2.Definition `json:"definitions"`
	}{slices.Sorted(maps.Keys(files)), definitions}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}
