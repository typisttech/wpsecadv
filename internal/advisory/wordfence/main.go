package main

import (
	"context"
	"errors"
	"flag"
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
	if err := run(); err != nil {
		slog.Error("Syncing Wordfence advisories", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	data := flag.String("data", "data", "Directory containing per-source advisories")
	tmp := flag.String("tmp", ".tmp", "Directory for staging snapshots on the destination filesystem")
	flag.Parse()

	logger := slog.Default()
	var feed func(context.Context) (<-chan advisory.Record, <-chan error)
	if path, ok := os.LookupEnv("WORDFENCE_FEED_FILE"); ok {
		if path == "" {
			return errors.New("WORDFENCE_FEED_FILE is set but empty")
		}
		feed = func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
			return wordfence.ReadFile(ctx, logger, path)
		}
	} else {
		url := os.Getenv("WORDFENCE_FEED_URL")
		if url == "" {
			url = vuln.FeedProduction
		}
		token := vuln.Token(os.Getenv("WORDFENCE_INTELLIGENCE_API_KEY"))

		feed = func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
			return wordfence.Fetch(ctx, logger, nil, url, token)
		}
	}

	return sync(ctx, logger, *data, *tmp, feed)
}
