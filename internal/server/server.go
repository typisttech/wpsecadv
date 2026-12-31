package server

import (
	"net/http"
	"time"
)

// Filter supplies a Composer list advertised by this repository.
type Filter interface {
	// MarshalFilter returns the filter object for packages.json.
	MarshalFilter() []byte
	// CoversVendor includes packages that may join the list in a later snapshot.
	CoversVendor(vendor string) bool
	// MarshalFilterFor returns the package filter object, or nil on a miss.
	MarshalFilterFor(vendor, slug string) []byte
}

func New(store AdvisoriesMarshaler, modTime time.Time, filter Filter) http.Handler {
	mux := http.NewServeMux()
	addRoutes(mux, store, filter)
	var handler http.Handler = mux
	handler = withLastModified(modTime, handler)
	handler = withCacheControl(defaultCacheControl, handler)

	final := http.NewServeMux()
	final.Handle("/", handler)

	final.HandleFunc("GET /up", withCacheControl("no-store", http.HandlerFunc(handleUp)))

	return final
}
