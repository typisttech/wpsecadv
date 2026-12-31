package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
	"github.com/typisttech/wpsecadv/internal/composer"
	"github.com/typisttech/wpsecadv/internal/wordfence"
	"github.com/typisttech/wpsecadv/internal/wordfence/vuln"
	"golang.org/x/sync/errgroup"
)

//go:generate go run . -data ../../../data -tmp ../../../.tmp

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stderr, slog.Default(), os.LookupEnv))
}

func run(
	ctx context.Context,
	args []string,
	stderr io.Writer,
	logger *slog.Logger,
	lookupEnv func(string) (string, bool),
) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	flags := flag.NewFlagSet("wordfence", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "data", "Directory containing per-source advisories")
	tmp := flags.String("tmp", ".tmp", "Directory for staging temporary snapshots")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	var feed func(context.Context) (<-chan advisory.Record, <-chan error)
	if path, ok := lookupEnv("WORDFENCE_FEED_FILE"); ok {
		if path == "" {
			logger.Error("Syncing Wordfence advisories", "error", "WORDFENCE_FEED_FILE is set but empty")
			return 1
		}
		feed = func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
			return wordfence.ReadFile(ctx, logger, path)
		}
	} else {
		url, _ := lookupEnv("WORDFENCE_FEED_URL")
		if url == "" {
			url = vuln.FeedProduction
		}
		key, _ := lookupEnv("WORDFENCE_INTELLIGENCE_API_KEY")
		token := vuln.Token(key)

		feed = func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
			return wordfence.Fetch(ctx, logger, nil, url, token)
		}
	}

	if err := sync(ctx, logger, *data, *tmp, feed); err != nil {
		logger.Error("Syncing Wordfence advisories", "error", err)
		return 1
	}

	logger.Info("Done: Synced Wordfence advisories")
	return 0
}

func sync(
	ctx context.Context,
	logger *slog.Logger,
	dataDir, tmp string,
	feed func(context.Context) (<-chan advisory.Record, <-chan error),
) error {
	dst := filepath.Join(dataDir, "wordfence")
	err := snapshot.Replace(ctx, dst, tmp, func(ctx context.Context, stage *os.Root) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("before fetching Wordfence feed: %w", err)
		}

		g, fCtx := errgroup.WithContext(ctx)
		g.SetLimit(runtime.GOMAXPROCS(0) + 1) // Reserve one slot for the feed error.

		records, errs := feed(fCtx)
		g.Go(func() error {
			if err := <-errs; err != nil {
				return fmt.Errorf("fetching Wordfence feed: %w", err)
			}
			return nil
		})

		var count int
		for r := range records {
			if fCtx.Err() != nil {
				break
			}
			if skip(logger, r) {
				continue
			}
			g.Go(func() error {
				return writeAdvisory(stage, r)
			})
			count++
		}
		if err := g.Wait(); err != nil {
			return fmt.Errorf("staging Wordfence advisories: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("staging Wordfence advisories: %w", err)
		}
		if count == 0 {
			return errors.New("refusing to publish an empty Wordfence snapshot")
		}

		logger.Info("Staged Wordfence advisories", "count", count)
		return nil
	})
	if err != nil {
		return fmt.Errorf("syncing Wordfence advisories: %w", err)
	}
	return nil
}

func skip(logger *slog.Logger, r advisory.Record) bool {
	switch {
	case r.Kind == advisory.KindUnknown:
		logger.Warn("Skipping unknown kind record", "record", r)
	case r.Kind == advisory.KindWPMU:
		logger.Warn("Skipping WPMU record", "record", r)
	case !r.Advisory.Complete():
		logger.Warn("Skipping record with incomplete advisory data", "record", r)
	default:
		return false
	}
	return true
}

func writeAdvisory(stage *os.Root, r advisory.Record) error {
	dir, err := componentDir(r.Kind, r.Slug)
	if err != nil {
		return err
	}

	id := r.Advisory.Sources[0].ID
	if !filepath.IsLocal(id) || id == "." || strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("invalid Wordfence vulnerability ID %q", id)
	}

	if err := stage.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating component directory for Wordfence advisory %q: %w", r.Advisory.ID, err)
	}

	n := filepath.Join(dir, id+".json")
	f, err := stage.OpenFile(n, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("duplicate Wordfence vulnerability %q for %q: %w", id, r.Slug, err)
		}
		return fmt.Errorf("creating Wordfence advisory: %w", err)
	}
	defer f.Close()

	wErr := json.MarshalWrite(f, r.Advisory, jsontext.Multiline(true), jsontext.WithIndent("  "))
	if wErr == nil {
		_, wErr = f.WriteString("\n")
	}

	cErr := f.Close()
	if err := errors.Join(wErr, cErr); err != nil {
		return fmt.Errorf("writing Wordfence advisory %q: %w", f.Name(), err)
	}

	return nil
}

func componentDir(kind advisory.Kind, slug string) (string, error) {
	if kind == advisory.KindCore {
		return "core", nil
	}

	if !composer.ValidNameSegment(slug) {
		return "", fmt.Errorf("invalid component slug %q", slug)
	}

	switch kind {
	case advisory.KindPlugin:
		return filepath.Join("plugins", slug), nil
	case advisory.KindTheme:
		return filepath.Join("themes", slug), nil
	default:
		return "", fmt.Errorf("unsupported component kind %q", kind)
	}
}
