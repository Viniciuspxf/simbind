package config

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const backupPrefix = "snapshot-"
const pendingPrefix = ".pending-"
const snapshotFile = "snapshot.json"

// FileBackupStore keeps each snapshot in a separate directory under Directory.
type FileBackupStore struct {
	Directory string
}

func (s FileBackupStore) Store(ctx context.Context, snapshot Snapshot) (BackupID, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := validateSnapshot(snapshot); err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return "", err
	}

	pending, err := os.MkdirTemp(s.Directory, pendingPrefix)
	if err != nil {
		return "", err
	}
	defer os.Remove(pending)
	pendingFile := filepath.Join(pending, snapshotFile)
	defer os.Remove(pendingFile)

	if err := writeSnapshot(pendingFile, snapshot); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	id := backupPrefix + strings.TrimPrefix(filepath.Base(pending), pendingPrefix)
	// Publish the complete snapshot only after the file is closed.
	if err := os.Rename(pending, filepath.Join(s.Directory, id)); err != nil {
		return "", err
	}
	return BackupID(id), nil
}

func writeSnapshot(path string, snapshot Snapshot) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(snapshot); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func (s FileBackupStore) Load(ctx context.Context, id BackupID) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := string(id)
	nonce, ok := strings.CutPrefix(name, backupPrefix)
	if !ok || nonce == "" || strings.ContainsAny(nonce, "/\\:\x00") {
		return nil, fmt.Errorf("invalid backup ID %q", id)
	}
	data, err := os.ReadFile(filepath.Join(s.Directory, name, snapshotFile))
	if err != nil {
		return nil, err
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if err := validateSnapshot(snapshot); err != nil {
		return nil, err
	}
	return snapshot, ctx.Err()
}
