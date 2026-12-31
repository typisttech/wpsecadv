package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("waiting for upstream: %w", ctx.Err())
	case <-time.After(d):
		return nil
	}
}

func fetch(ctx context.Context, client *http.Client, endpoint string, lookup bool) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return nil, 0, fmt.Errorf("prepare request: %w", err)
	}
	req.Header.Set("User-Agent", "WP-Sec-Adv (+https://github.com/typisttech/wpsecadv)")
	for attempt := 0; ; attempt++ {
		resp, err := client.Do(req)
		if err == nil {
			var data []byte
			var retry bool
			data, retry, err = readResponse(resp, lookup)
			if !retry {
				return data, resp.StatusCode, err
			}
		}
		if attempt == 2 {
			return nil, 0, fmt.Errorf("fetch %s after retries: %w", req.URL.Host, err)
		}
		if err := wait(ctx, retryDelay(resp, attempt)); err != nil {
			return nil, 0, err
		}
	}
}

func retryDelay(resp *http.Response, attempt int) time.Duration {
	delay := time.Second << attempt
	if resp != nil {
		if resp.StatusCode == http.StatusTooManyRequests {
			delay = time.Minute << attempt
		}
		value := resp.Header.Get("Retry-After")
		if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
			delay = max(delay, time.Duration(seconds)*time.Second)
		} else if date, err := http.ParseTime(value); err == nil {
			delay = max(delay, time.Until(date))
		}
	}
	//gosec:disable G404 -- Retry jitter has no security requirement.
	return delay + rand.N(time.Second)
}

func readResponse(resp *http.Response, lookup bool) ([]byte, bool, error) {
	defer resp.Body.Close()
	status := resp.StatusCode
	if status != http.StatusOK && (!lookup || status != http.StatusNotFound) {
		retry := status == http.StatusTooManyRequests || status >= 500
		return nil, retry, fmt.Errorf("upstream returned HTTP %d", status)
	}
	const limit = 32 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, true, fmt.Errorf("read response: %w", err)
	}
	if len(b) > limit {
		return nil, false, errors.New("oversized response")
	}
	return b, false, nil
}
