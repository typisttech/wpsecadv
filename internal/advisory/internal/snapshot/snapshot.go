// Package snapshot stages and replaces generated directories.
package snapshot

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rogpeppe/go-internal/lockedfile"
)

// WithLock coordinates writes to the same directory.
func WithLock(ctx context.Context, dir string, run func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before acquiring lock: %w", err)
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolving lock for %q: %w", dir, err)
	}

	unlock, err := acquire(ctx, abs+".lock")
	if err != nil {
		return fmt.Errorf("acquiring lock for %q: %w", dir, err)
	}
	defer unlock()

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before running generator for %q: %w", dir, err)
	}

	return run(ctx)
}

// WithReadLock reads under the snapshot's shared lock. Static snapshots
// without a lock file can be read without write access to the parent directory.
// It may call read again if a writer creates the lock during the first read.
func WithReadLock(dir string, read func() error) error {
	path := dir + ".lock"
	lock, err := lockedfile.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		readErr := read()
		// A first publication may have created the lock while we were reading.
		lock, err = lockedfile.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			return readErr
		}
	}
	if err != nil {
		return fmt.Errorf("acquiring read lock for %q: %w", dir, err)
	}
	defer lock.Close()
	return read()
}

func acquire(ctx context.Context, path string) (func(), error) {
	type result struct {
		unlock func()
		err    error
	}
	ready := make(chan result)

	go func() {
		unlock, err := lockedfile.MutexAt(path).Lock()
		select {
		case ready <- result{unlock, err}:
		case <-ctx.Done():
			if err == nil {
				unlock()
			}
		}
	}()

	select {
	case r := <-ready:
		return r.unlock, r.err
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for lock: %w", ctx.Err())
	}
}

// Replace builds a snapshot, then locks the destination to publish it.
func Replace( //nolint:cyclop,gocyclo
	ctx context.Context,
	dir, workspace string,
	populate func(ctx context.Context, stage *os.Root) error,
) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before staging snapshot: %w", err)
	}

	dirP, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolving final destination: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dirP), 0o750); err != nil {
		return fmt.Errorf("creating destination parent: %w", err)
	}

	if err := os.MkdirAll(workspace, 0o750); err != nil {
		return fmt.Errorf("creating temporary directory: %w", err)
	}

	tmpP, err := os.MkdirTemp(workspace, "run-*")
	if err != nil {
		return fmt.Errorf("creating temporary workspace: %w", err)
	}

	// Keep the original snapshot available if rollback fails.
	backupP := filepath.Join(tmpP, "backup")
	published := false
	defer func() {
		if _, err := os.Lstat(backupP); published || errors.Is(err, fs.ErrNotExist) {
			_ = os.RemoveAll(tmpP)
		}
	}()

	tmp, err := os.OpenRoot(tmpP)
	if err != nil {
		return fmt.Errorf("opening temporary workspace: %w", err)
	}
	defer tmp.Close()

	if err := tmp.Mkdir("stage", 0o755); err != nil {
		return fmt.Errorf("creating stage directory: %w", err)
	}
	stage, err := tmp.OpenRoot("stage")
	if err != nil {
		return fmt.Errorf("opening stage directory: %w", err)
	}
	defer stage.Close()

	if err := populate(ctx, stage); err != nil {
		return err
	}

	err = WithLock(ctx, dirP, func(ctx context.Context) error {
		return replace(ctx, dirP, stage.Name(), backupP)
	})
	published = err == nil
	return err
}

func replace(ctx context.Context, dest, src, backup string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before publishing snapshot: %w", err)
	}

	_, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		// First publication has no destination.
		if err := os.Rename(src, dest); err != nil {
			return fmt.Errorf("publishing snapshot: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking final destination: %w", err)
	}

	return publish(ctx, dest, src, backup)
}

func publish(ctx context.Context, dest, staged, backup string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before backing up original directory: %w", err)
	}

	if err := os.Rename(dest, backup); err != nil {
		return fmt.Errorf("backing up original directory: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return restore(dest, backup, fmt.Errorf("before publishing snapshot: %w", err))
	}
	if err := os.Rename(staged, dest); err != nil {
		return restore(dest, backup, fmt.Errorf("publishing snapshot: %w", err))
	}
	return nil
}

func restore(dest, backup string, cause error) error {
	if err := os.Rename(backup, dest); err != nil {
		return errors.Join(cause, fmt.Errorf("restoring snapshot from %q: %w", backup, err))
	}
	return cause
}
