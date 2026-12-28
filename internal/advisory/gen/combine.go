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
	"runtime"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
	"github.com/typisttech/wpsecadv/internal/composer"
	"golang.org/x/sync/errgroup"
)

func combine(ctx context.Context, data, out, tmp string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before loading advisories: %w", err)
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		return fmt.Errorf("opening advisory sources: %w", err)
	}
	defer root.Close()

	components, err := discover(root)
	if err != nil {
		return err
	}

	err = snapshot.Replace(ctx, out, tmp, func(ctx context.Context, stage *os.Root) error {
		g, groupCtx := errgroup.WithContext(ctx)
		g.SetLimit(runtime.GOMAXPROCS(0))

		for component, files := range components {
			if groupCtx.Err() != nil {
				break
			}
			g.Go(func() error {
				if err := writeComponent(groupCtx, root, stage, component, files); err != nil {
					return fmt.Errorf("combining %s from %s: %w", component, data, err)
				}
				return nil
			})
		}

		if err := g.Wait(); err != nil {
			return fmt.Errorf("staging combined advisories: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("staging combined advisories: %w", err)
		}

		return checkStagedAdvisories(stage)
	})
	if err != nil {
		return fmt.Errorf("combining advisories: %w", err)
	}
	return nil
}

func checkStagedAdvisories(stage *os.Root) error {
	for _, pattern := range []string{"*.json", "*/*.json"} {
		files, err := fs.Glob(stage.FS(), pattern)
		if err != nil {
			return fmt.Errorf("checking staged advisories: %w", err)
		}
		if len(files) > 0 {
			return nil
		}
	}
	return errors.New("refusing to publish an empty advisory snapshot")
}

func discover(r *os.Root) (map[string][]string, error) {
	cs := make(map[string][]string)

	core, err := fs.Glob(r.FS(), "*/core/*.json")
	if err != nil {
		return nil, fmt.Errorf("matching core advisories: %w", err)
	}
	cs["core"] = core

	for _, k := range []string{"plugins", "themes"} {
		ns, err := fs.Glob(r.FS(), "*/"+k+"/*/*.json")
		if err != nil {
			return nil, fmt.Errorf("matching %s: %w", k, err)
		}

		for _, n := range ns {
			s := path.Base(path.Dir(n))
			if !composer.ValidNameSegment(s) {
				continue
			}
			c := path.Join(k, s)
			cs[c] = append(cs[c], n)
		}
	}
	return cs, nil
}

func writeComponent( //nolint:cyclop,gocyclo
	ctx context.Context,
	src, dest *os.Root,
	component string,
	files []string,
) error {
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

		if !adv.Complete() {
			return fmt.Errorf("%s: incomplete advisory", f)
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
