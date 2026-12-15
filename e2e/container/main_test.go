//go:build e2econtainer

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	tcnetwork "github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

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

	srvURL := os.Getenv("WPSECADV_SERVER_URL")
	if srvURL == "" {
		srvURL = bootServer(t, ctx, out, nw)
	}
	t.Logf("server URL: %s", srvURL)

	scriptsEnvs, proxyOpts := scriptsNetworkConfig(srvURL)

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
				t.Fatalf("failed to start scripts container: %v", err)
			}

			cmd := []string{"/app/scripts.test"}
			if testing.Verbose() {
				cmd = append(cmd, "-test.v")
			}
			exec(t, ctx, scripts, cmd, tcexec.WithEnv(scriptsEnvs))
		})
	}
}

func scriptsNetworkConfig(srvURL string) ([]string, []testcontainers.ContainerCustomizer) {
	envs := []string{"WPSECADV_SERVER_URL=" + srvURL}
	for _, name := range []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY"} {
		if value := os.Getenv(name); value != "" {
			envs = append(envs, name+"="+value)
		}
	}

	var opts []testcontainers.ContainerCustomizer
	if caFile := os.Getenv("SSL_CERT_FILE"); caFile != "" {
		const containerCAFile = "/tmp/wpsecadv-ca-certificates.crt"
		envs = append(envs, "SSL_CERT_FILE="+containerCAFile)
		opts = append(opts, testcontainers.WithFiles(testcontainers.ContainerFile{
			HostFilePath:      caFile,
			ContainerFilePath: containerCAFile,
			FileMode:          0o644,
		}))
	}

	return envs, opts
}

func bootServer(t *testing.T, ctx context.Context, out io.Writer, nw *testcontainers.DockerNetwork) string {
	t.Helper()

	t.Log("starting server via testcontainers")

	const name = "wpsecadv-e2e-server"

	srvCustomizers := []testcontainers.ContainerCustomizer{
		testcontainers.WithName(name),
		testcontainers.WithDockerfile(testcontainers.FromDockerfile{
			Context:        filepath.Join("..", ".."),
			Repo:           "localhost/wpsecadv-e2e-server",
			Tag:            "devel",
			BuildLogWriter: out,
			KeepImage:      true,
		}),
		tcnetwork.WithNetwork([]string{name}, nw),
		testcontainers.WithWaitStrategy(
			wait.ForLog("Listening on http://127.0.0.1:8080"),
		),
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

	return "http://" + name + ":8080"
}

func exec(t *testing.T, ctx context.Context, c testcontainers.Container, cmd []string, opts ...tcexec.ProcessOption) {
	t.Helper()

	var buf bytes.Buffer
	buf.WriteString("### EXEC ")
	buf.WriteString(strings.Join(cmd, " "))

	code, out, err := c.Exec(ctx, cmd, opts...)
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
