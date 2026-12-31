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

func handleP2(store AdvisoriesMarshaler, filter Filter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawVendor := r.PathValue("vendor")
		vendor := strings.ToLower(rawVendor)

		rawFile := r.PathValue("file")
		file := strings.ToLower(rawFile)
		slug, ok := strings.CutSuffix(file, ".json")
		// List membership may change even for a cached miss.
		if filter != nil && filter.CoversVendor(vendor) {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if !ok || !validPackage(vendor, slug) {
			http.NotFound(w, r)
			return
		}

		var metadata []byte
		// Advisories accept mixed case. Filters match exact Composer names.
		if filter != nil && rawVendor == vendor && rawFile == file {
			metadata = filter.MarshalFilterFor(vendor, slug)
		}
		servePackage(w, r, store, vendor, slug, metadata)
	}
}

func servePackage(
	w http.ResponseWriter,
	r *http.Request,
	store AdvisoriesMarshaler,
	vendor, slug string,
	metadata []byte,
) {
	advisories, err := store.MarshalAdvisoriesFor(vendor, slug)
	if errors.Is(err, fs.ErrNotExist) {
		if len(metadata) == 0 {
			http.NotFound(w, r)
			return
		}
		advisories = []byte("[]")
	} else if err != nil {
		slog.ErrorContext(r.Context(), "Reading advisories", "vendor", vendor, "slug", slug, "error", err)
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	w.Write([]byte(`{"packages":[],"security-advisories":`))
	//gosec:disable G705 -- Advisory bytes come from files validated by the combiner
	w.Write(advisories)
	if len(metadata) > 0 {
		w.Write([]byte(`,"filter":`))
		//gosec:disable G705 -- The filter supplies validated JSON.
		w.Write(metadata)
	}
	w.Write([]byte(`}`))
}

func validPackage(vendor, slug string) bool {
	return composer.ValidNameSegment(slug) && composer.ValidNameSegment(vendor)
}
