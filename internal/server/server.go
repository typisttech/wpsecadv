package server

import (
	"fmt"
	"net/http"
	"time"

	"github.com/typisttech/wpsecadv/internal/closure"
)

type filterMarshaler interface {
	// MarshalFilterFor returns the package filter object and whether clients
	// must revalidate the response, including when the object is nil.
	MarshalFilterFor(vendor, slug string) (metadata []byte, revalidate bool)
}

func New(store AdvisoriesMarshaler, modTime time.Time, closedPluginsFile string) (http.Handler, error) {
	filter, err := closure.New(closedPluginsFile)
	if err != nil {
		return nil, fmt.Errorf("load closed plugins from %s: %w", closedPluginsFile, err)
	}

	mux := http.NewServeMux()
	addRoutes(mux, store, filter)
	var handler http.Handler = mux
	handler = withLastModified(modTime, handler)
	handler = withCacheControl(defaultCacheControl, handler)

	final := http.NewServeMux()
	final.Handle("/", handler)

	final.HandleFunc("GET /up", withCacheControl("no-store", http.HandlerFunc(handleUp)))

	return final, nil
}
