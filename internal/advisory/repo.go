package advisory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
	"github.com/typisttech/wpsecadv/internal/composer"
	"github.com/typisttech/wpsecadv/internal/packagist"
)

const (
	core       = "core.json"
	pluginsDir = "plugins"
	themesDir  = "themes"
)

// Repo reads the combined advisory arrays from disk.
type Repo struct {
	dir string
}

// NewRepo checks the directory containing the combined advisory arrays.
func NewRepo(dir string) (*Repo, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving advisories directory: %w", err)
	}

	err = snapshot.WithReadLock(abs, func() error {
		root, err := os.OpenRoot(abs)
		if err != nil {
			return fmt.Errorf("opening advisories directory: %w", err)
		}
		if err := root.Close(); err != nil {
			return fmt.Errorf("closing advisories directory: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("checking advisory snapshot: %w", err)
	}
	return &Repo{dir: abs}, nil
}

// MarshalAdvisoriesFor returns the JSON array for a Composer package.
// An error matching [fs.ErrNotExist] means the package has no advisories.
func (r *Repo) MarshalAdvisoriesFor(vendor, slug string) ([]byte, error) {
	if !composer.ValidNameSegment(vendor) || !composer.ValidNameSegment(slug) {
		return nil, fs.ErrNotExist
	}

	var b []byte
	err := snapshot.WithReadLock(r.dir, func() error {
		root, err := os.OpenRoot(r.dir)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("advisories directory %q is missing", r.dir)
		}
		if err != nil {
			return fmt.Errorf("opening advisories directory: %w", err)
		}
		defer root.Close()

		b, err = marshalAdvisoriesFor(root, vendor, slug)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("reading advisory snapshot: %w", err)
	}
	return b, nil
}

func marshalAdvisoriesFor(root *os.Root, vendor, slug string) ([]byte, error) {
	switch {
	case vendor == "wp-plugin" || vendor == "wpackagist-plugin":
		return read(root, pluginsDir, slug+".json")
	case vendor == "wp-theme" || vendor == "wpackagist-theme":
		return read(root, themesDir, slug+".json")
	case vendor == "wp-core" || packagist.IsCoreImplementation(vendor, slug):
		return read(root, core)
	default:
		b, err := read(root, themesDir, slug+".json")
		if errors.Is(err, fs.ErrNotExist) {
			return read(root, pluginsDir, slug+".json")
		}
		return b, err
	}
}

func read(root *os.Root, elem ...string) ([]byte, error) {
	p := filepath.Join(elem...)
	b, err := root.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("reading component advisories: %w", err)
	}
	return b, nil
}
