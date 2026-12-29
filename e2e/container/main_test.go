//go:build e2econtainer

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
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
	localServer := srvURL == ""
	if localServer {
		srv, privateURL := bootServer(t, ctx, out, nw)
		srvURL = privateURL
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
				scriptsWaitStrategy(localServer),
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

			cmd := []string{"/app/scripts.test", "-test.skip", "^TestServerReady$"}
			if testing.Verbose() {
				cmd = append(cmd, "-test.v")
			}
			exec(t, ctx, scripts, cmd)
		})
	}
}

func scriptsWaitStrategy(localServer bool) testcontainers.ContainerCustomizer {
	strategies := []wait.Strategy{wait.ForLog("e2eScriptsReady")}
	if localServer {
		strategies = append(strategies,
			wait.ForExec([]string{"/app/scripts.test", "-test.run", "^TestServerReady$", "-test.timeout", "2s"}).
				WithStartupTimeout(30*time.Second),
		)
	}
	return testcontainers.WithWaitStrategy(strategies...)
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

func bootServer(
	t *testing.T,
	ctx context.Context,
	out io.Writer,
	nw *testcontainers.DockerNetwork,
) (testcontainers.Container, string) {
	t.Helper()

	t.Log("starting server via testcontainers")

	var hostConfig *container.HostConfig
	var srvURL string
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
		testcontainers.WithHostConfigModifier(func(cfg *container.HostConfig) { hostConfig = cfg }),
		testcontainers.WithAdditionalLifecycleHooks(testcontainers.ContainerLifecycleHooks{
			PreCreates: []testcontainers.ContainerRequestHook{
				func(_ context.Context, _ testcontainers.ContainerRequest) error {
					// User PreCreates run after Testcontainers maps EXPOSE ports.
					// Clear those bindings before Docker creates the container.
					if hostConfig == nil {
						return errors.New("server host configuration is unavailable")
					}
					hostConfig.PortBindings = nil
					hostConfig.PublishAllPorts = false
					return nil
				},
			},
			PreStarts: []testcontainers.ContainerHook{
				func(ctx context.Context, c testcontainers.Container) error {
					var err error
					srvURL, err = privateServerURL(ctx, c)
					return err
				},
			},
		}),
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

	if srvURL == "" {
		t.Fatal("server private URL is unavailable")
	}
	return srv, srvURL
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

func privateServerURL(ctx context.Context, srv testcontainers.Container) (string, error) {
	inspect, err := srv.Inspect(ctx)
	if err != nil {
		return "", fmt.Errorf("inspect server: %w", err)
	}

	if inspect == nil || inspect.HostConfig == nil {
		return "", errors.New("server inspection did not report host configuration")
	}
	if inspect.HostConfig.PublishAllPorts || len(inspect.HostConfig.PortBindings) != 0 {
		return "", errors.New("server must not publish host ports")
	}
	if inspect.Config != nil && len(inspect.Config.ExposedPorts) == 1 {
		for port := range inspect.Config.ExposedPorts {
			if port.Proto() == "tcp" {
				return "http://" + net.JoinHostPort(e2eServerName, port.Port()), nil
			}
		}
	}
	return "", errors.New("server must declare exactly one TCP port")
}

func watchServer(t *testing.T, ctx context.Context, srv testcontainers.Container) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := wait.ForExit().WaitUntilReady(ctx, srv); err != nil {
			cancel(fmt.Errorf("waiting for server exit: %w", err))
			return
		}
		cancel(errors.New("server exited"))
	}()
	t.Cleanup(func() { cancel(nil); <-done })
	return ctx
}
