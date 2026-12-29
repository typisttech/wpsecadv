package server

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"

	"github.com/typisttech/wpsecadv/internal/composer"
)

//go:embed  static/packages.json static/robots.txt
var static embed.FS

func addRoutes(mux *http.ServeMux, store AdvisoriesMarshaler) {
	mux.HandleFunc("GET /p2/{vendor}/{file}", handleP2(store))
	mux.HandleFunc("GET /specific/{kind}/{slug}/p2/{vendor}/{file}", handleP2(store))
	mux.HandleFunc("GET /specific/{kind}/{slug}/packages.json", handleSpecificPackages)

	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	hFS := http.FileServerFS(sub)
	mux.Handle("GET /packages.json", hFS)
	mux.Handle("GET /robots.txt", hFS)

	// In case someone clicks form composer.json, redirect them to the GitHub repo.
	mux.Handle("GET /{$}", http.RedirectHandler("https://github.com/typisttech/wpsecadv", http.StatusFound))
}

func validSpecificComponent(r *http.Request) bool {
	kind := r.PathValue("kind")
	return (kind == "plugin" || kind == "theme") && composer.ValidNameSegment(r.PathValue("slug"))
}

func handleSpecificPackages(w http.ResponseWriter, r *http.Request) {
	if !validSpecificComponent(r) {
		http.NotFound(w, r)
		return
	}
	b, err := static.ReadFile("static/packages.json")
	if err != nil {
		panic(err)
	}
	prefix := "/specific/" + r.PathValue("kind") + "/" + r.PathValue("slug")
	w.Header().Set("Content-Type", "application/json")
	//gosec:disable G705 -- The kind and slug are validated path segments.
	w.Write(bytes.Replace(b, []byte("/p2/%package%.json"), []byte(prefix+"/p2/%package%.json"), 1))
}
