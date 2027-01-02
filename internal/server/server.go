package server

import (
	"net/http"
	"time"
)

func New(store AdvisoriesMarshaler, modTime time.Time) http.Handler {
	withHeaders := func(next http.Handler) http.Handler {
		return withCacheControl(defaultCacheControl, withLastModified(modTime, next))
	}

	const p2Pattern = "GET /p2/{vendor}/{file}"
	p2 := handleP2(store)
	mux := http.NewServeMux()
	addStaticRoutes(mux)
	mux.Handle(p2Pattern, p2)

	final := http.NewServeMux()
	final.Handle("/", withHeaders(mux))
	final.HandleFunc("GET /up", withCacheControl("no-store", http.HandlerFunc(handleUp)))
	// Route p2 requests in one pass. Keep the inner registration so that
	// unsupported methods still get ServeMux's 405 and Allow header.
	final.Handle(p2Pattern, withHeaders(p2))
	return final
}
