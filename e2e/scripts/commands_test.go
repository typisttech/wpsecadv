//go:build e2escripts

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/closure"
	"github.com/typisttech/wpsecadv/internal/server"
)

// publish serves the advisory-only repository when no slugs are supplied.
// Keep the same URL across upgrades so the lockfile remains valid.
func publish(ts *testscript.TestScript, neg bool, args []string) {
	ts.Setenv("COMPOSER_NO_BLOCKING", "")
	ts.Setenv("COMPOSER_NO_AUDIT", "")
	ts.Setenv("COMPOSER_CACHE_DIR", ts.MkAbs("cache"))
	repo, err := advisory.NewRepo(ts.MkAbs("."))
	ts.Check(err)
	var active atomic.Pointer[http.Handler]
	set := func(ts *testscript.TestScript, neg bool, slugs []string) {
		if neg {
			ts.Fatalf("usage: publish [slug...]")
		}
		var filter server.Filter
		if len(slugs) > 0 {
			closed := make(closure.Filter, len(slugs))
			for _, slug := range slugs {
				closed[slug] = true
			}
			filter = closed
		}
		handler := server.New(repo, time.Now(), filter)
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
