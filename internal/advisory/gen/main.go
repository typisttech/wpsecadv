package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Combining advisories", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	data := flag.String("data", "data", "Directory containing per-source advisories")
	out := flag.String("out", "assets/advisories", "Directory for combined advisories")
	tmp := flag.String("tmp", ".tmp", "Directory for staging snapshots on the destination filesystem")
	flag.Parse()

	return combine(ctx, *data, *out, *tmp)
}
