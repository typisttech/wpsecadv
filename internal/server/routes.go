package server

import (
	"bytes"
	_ "embed"
	"net/http"
	"time"
)

//go:embed static/packages.json
var baseManifest []byte

//go:embed static/robots.txt
var robots []byte

func addRoutes(mux *http.ServeMux, store AdvisoriesMarshaler, filter Filter) {
	mux.HandleFunc("GET /p2/{vendor}/{file}", handleP2(store, filter))

	mux.HandleFunc("GET /packages.json", serveFile("packages.json", manifest(filter)))
	mux.HandleFunc("GET /robots.txt", serveFile("robots.txt", robots))

	// In case someone clicks form composer.json, redirect them to the GitHub repo.
	mux.Handle("GET /{$}", http.RedirectHandler("https://github.com/typisttech/wpsecadv", http.StatusFound))
}

func serveFile(name string, data []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	}
}

func manifest(filter Filter) []byte {
	if filter == nil {
		return baseManifest
	}
	// Extend the embedded object once at startup.
	prefix, ok := bytes.CutSuffix(bytes.TrimSpace(baseManifest), []byte("}"))
	if !ok {
		panic("invalid embedded packages.json")
	}
	var data bytes.Buffer
	data.Write(bytes.TrimSpace(prefix))
	data.WriteString(",\n  \"filter\": ")
	data.Write(filter.MarshalFilter())
	data.WriteString("\n}\n")
	return data.Bytes()
}
