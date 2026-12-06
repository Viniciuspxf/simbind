package config

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"testing"
)

type readerFunc func(context.Context) (Snapshot, error)

func (read readerFunc) Read(ctx context.Context) (Snapshot, error) {
	return read(ctx)
}

type writerFunc func(context.Context, Snapshot) error

func (write writerFunc) Write(ctx context.Context, next Snapshot) error {
	return write(ctx, next)
}

type failingBackup struct{ err error }

func (backup failingBackup) Store(context.Context, Snapshot) (BackupID, error) {
	return "", backup.err
}

func (backup failingBackup) Load(context.Context, BackupID) (Snapshot, error) {
	return nil, backup.err
}

func TestSaveBacksUpEveryPreviousConfiguration(t *testing.T) {
	ctx := context.Background()
	store := FileBackupStore{Directory: t.TempDir()}
	initial := Snapshot{"controls.sii": []byte{0xff, 0x00}, "settings.txt": []byte("initial")}
	current := initial
	writes := 0
	editor := NewEditor(readerFunc(func(context.Context) (Snapshot, error) {
		return current, nil
	}), writerFunc(func(_ context.Context, next Snapshot) error {
		writes++
		current = next
		return nil
	}), store)

	id, err := editor.Save(ctx, initial)
	if err != nil || id != "" || writes != 0 {
		t.Fatalf("unchanged save = %q, %v, writes = %d", id, err, writes)
	}

	second := Snapshot{"controls.sii": []byte("second")}
	firstID, err := editor.Save(ctx, second)
	if err != nil || firstID == "" || writes != 1 {
		t.Fatalf("first save = %q, %v, writes = %d", firstID, err, writes)
	}
	third := Snapshot{"controls.sii": []byte("third")}
	secondID, err := editor.Save(ctx, third)
	if err != nil || secondID == "" || secondID == firstID || writes != 2 {
		t.Fatalf("second save = %q, %v, writes = %d", secondID, err, writes)
	}

	for id, want := range map[BackupID]Snapshot{firstID: initial, secondID: second} {
		got, err := store.Load(ctx, id)
		if err != nil || !maps.EqualFunc(got, want, bytes.Equal) {
			t.Fatalf("backup %q = %#v, %v, want %#v", id, got, err, want)
		}
	}
}

func TestSaveStopsWhenBackupFails(t *testing.T) {
	backupError := errors.New("disk full")
	editor := NewEditor(readerFunc(func(context.Context) (Snapshot, error) {
		return Snapshot{"controls": []byte("old")}, nil
	}), writerFunc(func(context.Context, Snapshot) error {
		t.Fatal("writer called before a backup was saved")
		return nil
	}), failingBackup{err: backupError})

	id, err := editor.Save(context.Background(), Snapshot{"controls": []byte("new")})
	if !errors.Is(err, backupError) || id != "" {
		t.Fatalf("save with failed backup = %q, %v", id, err)
	}
}

func TestSaveRetainsBackupWhenWriteFails(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	backup := FileBackupStore{Directory: dir}
	writeError := errors.New("game file is locked")
	old := Snapshot{"controls": []byte("old"), "settings": []byte("settings")}
	editor := NewEditor(readerFunc(func(context.Context) (Snapshot, error) {
		return old, nil
	}), writerFunc(func(context.Context, Snapshot) error {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("expected a published backup before writing, got %v, %v", entries, err)
		}
		loaded, err := backup.Load(ctx, BackupID(entries[0].Name()))
		if err != nil || !maps.EqualFunc(loaded, old, bytes.Equal) {
			t.Fatalf("backup before write = %#v, %v", loaded, err)
		}
		return writeError
	}), backup)

	id, err := editor.Save(ctx, Snapshot{"controls": []byte("new")})
	if !errors.Is(err, writeError) || id == "" {
		t.Fatalf("failed write = %q, %v", id, err)
	}
	if got, err := backup.Load(ctx, id); err != nil || !maps.EqualFunc(got, old, bytes.Equal) {
		t.Fatalf("retained backup = %#v, %v", got, err)
	}
}
