package server

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/typisttech/wpsecadv/internal/composer"
)

type AdvisoriesMarshaler interface {
	// MarshalAdvisoriesFor returns an error matching [fs.ErrNotExist] on a miss.
	MarshalAdvisoriesFor(vendor, slug string) ([]byte, error)
}

func handleP2(store AdvisoriesMarshaler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vendor := r.PathValue("vendor")
		vendor = strings.ToLower(vendor)

		file := r.PathValue("file")
		file = strings.ToLower(file)
		slug, ok := strings.CutSuffix(file, ".json")
		if !ok || strings.HasSuffix(slug, "~dev") {
			http.NotFound(w, r)
			return
		}

		if r.PathValue("kind") != "" {
			if !validSpecificComponent(r) || !composer.ValidNameSegment(vendor) || !composer.ValidNameSegment(slug) {
				http.NotFound(w, r)
				return
			}
			vendor, slug = "wp-"+r.PathValue("kind"), r.PathValue("slug")
		}

		advisories, err := store.MarshalAdvisoriesFor(vendor, slug)
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "Reading advisories", "vendor", vendor, "slug", slug, "error", err)
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)

		w.Write([]byte(`{"packages":[],"security-advisories":`))
		//gosec:disable G705 -- Advisory bytes come from files validated by the combiner
		w.Write(advisories)
		w.Write([]byte(`}`))
	}
}
