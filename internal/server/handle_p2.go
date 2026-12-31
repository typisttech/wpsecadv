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

func handleP2(store AdvisoriesMarshaler, filter filterMarshaler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawVendor := r.PathValue("vendor")
		vendor := strings.ToLower(rawVendor)

		rawFile := r.PathValue("file")
		file := strings.ToLower(rawFile)
		slug, ok := strings.CutSuffix(file, ".json")
		metadata := packageFilter(w, filter, vendor, slug)
		if !ok || !composer.ValidNameSegment(vendor) || !composer.ValidNameSegment(slug) {
			http.NotFound(w, r)
			return
		}

		// Advisories accept mixed case. Filters match exact Composer names.
		if rawVendor != vendor || rawFile != file {
			metadata = nil
		}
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

		writePackage(w, advisories, metadata)
	}
}

func packageFilter(w http.ResponseWriter, filter filterMarshaler, vendor, slug string) []byte {
	if filter == nil {
		return nil
	}
	metadata, revalidate := filter.MarshalFilterFor(vendor, slug)
	if revalidate {
		w.Header().Set("Cache-Control", "no-cache")
	}
	return metadata
}

func writePackage(w http.ResponseWriter, advisories, metadata []byte) {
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
