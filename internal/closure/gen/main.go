// Command gen refreshes the closed plugin list for the next build.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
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

const (
	dst          = "closed_gen.go"
	batchSize    = 100
	inventoryURL = "https://wp-packages.org/api/packages/wp-plugin/closed"
	pluginsURL   = "https://api.wordpress.org/plugins/info/1.2/"
)

//go:embed closed.tmpl
var templateText string

var tmpl = template.Must(template.New(dst).Parse(templateText)) //nolint:gochecknoglobals

func main() {
	if len(os.Args) != 1 {
		log.Fatal("usage: go run ./gen")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	if err := run(context.Background(), client); err != nil {
		log.Fatalf("refresh closures: %q", err)
	}
}

func run(ctx context.Context, client *http.Client) error {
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
	closed, err := previousList(root)
	if err != nil {
		return err
	}
	slugs, err := candidates(ctx, client, closed)
	if err != nil {
		return err
	}
	unknown := 0
	for batch := range slices.Chunk(slugs, batchSize) {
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
		body, status, err := fetch(ctx, client, pluginsURL+"?"+query.Encode(), true)
		if err != nil {
			return err
		}
		n, err := observe(closed, batch, body, status)
		if err != nil {
			return err
		}
		unknown += n
	}
	if unknown == len(slugs) {
		return errors.New("no conclusive WordPress.org responses")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("before publication: %w", err)
	}
	log.Printf("%d candidates, %d closed, %d unknown", len(slugs), len(closed), unknown)
	return publish(root, closed)
}

// Read the latest list after acquiring the refresh lock.
func previousList(root *os.Root) (map[string]bool, error) {
	data, err := root.ReadFile(dst)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dst, err)
	}
	parts := strings.Split(string(data), "`")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid slug list in %s", dst)
	}
	closed := make(map[string]bool)
	for slug := range strings.FieldsSeq(parts[1]) {
		if !composer.ValidNameSegment(slug) {
			return nil, fmt.Errorf("invalid slug %q in %s", slug, dst)
		}
		closed[slug] = true
	}
	return closed, nil
}

func candidates(ctx context.Context, client *http.Client, closed map[string]bool) ([]string, error) {
	data, _, err := fetch(ctx, client, inventoryURL, false)
	if err != nil {
		return nil, err
	}
	var slugs []string
	if err := json.Unmarshal(data, &slugs); err != nil {
		return nil, fmt.Errorf("decode inventory: %w", err)
	}
	unique := make(map[string]bool, len(slugs))
	for _, slug := range slugs {
		if !composer.ValidNameSegment(slug) {
			continue
		}
		unique[slug] = true
	}
	if len(unique) == 0 {
		return nil, errors.New("empty or invalid inventory")
	}
	maps.Copy(unique, closed)
	return slices.Sorted(maps.Keys(unique)), nil
}

func publish(root *os.Root, closed map[string]bool) error {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, slices.Sorted(maps.Keys(closed))); err != nil {
		return fmt.Errorf("generate %s: %w", dst, err)
	}
	stage := dst + "." + rand.Text() + ".tmp"
	defer root.Remove(stage)
	if err := root.WriteFile(stage, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("stage %s: %w", dst, err)
	}
	if err := root.Rename(stage, dst); err != nil {
		return fmt.Errorf("publish %s: %w", dst, err)
	}
	return nil
}
