package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
)

func combine(ctx context.Context, data, out string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before loading advisories: %w", err)
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		return fmt.Errorf("opening advisory sources: %w", err)
	}
	defer root.Close()

	core, err := fs.Glob(root.FS(), "*/core/*.json")
	if err != nil {
		return fmt.Errorf("matching core advisories: %w", err)
	}
	components := map[string][]string{"core": core}
	for _, k := range []string{"plugins", "themes"} {
		ns, err := fs.Glob(root.FS(), "*/"+k+"/*/*.json")
		if err != nil {
			return fmt.Errorf("matching %s: %w", k, err)
		}

		for _, n := range ns {
			s := path.Base(path.Dir(n))
			if !advisory.ValidNameSegment(s) {
				continue
			}
			component := path.Join(k, s)
			components[component] = append(components[component], n)
		}
	}

	return snapshot.Replace(ctx, out, func(ctx context.Context, stage *os.Root) error {
		for component, files := range components {
			if err := writeComponent(ctx, root, stage, component, files); err != nil {
				return fmt.Errorf("combining %s from %s: %w", component, data, err)
			}
		}
		return nil
	})
}

func writeComponent(ctx context.Context, src, dest *os.Root, component string, files []string) error {
	advs := make([]advisory.Advisory, 0, len(files))
	seen := make(map[string]string, len(files))

	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("loading advisories: %w", err)
		}

		info, err := src.Lstat(f)
		if err != nil {
			return fmt.Errorf("checking %s: %w", f, err)
		}
		if !info.Mode().IsRegular() {
			continue
		}

		b, err := src.ReadFile(f)
		if err != nil {
			return fmt.Errorf("reading %s: %w", f, err)
		}
		var adv advisory.Advisory
		if err := json.Unmarshal(b, &adv, json.RejectUnknownMembers(true)); err != nil {
			return fmt.Errorf("unmarshalling %s: %w", f, err)
		}

		if prev, ok := seen[adv.ID]; ok {
			return fmt.Errorf("duplicate advisory %q in %s and %s", adv.ID, prev, f)
		}
		seen[adv.ID] = f

		advs = append(advs, adv)
	}
	if len(advs) == 0 {
		return nil
	}

	out := component + ".json"

	if err := dest.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return fmt.Errorf("creating component directory: %w", err)
	}

	o, err := dest.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("creating component advisory JSON: %w", err)
	}

	if err := errors.Join(json.MarshalWrite(o, advs), o.Close()); err != nil {
		return fmt.Errorf("writing component advisory JSON %s: %w", o.Name(), err)
	}
	return nil
}
