package server

import (
	"io/fs"
	"net/http"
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

func newTestServer() (http.Handler, time.Time) {
	return newTestServerWithData(nil)
}

func newTestServerWithData(data map[string][]byte) (http.Handler, time.Time) {
	return newTestServerWithStore(&stubStore{data: data})
}

func newTestServerWithStore(store AdvisoriesMarshaler) (http.Handler, time.Time) {
	modTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

	return New(store, modTime, nil), modTime
}

type testFilter struct{}

func (testFilter) MarshalFilter() []byte {
	return []byte(`{"metadata":true,"lists":{"example-list":{"enabled":true}}}`)
}

func (testFilter) CoversVendor(vendor string) bool { return vendor == "example" }

func (testFilter) MarshalFilterFor(vendor, slug string) []byte {
	if vendor != "example" || slug != "listed" {
		return nil
	}
	return []byte(`{"example-list":[{"constraint":"*","id":"example/1"}]}`)
}
