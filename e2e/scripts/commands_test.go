//go:build e2escripts

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/server"
)

// publish selects a repository manifest and the closed plugin slugs.
// Keep the same URL across upgrades so the lockfile remains valid.
func publish(ts *testscript.TestScript, neg bool, args []string) {
	ts.Setenv("COMPOSER_NO_BLOCKING", "")
	ts.Setenv("COMPOSER_NO_AUDIT", "")
	ts.Setenv("COMPOSER_CACHE_DIR", ts.MkAbs("cache"))
	repo, err := advisory.NewRepo(ts.MkAbs("."))
	ts.Check(err)
	var active atomic.Pointer[http.Handler]
	set := func(ts *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) == 0 {
			ts.Fatalf("usage: publish legacy|disabled|enabled [slug...]")
		}
		closed := ts.MkAbs("closed-plugins.txt")
		ts.Check(os.WriteFile(closed, []byte(strings.Join(args[1:], "\n")), 0o600))
		handler, err := server.New(repo, time.Now(), closed)
		ts.Check(err)
		switch args[0] {
		case "disabled":
			// Exercise the shipped manifest unchanged.
		case "legacy", "enabled":
			file := "testdata/closure/" + args[0] + "-packages.json"
			mux := http.NewServeMux()
			mux.HandleFunc("GET /packages.json", func(w http.ResponseWriter, r *http.Request) {
				http.ServeFile(w, r, file)
			})
			mux.Handle("/", handler)
			handler = mux
		default:
			ts.Fatalf("unknown manifest %q", args[0])
		}
		active.Store(&handler)
	}
	set(ts, neg, args)
	ts.SetCmd("publish", set)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		(*active.Load()).ServeHTTP(w, r)
	}))
	ts.Defer(srv.Close)
	ts.Setenv("POLICY_URL", srv.URL)
}

// exitcode checks a failing command and keeps its output for assertions.
func exitCode(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exitcode status program [args...]")
	}
	want, err := strconv.Atoi(args[0])
	ts.Check(err)
	err = ts.Exec(args[1], args[2:]...)
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != want {
		ts.Fatalf("expected exit status %d, got %v", want, err)
	}
}
