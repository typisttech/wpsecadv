// Package snapshot stages and replaces generated directories.
package snapshot

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rogpeppe/go-internal/lockedfile"
)

// WithLock coordinates generators that read or publish the same directory.
func WithLock(dir string, run func() error) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolving generation lock for %s: %w", dir, err)
	}

	unlock, err := lockedfile.MutexAt(abs + ".lock").Lock()
	if err != nil {
		return fmt.Errorf("acquiring generation lock for %s: %w", dir, err)
	}
	defer unlock()

	return run()
}

// Replace builds a snapshot before publishing it under a lock on its parent.
// The destination and [os.TempDir] must be on the same filesystem.
// Replace owns the staging root and closes it after publication.
func Replace(dir string, populate func(stage *os.Root) error) error {
	dirP, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolving final destination: %w", err)
	}
	parentP := filepath.Dir(dirP)
	if err := os.MkdirAll(parentP, 0o755); err != nil { // #nosec G301 -- Snapshot directories can be public.
		return fmt.Errorf("creating destination parent: %w", err)
	}

	tmpP, err := os.MkdirTemp("", "wpsecadv-*")
	if err != nil {
		return fmt.Errorf("creating temporary workspace: %w", err)
	}

	tmp, err := os.OpenRoot(tmpP)
	if err != nil {
		return fmt.Errorf("opening temporary workspace: %w", err)
	}
	defer tmp.Close()

	if err := tmp.Mkdir("stage", 0o755); err != nil { // #nosec G301 -- Published snapshots can be public.
		return fmt.Errorf("creating staging directory: %w", err)
	}

	stage, err := tmp.OpenRoot("stage")
	if err != nil {
		return fmt.Errorf("opening staging directory: %w", err)
	}
	defer stage.Close()

	if err := populate(stage); err != nil {
		return err
	}

	backupP := filepath.Join(tmp.Name(), "previous")

	return WithLock(parentP, func() error {
		dest, err := os.OpenRoot(dirP)
		if errors.Is(err, fs.ErrNotExist) {
			// First publication has no destination root or backup.
			if err := os.Rename(stage.Name(), dirP); err != nil {
				return fmt.Errorf("publishing snapshot: %w", err)
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("opening final destination: %w", err)
		}
		defer dest.Close()

		return publish(dest, stage, backupP)
	})
}

// publish restores the original directory if moving the staged snapshot fails.
func publish(dest, staged *os.Root, backupP string) error {
	if err := os.Rename(dest.Name(), backupP); err != nil {
		return fmt.Errorf("backing up original directory: %w", err)
	}

	if err := os.Rename(staged.Name(), dest.Name()); err != nil {
		err = fmt.Errorf("publishing snapshot: %w", err)
		if restoreErr := os.Rename(backupP, dest.Name()); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restoring snapshot from %s: %w", backupP, restoreErr))
		}
		return err
	}

	return nil
}
