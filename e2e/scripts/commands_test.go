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

// publish starts a local WP Sec Adv repository for this script. Later calls
// replace its snapshot at the same URL so existing lockfiles remain usable.
func publish(ts *testscript.TestScript, neg bool, args []string) {
	repo, err := advisory.NewRepo(ts.MkAbs("advisories"))
	ts.Check(err)
	var active atomic.Pointer[http.ServeMux]
	set := func(ts *testscript.TestScript, neg bool, slugs []string) {
		if neg {
			ts.Fatalf("usage: publish [-legacy | slug...]")
		}
		mux := http.NewServeMux()
		if len(slugs) == 1 && slugs[0] == "-legacy" {
			slugs = nil
			manifest := []byte(ts.ReadFile("legacy.json"))
			mux.HandleFunc("GET /packages.json", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write(manifest)
			})
		}
		closed := make(closure.Filter)
		for _, slug := range slugs {
			closed[slug] = true
		}
		mux.Handle("/", server.New(repo, time.Now(), closed))
		active.Store(mux)
	}
	set(ts, neg, args)
	ts.SetCmd("publish", set)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active.Load().ServeHTTP(w, r)
	}))
	ts.Defer(srv.Close)
	ts.Setenv("POLICY_URL", srv.URL)
}

// exitcode checks the exact exit status while preserving stdout and stderr.
func exitCode(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exitcode status program [args...]")
	}
	want, err := strconv.Atoi(args[0])
	ts.Check(err)
	err = ts.Exec(args[1], args[2:]...)
	got := 0
	if err != nil {
		exit, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			ts.Fatalf("exec: %v", err)
		}
		got = exit.ExitCode()
	}
	if got != want {
		ts.Fatalf("exit status %d, want %d", got, want)
	}
}
