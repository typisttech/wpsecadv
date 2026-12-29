package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/wordfence"
	"github.com/typisttech/wpsecadv/internal/wordfence/vuln"
)

//go:generate go run . -data ../../../data -tmp ../../../.tmp

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	code, err := run(ctx, os.Args[1:], os.Stderr, slog.Default(), os.LookupEnv)
	stop()
	if code == 1 {
		slog.Error("Syncing Wordfence advisories", "error", err)
	}
	if code != 0 {
		os.Exit(code)
	}
}

func run(
	ctx context.Context,
	args []string,
	stderr io.Writer,
	logger *slog.Logger,
	lookupEnv func(string) (string, bool),
) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	flags := flag.NewFlagSet("wordfence", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "data", "Directory containing per-source advisories")
	tmp := flags.String("tmp", ".tmp", "Directory for staging snapshots on the destination filesystem")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, fmt.Errorf("parsing flags: %w", err)
	}

	var feed func(context.Context) (<-chan advisory.Record, <-chan error)
	if path, ok := lookupEnv("WORDFENCE_FEED_FILE"); ok {
		if path == "" {
			return 1, errors.New("WORDFENCE_FEED_FILE is set but empty")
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
		return 1, err
	}
	return 0, nil
}
