package wordfence

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/wordfence/vuln"
)

type logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
}

func Fetch(
	ctx context.Context,
	logger logger,
	client *http.Client,
	url string,
	token vuln.Token,
) (<-chan advisory.Record, <-chan error) {
	logger.Info("Fetching Wordfence vulnerability data feed", "feed", url, "token", token)

	f, err := vuln.Get(ctx, client, url, token)
	return streamRecords(ctx, logger, f, err)
}

// ReadFile streams a Wordfence feed from a regular file.
func ReadFile(ctx context.Context, logger logger, path string) (<-chan advisory.Record, <-chan error) {
	logger.Info("Reading local Wordfence vulnerability data feed", "file", path)

	info, err := os.Stat(path)
	if err != nil {
		return streamRecords(ctx, logger, nil, err)
	}
	if !info.Mode().IsRegular() {
		return streamRecords(ctx, logger, nil, fmt.Errorf("feed fixtures %q is not a regular file", path))
	}

	f, err := os.Open(path) //nolint:gosec // The generator operator selects the fixtures file.
	return streamRecords(ctx, logger, f, err)
}

func streamRecords(
	ctx context.Context,
	logger logger,
	f io.ReadCloser,
	err error,
) (<-chan advisory.Record, <-chan error) {
	rc := make(chan advisory.Record)
	errc := make(chan error, 1)

	if err != nil {
		close(rc)
		errc <- err
		close(errc)
		return rc, errc
	}

	go func() {
		defer func() {
			_ = f.Close()
			close(rc)
			close(errc)
		}()

		for v, err := range vuln.Vulnerabilities(f) {
			if err != nil {
				errc <- err
				return
			}

			for _, r := range makeRecords(logger, v) {
				select {
				case rc <- r:
				case <-ctx.Done():
					errc <- ctx.Err()
					return
				}
			}
		}
	}()

	return rc, errc
}
