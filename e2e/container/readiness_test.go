//go:build e2econtainer

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go/wait"
)

type exitingServer struct {
	wait.StrategyTarget

	calls int
}

func (s *exitingServer) State(_ context.Context) (*container.State, error) {
	s.calls++
	return &container.State{Running: s.calls == 1}, nil
}

func TestWatchServer(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	ctx = watchServer(t, ctx, &exitingServer{})
	<-ctx.Done()
	if err := context.Cause(ctx); err == nil || !strings.Contains(err.Error(), "server exited") {
		t.Fatalf("server exit cause = %v", err)
	}
}
