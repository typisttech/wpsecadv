package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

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

	url := os.Getenv("WORDFENCE_FEED_URL")
	if url == "" {
		url = vuln.FeedProduction
	}

	token := vuln.Token(os.Getenv("WORDFENCE_INTELLIGENCE_API_KEY"))

	return sync(ctx, slog.Default(), *data, *tmp, url, token)
}
