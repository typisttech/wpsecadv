package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){"wordfence": main})
}

func TestScripts(t *testing.T) {
	t.Parallel()

	testscript.Run(t, testscript.Params{
		Dir:   "testdata",
		Setup: setup,
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"requests":   requests,
			"remotefeed": remoteFeed,
		},
		RequireExplicitExec: true,
		Deadline:            time.Now().Add(10 * time.Second),
	})
}

func setup(env *testscript.Env) error {
	var count atomic.Int32
	env.Values["requests"] = &count
	return nil
}

func remoteFeed(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 1 || len(args) > 2 {
		ts.Fatalf("usage: remoteFeed status file")
	}

	status, err := strconv.Atoi(args[0])
	if err != nil {
		ts.Fatalf("usage: remoteFeed status file")
	}

	feed := ""
	if len(args) > 1 {
		feed = ts.ReadFile(args[1])
	}

	count, ok := ts.Value("requests").(*atomic.Int32)
	if !ok {
		ts.Fatalf("missing request counter")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		count.Add(1)
		w.WriteHeader(status)
		if feed != "" {
			_, _ = io.WriteString(w, feed)
		}
	}))
	ts.Defer(srv.Close)
	ts.Setenv("WORDFENCE_FEED_URL", srv.URL)
}

func requests(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: requests count")
	}
	count, ok := ts.Value("requests").(*atomic.Int32)
	if !ok {
		ts.Fatalf("missing request counter")
	}
	if got := count.Load(); strconv.Itoa(int(got)) != args[0] {
		ts.Fatalf("HTTP requests = %d, want %s", got, args[0])
	}
}
