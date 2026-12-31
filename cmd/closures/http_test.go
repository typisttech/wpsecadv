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

func TestFetch_Retries(t *testing.T) {
	t.Parallel()
	for _, status := range []int{429, 503, 0} {
		synctest.Test(t, func(t *testing.T) {
			attempts := 0
			client := &http.Client{
				Timeout: time.Second,
				Transport: transport(func(r *http.Request) (*http.Response, error) {
					attempts++
					if status == 0 {
						<-r.Context().Done()
						return nil, context.DeadlineExceeded
					}
					return &http.Response{
						StatusCode: status,
						Body:       http.NoBody,
						Header:     http.Header{"Retry-After": {"90"}},
					}, nil
				}),
			}
			start := time.Now()
			if _, _, err := fetch(t.Context(), client, "https://example.org", true); err == nil || attempts != 3 {
				t.Fatalf("status %d: attempts %d, error %v", status, attempts, err)
			}
			if status != 0 && time.Since(start) < 180*time.Second {
				t.Fatal("ignored Retry-After")
			}
		})
	}
}

func TestFetch_TruncatedResponse(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
			attempts++
			var body io.Reader = strings.NewReader("complete")
			if attempts == 1 {
				body = iotest.ErrReader(io.ErrUnexpectedEOF)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
		})}
		data, _, err := fetch(t.Context(), client, "https://example.org", true)
		if err != nil || attempts != 2 || string(data) != "complete" {
			t.Fatalf("got %q after %d attempts: %v", data, attempts, err)
		}
	})
}
