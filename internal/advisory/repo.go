package advisory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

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
	root *os.Root
}

// NewRepo opens the directory containing the combined advisory arrays.
func NewRepo(dir string) (*Repo, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opening advisories directory: %w", err)
	}

	return &Repo{root: root}, nil
}

func (r *Repo) Close() error {
	if err := r.root.Close(); err != nil {
		return fmt.Errorf("closing advisories directory: %w", err)
	}
	return nil
}

// MarshalAdvisoriesFor returns the JSON array for a Composer package.
// An error matching [fs.ErrNotExist] means the package has no advisories.
//
//nolint:cyclop // Keep vendor routing and fallback order together.
func (r *Repo) MarshalAdvisoriesFor(vendor, slug string) ([]byte, error) {
	if !composer.ValidNameSegment(vendor) || !composer.ValidNameSegment(slug) {
		return nil, fs.ErrNotExist
	}

	switch {
	case vendor == "wp-plugin" || vendor == "wpackagist-plugin":
		return r.read(pluginsDir, slug+".json")
	case vendor == "wp-theme" || vendor == "wpackagist-theme":
		return r.read(themesDir, slug+".json")
	case vendor == "wp-core" || packagist.IsCoreImplementation(vendor, slug):
		return r.read(core)
	default:
		b, err := r.read(filepath.Join(themesDir, slug+".json"))
		if errors.Is(err, fs.ErrNotExist) {
			return r.read(pluginsDir, slug+".json")
		}
		return b, err
	}
}

func (r *Repo) read(elem ...string) ([]byte, error) {
	p := filepath.Join(elem...)
	b, err := r.root.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("reading component advisories: %w", err)
	}
	return b, nil
}
