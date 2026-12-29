package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const generatorDirEnv = "WPSECADV_TEST_GENERATOR_DIR"

// Re-execute the test binary as the actual generator command to exercise its
// flags, environment handling and exit status without building another binary.
func TestMain(m *testing.M) {
	if dir := os.Getenv(generatorDirEnv); dir != "" {
		if err := os.Chdir(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2) // Reserve exit code 1 for generator errors.
		}
		main()
		return
	}
	os.Exit(m.Run())
}

func TestRun_FeedSelection(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		env      []string
		fixture  bool
		wantHTTP int32
		wantExit int
	}{
		{name: "HTTP when local unset", wantHTTP: 1},
		{name: "local overrides HTTP", env: []string{"WORDFENCE_FEED_FILE=feed.json"}, fixture: true},
		{name: "empty local path", env: []string{"WORDFENCE_FEED_FILE="}, wantExit: 1},
		{name: "missing local file", env: []string{"WORDFENCE_FEED_FILE=feed.json"}, wantExit: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := newDataRoot(t)
			if tt.fixture {
				if err := root.WriteFile("feed.json", []byte(fixtureFeed), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				_, _ = io.WriteString(w, fixtureFeed)
			}))
			defer server.Close()

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := generatorCommand(t, ctx, root.Name(), server.URL)
			cmd.Env = append(cmd.Env, tt.env...)
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState.ExitCode() != tt.wantExit {
				t.Fatalf("generator exit = %v, want %d; output: %s", err, tt.wantExit, out)
			}

			if got := requests.Load(); got != tt.wantHTTP {
				t.Errorf("HTTP requests = %d, want %d", got, tt.wantHTTP)
			}
			if tt.wantExit != 0 {
				assertSnapshotUnchanged(t, root)
				return
			}
			assertSnapshotFiles(t, root, []string{
				"core/example.json",
				"plugins/another/example.json",
				"plugins/shared/example.json",
				"themes/shared/example.json",
			})
		})
	}
}

func TestGeneratorCommand_MissingWorkingDirectory(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "missing")
	cmd := generatorCommand(t, t.Context(), dir, "")
	cmd.Env = append(cmd.Env, "WORDFENCE_FEED_FILE=")
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 2 {
		t.Fatalf("generator setup exit = %v, want 2; output: %s", err, out)
	}
}

func generatorCommand(t *testing.T, ctx context.Context, dir, url string) *exec.Cmd {
	t.Helper()

	dir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // Re-execute only this test binary with test paths.
	cmd := exec.CommandContext(ctx, exe, "-data", ".", "-tmp", "staging")
	// Keep even the initial working directory disposable if child dispatch fails.
	cmd.Dir = t.TempDir()
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "WORDFENCE_FEED_FILE=")
	})
	cmd.Env = append(cmd.Env,
		generatorDirEnv+"="+dir,
		"WORDFENCE_FEED_URL="+url,
		"WORDFENCE_INTELLIGENCE_API_KEY=",
	)
	return cmd
}
