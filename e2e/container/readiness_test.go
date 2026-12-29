//go:build e2econtainer

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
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

func TestPrivateServerURL(t *testing.T) {
	t.Parallel()

	port, err := network.ParsePort("43210/tcp")
	if err != nil {
		t.Fatal(err)
	}
	inspect := &container.InspectResponse{
		Config:     &container.Config{ExposedPorts: network.PortSet{port: {}}},
		HostConfig: &container.HostConfig{},
	}
	url, err := privateServerURL(inspect)
	if err != nil || url != "http://wpsecadv-e2e-server:43210" {
		t.Fatalf("private URL = %q, error = %v", url, err)
	}

	inspect.HostConfig.PublishAllPorts = true
	if _, err := privateServerURL(inspect); err == nil {
		t.Fatal("publish-all ports was accepted")
	}
	inspect.HostConfig.PublishAllPorts = false
	inspect.HostConfig.PortBindings = network.PortMap{port: {{HostPort: "0"}}}
	if _, err := privateServerURL(inspect); err == nil {
		t.Fatal("host port binding was accepted")
	}
	inspect.HostConfig.PortBindings = nil
	inspect.Config.ExposedPorts = nil
	if _, err := privateServerURL(inspect); err == nil {
		t.Fatal("missing service port was accepted")
	}
}
