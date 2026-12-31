package server

import (
	"io/fs"
	"net/http"
	"os"
	"testing"
	"time"
)

type stubStore struct {
	data map[string][]byte
	err  error
}

func (s *stubStore) MarshalAdvisoriesFor(vendor, slug string) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	key := vendor + "/" + slug
	if b, ok := s.data[key]; ok {
		return b, nil
	}

	return nil, fs.ErrNotExist
}

func newTestServer(t *testing.T, store AdvisoriesMarshaler) (http.Handler, time.Time) {
	t.Helper()
	modTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

	handler, err := New(store, modTime, os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	return handler, modTime
}
