// Command closures refreshes the closure snapshot for the next build.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/rogpeppe/go-internal/lockedfile"
	"github.com/typisttech/wpsecadv/internal/closure"
	"github.com/typisttech/wpsecadv/internal/composer"
)

const filename = "snapshot.json"

func main() {
	if err := run(); err != nil {
		log.Fatalf("refresh closures: %q", err)
	}
}

func run() error {
	const dir = "internal/closure"
	unlock, err := lockedfile.MutexAt(dir + ".lock").Lock()
	if err != nil {
		return fmt.Errorf("lock closures: %w", err)
	}
	defer unlock()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open closures: %w", err)
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	return refresh(
		ctx,
		root,
		&http.Client{Timeout: 30 * time.Second},
		closure.Inventory,
		closure.Source,
		time.Now().UTC().Truncate(time.Second),
	)
}

func refresh(ctx context.Context, root *os.Root, client *http.Client, inventory, source string, now time.Time) error {
	data, err := root.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("read previous snapshot: %w", err)
	}
	s, err := closure.Parse(data)
	if err != nil {
		return fmt.Errorf("previous snapshot: %w", err)
	}
	slugs, err := candidates(ctx, client, inventory, &s)
	if err != nil {
		return err
	}
	s.Checked = now
	s.Candidates = len(slugs)
	s.Unknown = 0
	for batch := range slices.Chunk(slugs, 100) {
		if batch[0] != slugs[0] {
			if err := wait(ctx, time.Second); err != nil {
				return err
			}
		}
		query := url.Values{
			"action":                    {"plugin_information"},
			"request[slugs]":            {strings.Join(batch, ",")},
			"request[fields][sections]": {"0"},
		}
		body, status, err := fetch(ctx, client, source+"?"+query.Encode(), true)
		if err != nil {
			return err
		}
		if err := observe(&s, batch, body, status); err != nil {
			return err
		}
	}
	if s.Unknown == s.Candidates {
		return errors.New("no conclusive WordPress.org responses")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before publication: %w", err)
	}
	return publish(root, s)
}

func candidates(ctx context.Context, client *http.Client, inventory string, s *closure.Snapshot) ([]string, error) {
	data, _, err := fetch(ctx, client, inventory, false)
	if err != nil {
		return nil, err
	}
	var slugs []string
	if err := json.Unmarshal(data, &slugs); err != nil {
		return nil, fmt.Errorf("decode inventory: %w", err)
	}
	unique := make(map[string]bool, len(slugs))
	s.Excluded = 0
	for _, slug := range slugs {
		if !composer.ValidNameSegment(slug) {
			s.Excluded++
			continue
		}
		unique[slug] = true
	}
	if len(unique) == 0 {
		return nil, errors.New("empty or invalid inventory")
	}
	for slug := range s.Closed {
		unique[slug] = true
	}
	return slices.Sorted(maps.Keys(unique)), nil
}

func publish(root *os.Root, s closure.Snapshot) error {
	data, err := json.Marshal(s, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("encode closures: %w", err)
	}
	if _, err := closure.Parse(data); err != nil {
		return fmt.Errorf("new snapshot: %w", err)
	}
	stage := filename + "." + rand.Text() + ".tmp"
	f, err := root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create staging file: %w", err)
	}
	defer root.Remove(stage)
	_, err = f.Write(append(data, '\n'))
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("stage closures: %w", err)
	}
	if err := root.Rename(stage, filename); err != nil {
		return fmt.Errorf("publish closures: %w", err)
	}
	log.Printf("%d candidates, %d closed, %d unknown, %d excluded", s.Candidates, len(s.Closed), s.Unknown, s.Excluded)
	return nil
}
