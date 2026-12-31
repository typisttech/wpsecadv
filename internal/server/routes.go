package server

import (
	_ "embed"
	"net/http"
	"strings"
	"time"
)

//go:embed static/packages.json
var baseManifest string

//go:embed static/robots.txt
var robots string

func addRoutes(mux *http.ServeMux, store AdvisoriesMarshaler, filter Filter) {
	mux.HandleFunc("GET /p2/{vendor}/{file}", handleP2(store, filter))

	mux.HandleFunc("GET /packages.json", serveFile("packages.json", manifest(filter)))
	mux.HandleFunc("GET /robots.txt", serveFile("robots.txt", robots))

	mux.Handle("GET /{$}", http.RedirectHandler("https://github.com/typisttech/wpsecadv", http.StatusFound))
}

func serveFile(name, data string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, name, time.Time{}, strings.NewReader(data))
	}
}

func manifest(filter Filter) string {
	if filter == nil {
		return baseManifest
	}
	// Extend the embedded object once at startup.
	prefix, ok := strings.CutSuffix(strings.TrimSpace(baseManifest), "}")
	if !ok {
		panic("invalid embedded packages.json")
	}
	return strings.TrimSpace(prefix) + `,"filter":` + string(filter.MarshalFilter()) + "}\n"
}
