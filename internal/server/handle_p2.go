package server

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
)

type AdvisoriesMarshaler interface {
	// MarshalAdvisoriesFor returns an error matching [fs.ErrNotExist] on a miss.
	MarshalAdvisoriesFor(vendor, slug string) ([]byte, error)
}

func handleP2(store AdvisoriesMarshaler) http.HandlerFunc {
	prefix := []byte(`{"packages":[],"security-advisories":`)
	suffix := []byte("}")
	// Match http.NotFound without formatting the same body on every miss.
	missing := []byte("404 page not found\n")
	notFound := func(w http.ResponseWriter) {
		h := w.Header()
		delete(h, "Content-Length")
		h["Content-Type"] = []string{"text/plain; charset=utf-8"}
		h["X-Content-Type-Options"] = []string{"nosniff"}
		w.WriteHeader(http.StatusNotFound)
		w.Write(missing)
	}

	return func(w http.ResponseWriter, r *http.Request) {
		file := strings.ToLower(r.PathValue("file"))
		slug, ok := strings.CutSuffix(file, ".json")
		if !ok || strings.HasSuffix(slug, "~dev") {
			notFound(w)
			return
		}

		vendor := strings.ToLower(r.PathValue("vendor"))
		advisories, err := store.MarshalAdvisoriesFor(vendor, slug)
		if errors.Is(err, fs.ErrNotExist) {
			notFound(w)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "Reading advisories", "vendor", vendor, "slug", slug, "error", err)
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		w.Header()["Content-Type"] = []string{"application/json"}
		w.WriteHeader(http.StatusOK)

		w.Write(prefix)
		//gosec:disable G705 -- Advisory bytes come from files validated by the combiner
		w.Write(advisories)
		w.Write(suffix)
	}
}
