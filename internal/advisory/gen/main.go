package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	code := run(ctx, os.Args[1:], os.Stderr, slog.Default())
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stderr io.Writer, logger *slog.Logger) int {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	flags := flag.NewFlagSet("gen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "data", "Directory containing per-source advisories")
	out := flags.String("out", "assets/advisories", "Directory for combined advisories")
	tmp := flags.String("tmp", ".tmp", "Directory for staging snapshots on the destination filesystem")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if err := combine(ctx, *data, *out, *tmp); err != nil {
		logger.Error("Combining advisories", "error", err)
		return 1
	}
	return 0
}
