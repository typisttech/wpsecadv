package snapshot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReplacePublishesSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Replace(t.Context(), dir, func(ctx context.Context, stage *os.Root) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return stage.WriteFile("core.json", []byte("[]"), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}

	assertLockFile(t, dir+".lock")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "core.json" {
		t.Fatalf("got %v, want only core.json", entries)
	}
	got, err := os.ReadFile(filepath.Join(dir, "core.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "[]" {
		t.Errorf("got %q, want []", got)
	}
}

func TestWithLockUsesSiblingFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "snapshot")
	otherDir := filepath.Join(t.TempDir(), "snapshot")

	err := WithLock(t.Context(), dir, func(ctx context.Context) error {
		assertLockFile(t, dir+".lock")
		return WithLock(ctx, otherDir, func(ctx context.Context) error {
			assertLockFile(t, otherDir+".lock")
			return ctx.Err()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := WithLock(t.Context(), dir, func(ctx context.Context) error { return ctx.Err() }); err != nil {
		t.Fatal(err)
	}
}

func TestPublishRestoresPreviousSnapshot(t *testing.T) {
	dir := t.TempDir()
	dest := t.TempDir()
	old := filepath.Join(dest, "old.json")
	if err := os.WriteFile(old, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := publish(t.Context(), dest, filepath.Join(dir, "missing"), filepath.Join(dir, "backup"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want missing stage", err)
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "[]" {
		t.Fatalf("restored snapshot = %q, %v, want []", got, err)
	}
}

func TestPublishCanceledBeforeBackup(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dest := t.TempDir()
	backup := filepath.Join(t.TempDir(), "backup")
	if err := publish(ctx, dest, t.TempDir(), backup); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected backup after cancellation: %v", err)
	}
}

func assertLockFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("%s is not a regular file", path)
	}
}

func TestReplaceSkipsCanceledPopulation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := Replace(ctx, t.TempDir(), func(ctx context.Context, _ *os.Root) error {
		t.Error("populate called after cancellation")
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestReplaceCanceledDuringPopulation(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.json")
	if err := os.WriteFile(old, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := Replace(ctx, dir, func(stageCtx context.Context, stage *os.Root) error {
		if err := stageCtx.Err(); err != nil {
			return err
		}
		if err := stage.WriteFile("new.json", []byte("[]"), 0o600); err != nil {
			return err
		}
		cancel()
		if !errors.Is(stageCtx.Err(), context.Canceled) {
			t.Error("populate did not observe cancellation")
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal(err)
	}
}

func TestWithLockAlreadyCanceled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing", "snapshot")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := WithLock(ctx, dir, func(ctx context.Context) error {
		t.Error("generator called after cancellation")
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestReplaceCanceledBeforeRename(t *testing.T) {
	root := t.TempDir()
	stage, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer stage.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, dir := range []string{filepath.Join(root, "missing"), t.TempDir()} {
		if err := replace(ctx, dir, stage.Name(), filepath.Join(root, "previous")); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want context.Canceled", err)
		}
	}
}

func TestReplaceFirstPublication(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "new", "snapshot")
	err := Replace(t.Context(), dest, func(ctx context.Context, stage *os.Root) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return stage.WriteFile("core.json", []byte("[]"), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "core.json")); err != nil || string(got) != "[]" {
		t.Fatalf("published snapshot = %q, %v, want []", got, err)
	}
}

func TestReplaceBacksUpNonDirectories(t *testing.T) {
	for _, kind := range []string{"file", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "snapshot")
			backup := filepath.Join(dir, "backup")
			if kind == "file" {
				if err := os.WriteFile(dest, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Symlink(t.TempDir(), dest); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(dest)
			if err != nil {
				t.Fatal(err)
			}
			if err := replace(t.Context(), dest, t.TempDir(), backup); err != nil {
				t.Fatal(err)
			}
			if info, err := os.Lstat(dest); err != nil || !info.IsDir() {
				t.Fatalf("expected published directory, got %v, %v", info, err)
			}
			if info, err := os.Lstat(backup); err != nil || !os.SameFile(before, info) {
				t.Fatalf("expected original %s at backup, got %v, %v", kind, info, err)
			}
		})
	}
}

// Cancel at the first context check after the backup appears.
type cancelOnBackup struct {
	context.Context
	backup string
	cancel context.CancelFunc
}

func (c cancelOnBackup) Err() error {
	if _, err := os.Lstat(c.backup); err == nil {
		c.cancel()
	}
	return c.Context.Err()
}

func TestPublishRestoresSnapshotOnCancellationAfterBackup(t *testing.T) {
	dest := t.TempDir()
	old := filepath.Join(dest, "old.json")
	if err := os.WriteFile(old, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := publish(cancelOnBackup{ctx, backup, cancel}, dest, t.TempDir(), backup)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "[]" {
		t.Fatalf("restored snapshot = %q, %v, want []", got, err)
	}
}
