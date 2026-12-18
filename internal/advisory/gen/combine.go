package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
)

const core = "core"

type input struct {
	advisory advisory.Advisory
	path     string
}

// catalog maps an output path to its advisories indexed by advisory ID.
type catalog map[string]map[string]input

func combine(data, out string) error {
	// #nosec G301 -- The server needs access to the combined advisory directory.
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return fmt.Errorf("creating output parent: %w", err)
	}

	err := snapshot.WithLock(out, func() error {
		reports := catalog{"core.json": {}}
		if err := snapshot.WithLock(data, func() error {
			return reports.load(data)
		}); err != nil {
			return fmt.Errorf("loading advisory sources: %w", err)
		}

		return reports.write(out)
	})
	if err != nil {
		return fmt.Errorf("combining advisories: %w", err)
	}
	return nil
}

func (c catalog) write(out string) error {
	if err := os.RemoveAll(out); err != nil {
		return fmt.Errorf("clearing previous output: %w", err)
	}
	if err := c.writeFiles(out); err != nil {
		return errors.Join(err, os.RemoveAll(out))
	}
	return nil
}

func (c catalog) writeFiles(out string) error {
	// #nosec G301 -- Served by the nonroot container user.
	if err := os.MkdirAll(out, 0o755); err != nil {
		return fmt.Errorf("creating advisory output: %w", err)
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		return fmt.Errorf("opening advisory output: %w", err)
	}
	defer root.Close()

	for _, component := range slices.Sorted(maps.Keys(c)) {
		if err := writeComponent(root, component, c[component]); err != nil {
			return err
		}
	}
	return nil
}

func (c catalog) load(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("opening advisory sources: %w", err)
	}
	defer root.Close()

	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}

		component, err := outputPath(name, d)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Join(dir, name), err)
		}
		if component == "" {
			return nil
		}
		return c.add(root, name, component)
	})
	if err != nil {
		return fmt.Errorf("reading advisory sources under %s: %w", dir, err)
	}
	return nil
}

func (c catalog) add(root *os.Root, name, component string) error {
	fullPath := filepath.Join(root.Name(), name)
	f, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("opening %s: %w", fullPath, err)
	}
	defer f.Close()

	var adv advisory.Advisory
	if err := json.UnmarshalRead(f, &adv, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("decoding %s: %w", fullPath, err)
	}
	if !adv.Complete() {
		return fmt.Errorf("%s: incomplete advisory", fullPath)
	}

	entries := c[component]
	if entries == nil {
		entries = make(map[string]input)
		c[component] = entries
	}
	if prev, ok := entries[adv.ID]; ok {
		return fmt.Errorf("duplicate advisory %q for %s in %s and %s", adv.ID, component, prev.path, fullPath)
	}
	entries[adv.ID] = input{advisory: adv, path: fullPath}
	return nil
}

func outputPath(name string, d fs.DirEntry) (string, error) { //nolint:cyclop,gocyclo
	parts := strings.Split(name, "/")
	switch len(parts) {
	case 1:
		if d.IsDir() {
			return "", nil
		}
	case 2:
		if d.IsDir() && slices.Contains([]string{core, "plugins", "themes"}, parts[1]) {
			return "", nil
		}
	case 3:
		if parts[1] == core && isAdvisoryFile(d) {
			return "core.json", nil
		}
		if parts[1] != core && d.IsDir() && advisory.ValidNameSegment(parts[2]) {
			return "", nil
		}
	case 4:
		if parts[1] != core && isAdvisoryFile(d) {
			return path.Join(parts[1], parts[2]+".json"), nil
		}
	}
	return "", errors.New("invalid advisory layout")
}

func isAdvisoryFile(d fs.DirEntry) bool {
	id, ok := strings.CutSuffix(d.Name(), ".json")
	return ok && id != "" && id != "." && id != ".." && !strings.ContainsRune(id, '\\') && d.Type().IsRegular()
}

func writeComponent(root *os.Root, file string, entries map[string]input) error {
	advisories := make([]advisory.Advisory, 0, len(entries))
	for _, id := range slices.Sorted(maps.Keys(entries)) {
		advisories = append(advisories, entries[id].advisory)
	}
	// #nosec G301 -- Served by the nonroot container user.
	if err := root.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("creating component directory: %w", err)
	}
	// #nosec G302 -- Advisory arrays are public.
	f, err := root.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("creating component advisory array: %w", err)
	}
	if err := errors.Join(json.MarshalWrite(f, advisories), f.Close()); err != nil {
		return fmt.Errorf("writing component advisory array %s: %w", f.Name(), err)
	}
	return nil
}
