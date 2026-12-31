package server

import (
	"net/http"
	"time"
)

// Filter supplies a Composer list advertised by this repository.
type Filter interface {
	// MarshalFilter returns the filter object for packages.json.
	MarshalFilter() []byte
	// MarshalFilterFor returns the package filter object and whether clients
	// must revalidate the response, including when the object is nil.
	MarshalFilterFor(vendor, slug string) (metadata []byte, revalidate bool)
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
