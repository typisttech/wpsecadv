package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRun_Unavailable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
	}{
		{"rate limited", 429}, {"server error", 503}, {"timeout", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seed(t)
			synctest.Test(t, func(t *testing.T) {
				client := &http.Client{
					Timeout: time.Second,
					Transport: transport(func(r *http.Request) (*http.Response, error) {
						if r.URL.Path == "/inventory" {
							return response(200, `["example"]`), nil
						}
						if tc.status == 0 {
							<-r.Context().Done()
							return nil, context.DeadlineExceeded
						}
						return response(tc.status, `{"example":{"slug":"example","closed":true,"error":"closed"}}`), nil
					}),
				}
				err := run(t.Context(), client, "https://example.org/inventory", "https://example.org/plugins", false)
				checkUnchanged(t, err)
			})
		})
	}
}

func TestRun_RecoverInterruptedBatch(t *testing.T) {
	seed(t)
	synctest.Test(t, func(t *testing.T) {
		var retryAfter time.Time
		interrupted := false
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/inventory" {
				return response(200, `["example"]`), nil
			}
			if !interrupted {
				interrupted = true
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)),
				}, nil
			}
			if retryAfter.IsZero() {
				retryAfter = time.Now().Add(180 * time.Second)
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     http.Header{"Retry-After": {"180"}},
					Body:       http.NoBody,
				}, nil
			}
			if time.Now().Before(retryAfter) {
				return response(429, ""), nil
			}
			return response(404, `{"example":{"slug":"example","closed":true,"error":"closed"}}`), nil
		})}
		if err := run(
			t.Context(),
			client,
			"https://example.org/inventory",
			"https://example.org/plugins",
			false,
		); err != nil {
			t.Fatal(err)
		}
		if _, ok := readSnapshot(t).Closed["example"]; !ok {
			t.Fatal("verified closure missing after recovery")
		}
	})
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}
