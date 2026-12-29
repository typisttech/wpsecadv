//go:build e2econtainer

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcnetwork "github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

const e2eServerName = "wpsecadv-e2e-server"

func TestE2E(t *testing.T) {
	ctx := t.Context()

	var out io.Writer
	if testing.Verbose() {
		out = t.Output()
	}

	nw, err := tcnetwork.New(ctx)
	if err != nil {
		t.Fatalf("failed to create e2e network: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := nw.Remove(cleanupCtx); err != nil {
			t.Errorf("failed to remove e2e network: %v", err)
		}
	})

	scriptsEnvs, proxyOpts := scriptsNetworkConfig()

	srvURL := os.Getenv("WPSECADV_SERVER_URL")
	var srv testcontainers.Container
	if srvURL == "" {
		srv = bootServer(t, ctx, out, nw)
		srvURL = "http://" + e2eServerName + ":8080"
		ctx = watchServer(t, ctx, srv)

		if scriptsEnvs["NO_PROXY"] != "" {
			scriptsEnvs["NO_PROXY"] += ","
		}
		scriptsEnvs["NO_PROXY"] += e2eServerName
	}

	scriptsEnvs["WPSECADV_SERVER_URL"] = srvURL
	t.Logf("server URL: %s", srvURL)

	tests := []struct {
		name            string
		composerVersion string
	}{
		{"composer_2.11", "2.11"},
		{"composer_2.10", "2.10"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			customizers := []testcontainers.ContainerCustomizer{
				testcontainers.WithName("wpsecadv-e2e-scripts-" + tt.name),
				testcontainers.WithDockerfile(testcontainers.FromDockerfile{
					Context:        filepath.Join("..", ".."),
					Dockerfile:     filepath.Join("e2e", "scripts", "Dockerfile"),
					Repo:           "localhost/wpsecadv-e2e-scripts",
					Tag:            tt.name,
					BuildLogWriter: out,
					BuildArgs: map[string]*string{
						"COMPOSER_VERSION": &tt.composerVersion,
					},
					KeepImage: true,
				}),
				testcontainers.WithEnv(scriptsEnvs),
				testcontainers.WithEntrypoint("sh", "-c", "echo e2eScriptsReady && sleep infinity"),
				tcnetwork.WithNetwork(nil, nw),
				testcontainers.WithWaitStrategy(
					wait.ForLog("e2eScriptsReady"),
				),
			}
			scripts, err := testcontainers.Run(ctx, "", append(customizers, proxyOpts...)...)
			t.Cleanup(func() {
				err = testcontainers.TerminateContainer(scripts, testcontainers.StopTimeout(10*time.Second))
				if err != nil {
					t.Errorf("failed to terminate scripts container: %v", err)
				}
			})
			if err != nil {
				t.Fatalf("failed to start scripts container: %v (context: %v)", err, context.Cause(ctx))
			}

			if srv != nil {
				startupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				if err := waitForServer(startupCtx, srv, scripts); err != nil {
					t.Fatalf("waiting for server HTTP readiness: %v", err)
				}
			}

			cmd := []string{"/app/scripts.test", "-test.run", "^TestScripts$"}
			if testing.Verbose() {
				cmd = append(cmd, "-test.v")
			}
			exec(t, ctx, scripts, cmd)
		})
	}
}

func scriptsNetworkConfig() (map[string]string, []testcontainers.ContainerCustomizer) {
	envs := make(map[string]string, 4) // Extra one for WPSECADV_SERVER_URL.
	for _, k := range []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY"} {
		if v := os.Getenv(k); v != "" {
			envs[k] = v
		}
	}

	var opts []testcontainers.ContainerCustomizer
	if src := os.Getenv("SSL_CERT_FILE"); src != "" {
		const dest = "/tmp/wpsecadv-ca-certificates.crt"

		envs["SSL_CERT_FILE"] = dest
		opts = append(opts, testcontainers.WithFiles(testcontainers.ContainerFile{
			HostFilePath:      src,
			ContainerFilePath: dest,
			FileMode:          0o644,
		}))
	}

	return envs, opts
}

func bootServer(t *testing.T, ctx context.Context, out io.Writer, nw *testcontainers.DockerNetwork) testcontainers.Container {
	t.Helper()

	t.Log("starting server via testcontainers")

	srvCustomizers := []testcontainers.ContainerCustomizer{
		testcontainers.WithName(e2eServerName),
		testcontainers.WithDockerfile(testcontainers.FromDockerfile{
			Context:        filepath.Join("..", ".."),
			Repo:           "localhost/wpsecadv-e2e-server",
			Tag:            "devel",
			BuildLogWriter: out,
			KeepImage:      true,
		}),
		tcnetwork.WithNetwork([]string{e2eServerName}, nw),
	}

	srv, err := testcontainers.Run(ctx, "", srvCustomizers...)
	t.Cleanup(func() {
		err := testcontainers.TerminateContainer(srv, testcontainers.StopTimeout(10*time.Second))
		if err != nil {
			t.Fatalf("failed to terminate server container: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("failed to start server container: %v", err)
	}

	return srv
}

func exec(t *testing.T, ctx context.Context, c testcontainers.Container, cmd []string) {
	t.Helper()

	var buf bytes.Buffer
	buf.WriteString("### EXEC ")
	buf.WriteString(strings.Join(cmd, " "))

	code, out, err := c.Exec(ctx, cmd)
	if err != nil {
		t.Fatalf("%s\nfailed to exec command: %v", buf.String(), err)
	}

	buf.WriteRune('\n')
	_, err = buf.ReadFrom(out)
	if err != nil {
		t.Fatalf("error reading command output: %v", err)
	}

	if code != 0 {
		t.Fatalf("%s\nexit code = %d, want 0", buf.String(), code)
	}

	t.Log(buf.String())
}

func waitForServer(ctx context.Context, srv, scripts testcontainers.Container) error {
	return waitForReadiness(ctx, func(ctx context.Context) (bool, error) {
		state, err := srv.State(ctx)
		if err != nil {
			return false, err
		}
		return state.Running, nil
	}, func(ctx context.Context) error {
		cmd := []string{"/app/scripts.test", "-test.run", "^TestServerReady$", "-test.timeout", "2s"}
		code, out, err := scripts.Exec(ctx, cmd)
		if err != nil {
			return err
		}
		if _, err := io.Copy(io.Discard, out); err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("HTTP probe exited with status %d", code)
		}
		return nil
	})
}

// Poll HTTP readiness, not process startup progress.
func waitForReadiness(ctx context.Context, running func(context.Context) (bool, error), probe func(context.Context) error) error {
	for {
		ok, err := running(ctx)
		if err != nil {
			return fmt.Errorf("checking server state: %w", err)
		}
		if !ok {
			return errors.New("server exited before becoming HTTP ready")
		}
		err = probe(ctx)
		if err == nil {
			return nil
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(ctx.Err(), err)
		case <-timer.C:
		}
	}
}

func watchServer(t *testing.T, ctx context.Context, srv testcontainers.Container) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			state, err := srv.State(ctx)
			if err != nil {
				cancel(fmt.Errorf("checking server state: %w", err))
				return
			}
			if !state.Running {
				cancel(errors.New("server exited"))
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	t.Cleanup(func() { cancel(nil); <-done })
	return ctx
}
