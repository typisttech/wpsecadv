//go:build e2escripts

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strconv"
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
		if neg || len(args) != 1 {
			ts.Fatalf("usage: publish legacy|disabled|enabled")
		}
		dir := ts.MkAbs(args[0])
		handler, err := server.New(repo, time.Now(), filepath.Join(dir, "closed-plugins.txt"))
		ts.Check(err)
		if args[0] != "disabled" {
			// The disabled case uses the shipped manifest.
			mux := http.NewServeMux()
			mux.Handle("GET /packages.json", http.FileServer(http.Dir(dir)))
			mux.Handle("/", handler)
			handler = mux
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
