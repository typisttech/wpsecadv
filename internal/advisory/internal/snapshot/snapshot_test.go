package snapshot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReplace_PublishesSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	workspace := t.TempDir()
	var run string
	err := Replace(t.Context(), dir, workspace, func(ctx context.Context, stage *os.Root) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("populating snapshot: %w", err)
		}
		run = filepath.Dir(stage.Name())
		if filepath.Dir(run) != workspace {
			t.Fatalf("workspace %q should be under %q", run, workspace)
		}
		return stage.WriteFile("core.json", []byte("[]"), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(run); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected workspace removal, got %v", err)
	}
	assertLockFile(t, dir+".lock")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "core.json" {
		t.Fatalf("got %v, want only core.json", entries)
	}
	assertEmptyArray(t, dir, "core.json")
}

func assertEmptyArray(t *testing.T, dir, name string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	got, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "[]" {
		t.Errorf("%s = %q, want []", name, got)
	}
}

func TestWithLock_UsesSiblingFile(t *testing.T) {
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

func TestWithReadLock_BlocksPublication(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "snapshot")
	workspace := t.TempDir()
	publish := func(ctx context.Context, name string) error {
		return Replace(ctx, dir, workspace, func(_ context.Context, stage *os.Root) error {
			return stage.WriteFile(name, []byte("[]"), 0o600)
		})
	}
	if err := publish(t.Context(), "old.json"); err != nil {
		t.Fatal(err)
	}

	// An existing reader must hold a shared lock for the entire callback,
	// preventing a concurrent publisher from renaming its snapshot.
	err := WithReadLock(dir, func() error {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		err := publish(ctx, "new.json")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("publication while reading = %v, want deadline exceeded", err)
		}
		assertEmptyArray(t, dir, "old.json")
		if _, err := os.Stat(filepath.Join(dir, "new.json")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("new snapshot visible before read completed: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := publish(ctx, "new.json"); err != nil {
		t.Fatalf("publication after reader exited: %v", err)
	}
	assertEmptyArray(t, dir, "new.json")
	if _, err := os.Stat(filepath.Join(dir, "old.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old snapshot remains after publication: %v", err)
	}
}

func TestWithReadLock_RetriesAfterFirstPublication(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "snapshot")
	workspace := t.TempDir()
	attempts := 0
	err := WithReadLock(dir, func() error {
		attempts++
		if attempts == 1 {
			err := Replace(t.Context(), dir, workspace, func(_ context.Context, stage *os.Root) error {
				return stage.WriteFile("core.json", []byte("[]"), 0o600)
			})
			if err != nil {
				t.Fatal(err)
			}
			return os.ErrNotExist
		}
		assertEmptyArray(t, dir, "core.json")
		return nil
	})
	if err != nil || attempts != 2 {
		t.Fatalf("got %d read attempts and %v, want two attempts and success", attempts, err)
	}
}

func TestPublish_RestoresPreviousSnapshot(t *testing.T) {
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
	assertEmptyArray(t, dest, "old.json")
}

func TestPublish_CanceledBeforeBackup(t *testing.T) {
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

func TestReplace_SkipsCanceledPopulation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := Replace(ctx, t.TempDir(), t.TempDir(), func(ctx context.Context, _ *os.Root) error {
		t.Error("populate called after cancellation")
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestReplace_CanceledDuringPopulation(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.json")
	if err := os.WriteFile(old, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := Replace(ctx, dir, t.TempDir(), func(stageCtx context.Context, stage *os.Root) error {
		if err := stageCtx.Err(); err != nil {
			return fmt.Errorf("populating snapshot: %w", err)
		}
		if err := stage.WriteFile("new.json", []byte("[]"), 0o600); err != nil {
			return fmt.Errorf("populating snapshot: %w", err)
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

func TestWithLock_AlreadyCanceled(t *testing.T) {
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

func TestReplace_CanceledBeforeRename(t *testing.T) {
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

func TestReplace_FirstPublication(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "new", "snapshot")
	err := Replace(t.Context(), dest, t.TempDir(), func(ctx context.Context, stage *os.Root) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("populating snapshot: %w", err)
		}
		return stage.WriteFile("core.json", []byte("[]"), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	assertEmptyArray(t, dest, "core.json")
}

//nolint:cyclop,gocyclo // Exercise both destination types with the same assertions.
func TestReplace_BacksUpNonDirectories(t *testing.T) {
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
	context.Context //nolint:containedctx // Override Err to cancel immediately after backup.

	backup string
	cancel context.CancelFunc
}

func (c cancelOnBackup) Err() error {
	if _, err := os.Lstat(c.backup); err == nil {
		c.cancel()
	}
	return c.Context.Err() //nolint:wrapcheck // Context.Err must return the exact sentinel.
}

func TestPublish_RestoresSnapshotOnCancellationAfterBackup(t *testing.T) {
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
	assertEmptyArray(t, dest, "old.json")
}
