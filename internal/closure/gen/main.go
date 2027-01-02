// Command gen refreshes the closed plugin list for the next build.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/typisttech/wpsecadv/internal/composer"
)

const (
	dir          = "../../data/roots/closed"
	dst          = "plugins.txt"
	inventoryURL = "https://wp-packages.org/api/packages/wp-plugin/closed"
)

func main() {
	if len(os.Args) != 1 {
		log.Fatal("usage: go run ./gen")
	}
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, inventoryURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("prepare Roots request: %w", err)
	}
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch Roots closed plugins: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch Roots closed plugins: HTTP %d", resp.StatusCode)
	}

	var slugs []string
	if err := json.UnmarshalRead(resp.Body, &slugs); err != nil {
		return fmt.Errorf("decode Roots closed plugins: %w", err)
	}
	slugs = slices.DeleteFunc(slugs, func(slug string) bool {
		return !composer.ValidNameSegment(slug)
	})
	if len(slugs) == 0 {
		return errors.New("no valid plugin slugs in Roots response")
	}
	slices.Sort(slugs)
	slugs = slices.Compact(slugs)
	log.Printf("Generating %s with %d closed plugins", dst, len(slugs))

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create closure directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open closure directory: %w", err)
	}
	defer root.Close()
	stage := dst + "." + rand.Text() + ".tmp"
	defer root.Remove(stage)
	if err := root.WriteFile(stage, []byte(strings.Join(slugs, "\n")+"\n"), 0o600); err != nil {
		return fmt.Errorf("stage %s: %w", dst, err)
	}
	if err := root.Rename(stage, dst); err != nil {
		return fmt.Errorf("publish %s: %w", dst, err)
	}
	return nil
}
