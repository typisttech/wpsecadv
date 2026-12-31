// Command gen refreshes the closure snapshot for the next build.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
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
	"text/template"
	"time"

	"github.com/rogpeppe/go-internal/lockedfile"
	"github.com/typisttech/wpsecadv/internal/composer"
)

const dst = "closed_gen.go"

//go:embed closed.tmpl
var templateText string

var tmpl = template.Must(template.New(dst).Parse(templateText)) //nolint:gochecknoglobals

func main() {
	client := &http.Client{Timeout: 30 * time.Second}
	if err := run(context.Background(), client, Inventory, Source); err != nil {
		log.Fatalf("refresh closures: %q", err)
	}
}

func run(ctx context.Context, client *http.Client, inventory, source string) error {
	unlock, err := lockedfile.MutexAt("../closure.lock").Lock()
	if err != nil {
		return fmt.Errorf("lock closures: %w", err)
	}
	defer unlock()
	root, err := os.OpenRoot(".")
	if err != nil {
		return fmt.Errorf("open closures: %w", err)
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	now := time.Now().UTC().Truncate(time.Second)
	data, err := root.ReadFile(dst)
	if err != nil {
		return fmt.Errorf("read previous snapshot: %w", err)
	}
	s, err := readSnapshot(data)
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

func candidates(ctx context.Context, client *http.Client, inventory string, s *Snapshot) ([]string, error) {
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

// Read the file under the publication lock so a concurrent refresh cannot
// overwrite a newer observation with one compiled into the generator.
func readSnapshot(src []byte) (Snapshot, error) {
	_, data, ok := bytes.Cut(src, []byte("const SnapshotJSON = `"))
	if !ok {
		return Snapshot{}, errors.New("missing closure snapshot")
	}
	data, ok = bytes.CutSuffix(bytes.TrimSpace(data), []byte("`"))
	if !ok {
		return Snapshot{}, errors.New("incomplete closure snapshot")
	}
	return Parse(data)
}

func publish(root *os.Root, s Snapshot) error {
	data, err := json.Marshal(s, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("encode closures: %w", err)
	}
	// Backticks end raw strings. Go rejects a byte order mark inside source.
	data = bytes.ReplaceAll(data, []byte("`"), []byte(`\u0060`))
	data = bytes.ReplaceAll(data, []byte("\uFEFF"), []byte(`\uFEFF`))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct {
		Slugs []string
		JSON  string
	}{slices.Sorted(maps.Keys(s.Closed)), string(data)}); err != nil {
		return fmt.Errorf("generate %s: %w", dst, err)
	}
	if _, err := readSnapshot(buf.Bytes()); err != nil {
		return fmt.Errorf("generated snapshot: %w", err)
	}
	stage := dst + "." + rand.Text() + ".tmp"
	f, err := root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create staging file: %w", err)
	}
	defer root.Remove(stage)
	_, err = f.Write(buf.Bytes())
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("stage closures: %w", err)
	}
	if err := root.Rename(stage, dst); err != nil {
		return fmt.Errorf("publish closures: %w", err)
	}
	log.Printf("%d candidates, %d closed, %d unknown, %d excluded", s.Candidates, len(s.Closed), s.Unknown, s.Excluded)
	return nil
}
