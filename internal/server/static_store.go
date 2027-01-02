package server

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"
)

// NewStatic serves a snapshot that stays immutable for the life of the
// handler. Use New instead when a running server must follow publications.
func NewStatic(store AdvisoriesMarshaler, modTime time.Time) http.Handler {
	return New(&staticStore{
		store:   store,
		entries: make(map[packageName]lookup),
	}, modTime)
}

type packageName struct {
	vendor, slug string
}

type lookup struct {
	data []byte
	err  error
}

// Bound both metadata (including misses) and retained key and payload bytes.
// Entries are evicted in insertion order, so hits only need a map lookup.
type staticStore struct {
	store AdvisoriesMarshaler

	mu      sync.Mutex
	entries map[packageName]lookup
	order   [4096]packageName
	first   int
	size    int
}

func (s *staticStore) MarshalAdvisoriesFor(vendor, slug string) ([]byte, error) {
	key := packageName{vendor, slug}
	s.mu.Lock()
	result, ok := s.entries[key]
	s.mu.Unlock()
	if ok {
		return result.data, result.err
	}

	data, err := s.store.MarshalAdvisoriesFor(vendor, slug)
	if errors.Is(err, fs.ErrNotExist) {
		s.remember(key, lookup{err: fs.ErrNotExist})
		return nil, fs.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("reading static advisories: %w", err)
	}
	s.remember(key, lookup{data: data})
	return data, nil
}

func (s *staticStore) remember(key packageName, result lookup) {
	const budget = 16 << 20
	size := len(key.vendor) + len(key.slug) + len(result.data)
	if size > budget {
		return
	}

	// Do not retain request URLs or oversized backing arrays.
	key = packageName{strings.Clone(key.vendor), strings.Clone(key.slug)}
	result.data = bytes.Clone(result.data)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[key]; ok {
		return
	}
	for len(s.entries) == len(s.order) || s.size+size > budget {
		old := s.order[s.first]
		s.size -= len(old.vendor) + len(old.slug) + len(s.entries[old].data)
		delete(s.entries, old)
		s.order[s.first] = packageName{}
		s.first = (s.first + 1) % len(s.order)
	}

	s.order[(s.first+len(s.entries))%len(s.order)] = key
	s.entries[key] = result
	s.size += size
}
