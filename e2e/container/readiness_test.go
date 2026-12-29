//go:build e2econtainer

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWaitForReadiness(t *testing.T) {
	t.Parallel()

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	// The listener is allocated, but nobody serves it until the first failed probe.
	client := &http.Client{Timeout: 100 * time.Millisecond}
	defer client.CloseIdleConnections()
	var probes int
	err := waitForReadiness(ctx, func(context.Context) (bool, error) {
		return true, nil
	}, func(ctx context.Context) error {
		probes++
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+server.Listener.Addr().String()+"/packages.json", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if probes == 1 {
			server.Start()
		}
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP status %d", resp.StatusCode)
		}
		return nil
	})
	if err != nil || probes < 2 {
		t.Fatalf("readiness = %v after %d probes, want success after a failed probe", err, probes)
	}
}

func TestWaitForReadiness_ServerExited(t *testing.T) {
	t.Parallel()
	probes := 0
	err := waitForReadiness(t.Context(), func(context.Context) (bool, error) {
		return probes == 0, nil
	}, func(context.Context) error {
		probes++
		return errors.New("connection failed")
	})
	if err == nil || !strings.Contains(err.Error(), "server exited") || probes != 1 {
		t.Fatalf("readiness = %v after %d probes, want server exit", err, probes)
	}
}
