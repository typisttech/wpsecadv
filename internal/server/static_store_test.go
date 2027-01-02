package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestNewStatic(t *testing.T) {
	t.Parallel()

	const body = `{"packages":[],"security-advisories":[1]}`
	store := &stubStore{data: map[string][]byte{"foo/bar": []byte("[1]")}}
	srv := NewStatic(store, time.Time{})
	check := func(path string, status int, body string) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
		if rec.Code != status || rec.Body.String() != body {
			t.Errorf("%s got %d %q, want %d %q", path, rec.Code, rec.Body, status, body)
		}
		assertCacheControl(t, rec, defaultCacheControl)
	}

	check("/p2/Foo/B%61r.JSON", http.StatusOK, body)
	check("/p2/other/bar.json", http.StatusNotFound, "404 page not found\n")
	// Neither a hit nor a miss should consult the store again.
	store.data["foo/bar"][1] = '2'
	store.err = fs.ErrPermission
	check("/p2/foo/bar.json", http.StatusOK, body)
	check("/p2/other/bar.json", http.StatusNotFound, "404 page not found\n")

	store.err = nil
	srv = NewStatic(store, time.Time{})
	check("/p2/foo/bar.json", http.StatusOK, `{"packages":[],"security-advisories":[2]}`)
}

func TestNewStatic_RetriesReadErrors(t *testing.T) {
	t.Parallel()

	store := &stubStore{err: fs.ErrPermission, data: map[string][]byte{"foo/bar": []byte("[]")}}
	srv := NewStatic(store, time.Time{})
	for _, status := range []int{http.StatusInternalServerError, http.StatusOK} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/foo/bar.json", http.NoBody)
		srv.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("got status %d, want %d", rec.Code, status)
		}
		if status == http.StatusInternalServerError {
			assertCacheControl(t, rec, "no-store")
		}
		store.err = nil
	}
}

func TestNewStatic_ConcurrentRequests(t *testing.T) {
	t.Parallel()

	srv := NewStatic(&stubStore{data: map[string][]byte{"foo/bar": []byte("[]")}}, time.Time{})
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/foo/bar.json", http.NoBody)
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != `{"packages":[],"security-advisories":[]}` {
				t.Errorf("got %d %q", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
}

func TestStaticStore_remember(t *testing.T) {
	t.Parallel()

	s := &staticStore{entries: make(map[packageName]lookup)}
	for i := range len(s.order) + 1 {
		key := packageName{"foo", strconv.Itoa(i)}
		s.remember(key, lookup{err: fs.ErrNotExist})
	}
	if _, ok := s.entries[packageName{"foo", "0"}]; ok || len(s.entries) != len(s.order) {
		t.Fatal("expected the oldest miss to be evicted")
	}

	// A repeated fill after concurrent misses must not occupy a second slot.
	size := s.size
	s.remember(packageName{"foo", "1"}, lookup{err: fs.ErrNotExist})
	if s.size != size {
		t.Errorf("duplicate changed size from %d to %d", size, s.size)
	}
}

func TestStaticStore_remember_ByteLimit(t *testing.T) {
	t.Parallel()

	s := &staticStore{entries: make(map[packageName]lookup)}
	key := packageName{"foo", "bar"}
	data := make([]byte, 16<<20)
	s.remember(key, lookup{data: data})
	if s.size != 0 || len(s.entries) != 0 {
		t.Fatal("cached an oversized entry")
	}

	s.remember(key, lookup{data: data[:8<<20]})
	s.remember(packageName{"foo", "baz"}, lookup{data: data[:8<<20]})
	if _, ok := s.entries[key]; ok || s.size != (8<<20)+6 {
		t.Fatalf("expected only the second entry, got %d bytes", s.size)
	}
}
