// Package config defines configuration snapshots and the save workflow shared
// by game adapters.
package config

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"strings"
	"sync"
)

// Snapshot holds the complete set of files managed by one game adapter.
// Keys are slash-separated paths relative to the adapter's configuration root.
// Values hold the original file bytes.
type Snapshot map[string][]byte

// Reader loads the complete set of current configuration files.
type Reader interface {
	Read(ctx context.Context) (Snapshot, error)
}

// Writer applies a complete replacement of the managed configuration files.
// The adapter handles staging and recovery if a multi-file write fails.
type Writer interface {
	Write(ctx context.Context, next Snapshot) error
}

// BackupID identifies a saved configuration snapshot.
type BackupID string

// BackupStore persists snapshots independently of the game configuration.
type BackupStore interface {
	Store(ctx context.Context, snapshot Snapshot) (BackupID, error)
	Load(ctx context.Context, id BackupID) (Snapshot, error)
}

// Editor coordinates saves for one game configuration. Saves through the same
// Editor are serialized. Use one Editor per configuration root.
type Editor struct {
	mu      sync.Mutex
	reader  Reader
	writer  Writer
	backups BackupStore
}

func NewEditor(reader Reader, writer Writer, backups BackupStore) *Editor {
	return &Editor{reader: reader, writer: writer, backups: backups}
}

// Save stores the previous configuration before asking the Writer to apply the
// new snapshot. An unchanged configuration returns an empty ID. On a write
// error, the returned ID identifies the retained backup.
func (e *Editor) Save(ctx context.Context, next Snapshot) (BackupID, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := validateSnapshot(next); err != nil {
		return "", fmt.Errorf("invalid new configuration: %w", err)
	}
	current, err := e.reader.Read(ctx)
	if err != nil {
		return "", fmt.Errorf("read current configuration: %w", err)
	}
	if err := validateSnapshot(current); err != nil {
		return "", fmt.Errorf("invalid current configuration: %w", err)
	}
	if maps.EqualFunc(current, next, bytes.Equal) {
		return "", nil
	}

	id, err := e.backups.Store(ctx, current)
	if err != nil {
		return "", fmt.Errorf("back up current configuration: %w", err)
	}
	if id == "" {
		return "", fmt.Errorf("backup store returned an empty snapshot ID")
	}
	if err := ctx.Err(); err != nil {
		return id, err
	}
	if err := e.writer.Write(ctx, next); err != nil {
		return id, fmt.Errorf("write configuration: %w", err)
	}
	return id, nil
}

func validateSnapshot(snapshot Snapshot) error {
	for name := range snapshot {
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") {
			return fmt.Errorf("invalid configuration path %q", name)
		}
	}
	return nil
}
