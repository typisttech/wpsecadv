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

func handleP2(store AdvisoriesMarshaler, closed map[string]bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawVendor := r.PathValue("vendor")
		vendor := strings.ToLower(rawVendor)

		rawFile := r.PathValue("file")
		file := strings.ToLower(rawFile)
		slug, ok := strings.CutSuffix(file, ".json")
		plugin := pluginVendor(vendor)
		if plugin {
			// A miss can become a closure, and a closed plugin can reopen.
			w.Header().Set("Cache-Control", "no-cache")
		}
		if !ok || !validPackage(vendor, slug) {
			http.NotFound(w, r)
			return
		}

		// Preserve advisory normalization but require exact Composer names for closures.
		isClosed := pluginVendor(rawVendor) && rawFile == file && closed[slug]
		advisories, err := store.MarshalAdvisoriesFor(vendor, slug)
		if errors.Is(err, fs.ErrNotExist) {
			if !isClosed {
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
		if isClosed {
			//gosec:disable G705 -- ValidNameSegment limits slug to JSON and URL safe ASCII.
			w.Write(
				[]byte(`,"filter":{"wp-org-closed":[{"constraint":"*","url":"https://wordpress.org/plugins/` + slug +
					`/","reason":"WordPress.org reports this plugin closed","id":"WPSECADV/CLOSED/` + slug + `"}]}`),
			)
		}
		w.Write([]byte(`}`))
	}
}

func validPackage(vendor, slug string) bool {
	return composer.ValidNameSegment(slug) && composer.ValidNameSegment(vendor)
}

func pluginVendor(vendor string) bool {
	return vendor == "wp-plugin" || vendor == "wpackagist-plugin"
}
