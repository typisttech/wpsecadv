package main

import (
	"context"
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

// Re-execute the test binary as the actual generator command to exercise its
// flags, environment handling and exit status without building another binary.
func TestMain(m *testing.M) {
	if os.Getenv("WPSECADV_TEST_GENERATOR") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestRun_FeedSelection(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		local    string
		wantHTTP int32
		wantExit int
	}{
		{name: "HTTP when local unset", wantHTTP: 1},
		{name: "local overrides HTTP", local: "valid"},
		{name: "empty local path", local: "empty", wantExit: 1},
		{name: "missing local file", local: "missing", wantExit: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := newDataRoot(t)
			local := filepath.Join(t.TempDir(), "feed.json")
			if tt.local == "valid" {
				if err := os.WriteFile(local, []byte(fixtureFeed), 0o600); err != nil {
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
			switch tt.local {
			case "valid", "missing":
				cmd.Env = append(cmd.Env, "WORDFENCE_FEED_FILE="+local)
			case "empty":
				cmd.Env = append(cmd.Env, "WORDFENCE_FEED_FILE=")
			}
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tt.wantExit {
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

func generatorCommand(t *testing.T, ctx context.Context, data, url string) *exec.Cmd {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // Re-execute only this test binary with test paths.
	cmd := exec.CommandContext(ctx, exe, "-data", data, "-tmp", t.TempDir())
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "WORDFENCE_FEED_FILE=")
	})
	cmd.Env = append(cmd.Env,
		"WPSECADV_TEST_GENERATOR=1",
		"WORDFENCE_FEED_URL="+url,
		"WORDFENCE_INTELLIGENCE_API_KEY=",
	)
	return cmd
}
