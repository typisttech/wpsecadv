package wordfence

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/typisttech/wpsecadv/internal/advisory"
)

type noopLogger struct{}

func (noopLogger) Info(string, ...any) {}
func (noopLogger) Warn(string, ...any) {}

func sortRecords() cmp.Option {
	return cmpopts.SortSlices(func(a, b advisory.Record) bool {
		if a.Slug != b.Slug {
			return a.Slug < b.Slug
		}
		return a.Kind < b.Kind
	})
}

func fetchTestFeed(t *testing.T, ctx context.Context, body string) (<-chan advisory.Record, <-chan error) {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return Fetch(ctx, noopLogger{}, srv.Client(), srv.URL, "")
}

func readTestFeed(t *testing.T, ctx context.Context, body string) (<-chan advisory.Record, <-chan error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "feed.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return ReadFile(ctx, noopLogger{}, path)
}

type feedReader struct {
	name string
	read func(t *testing.T, ctx context.Context, body string) (<-chan advisory.Record, <-chan error)
}

func feedReaders() []feedReader {
	return []feedReader{
		{name: "HTTP", read: fetchTestFeed},
		{name: "local", read: readTestFeed},
	}
}

func TestStreamRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		body        string
		wantRecords []advisory.Record
		wantErr     bool
	}{
		{
			name: "single_vulnerability_produces_records",
			body: `{
				"abc-123": {
					"id": "abc-123",
					"software": [{
						"type": "plugin",
						"slug": "my-plugin",
						"affected_versions": {
							"*-1.0": {"from_version": "*", "from_inclusive": true, "to_version": "1.0", "to_inclusive": true}
						}
					}]
				}
			}`,
			wantRecords: []advisory.Record{
				{
					Kind: advisory.KindPlugin,
					Slug: "my-plugin",
					Advisory: advisory.Advisory{
						ID:               "WPSECADV/WF/abc-123/my-plugin",
						Sources:          []advisory.Source{{Name: "Wordfence", ID: "abc-123"}},
						AffectedVersions: "<=1.0",
					},
				},
			},
		},
		{
			name: "multiple_vulnerabilities_produce_records",
			body: `{
				"aaa-111": {
					"id": "aaa-111",
					"software": [{
						"type": "plugin",
						"slug": "plugin-a",
						"affected_versions": {
							"*-1.0": {"from_version": "*", "from_inclusive": true, "to_version": "1.0", "to_inclusive": true}
						}
					}]
				},
				"bbb-222": {
					"id": "bbb-222",
					"software": [{
						"type": "theme",
						"slug": "theme-b",
						"affected_versions": {
							"*-2.0": {"from_version": "*", "from_inclusive": true, "to_version": "2.0", "to_inclusive": true}
						}
					}]
				}
			}`,
			wantRecords: []advisory.Record{
				{
					Kind: advisory.KindPlugin,
					Slug: "plugin-a",
					Advisory: advisory.Advisory{
						ID:               "WPSECADV/WF/aaa-111/plugin-a",
						Sources:          []advisory.Source{{Name: "Wordfence", ID: "aaa-111"}},
						AffectedVersions: "<=1.0",
					},
				},
				{
					Kind: advisory.KindTheme,
					Slug: "theme-b",
					Advisory: advisory.Advisory{
						ID:               "WPSECADV/WF/bbb-222/theme-b",
						Sources:          []advisory.Source{{Name: "Wordfence", ID: "bbb-222"}},
						AffectedVersions: "<=2.0",
					},
				},
			},
		},
		{
			name:        "vulnerability_with_no_valid_software_produces_no_records",
			body:        `{"abc-123": {"id": "abc-123", "software": []}}`,
			wantRecords: nil,
		},
		{
			name:    "malformed_json",
			body:    `not json`,
			wantErr: true,
		},
	}

	for _, source := range feedReaders() {
		t.Run(source.name, func(t *testing.T) {
			t.Parallel()

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					t.Parallel()

					rc, errc := source.read(t, t.Context(), tt.body)

					var got []advisory.Record
					for r := range rc {
						got = append(got, r)
					}
					if err := <-errc; (err != nil) != tt.wantErr {
						t.Errorf("stream error = %v, want error %t", err, tt.wantErr)
					}

					if diff := cmp.Diff(tt.wantRecords, got, sortRecords(), cmpopts.EquateEmpty()); diff != "" {
						t.Errorf("records mismatch (-want +got):\n%s", diff)
					}
				})
			}
		})
	}
}

func TestFetch_RejectsNon200Response(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	_, errc := Fetch(t.Context(), noopLogger{}, srv.Client(), srv.URL, "")

	err := <-errc
	if err == nil {
		t.Error("Fetch() unexpected success")
	}
}

func TestFetch_AlreadyCanceled(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"abc-123": {"id": "abc-123"}}`))
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, errc := Fetch(ctx, noopLogger{}, srv.Client(), srv.URL, "")

	err := <-errc

	if err == nil {
		t.Error("Fetch() unexpected success")
	}
}

func TestStreamRecords_CanceledMidstream(t *testing.T) {
	t.Parallel()

	body := `{
		"id-a": {"id": "id-a", "software": [{"type": "plugin", "slug": "plugin-a", "affected_versions": {"*-1.0": {"from_version": "*", "from_inclusive": true, "to_version": "1.0", "to_inclusive": true}}}]},
		"id-b": {"id": "id-b", "software": [{"type": "plugin", "slug": "plugin-b", "affected_versions": {"*-2.0": {"from_version": "*", "from_inclusive": true, "to_version": "2.0", "to_inclusive": true}}}]},
		"id-c": {"id": "id-c", "software": [{"type": "plugin", "slug": "plugin-c", "affected_versions": {"*-3.0": {"from_version": "*", "from_inclusive": true, "to_version": "3.0", "to_inclusive": true}}}]}
	}`

	for _, tt := range feedReaders() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			rc, errc := tt.read(t, ctx, body)

			// Wait for the first record, then cancel while subsequent records have no receiver.
			if _, ok := <-rc; !ok {
				t.Fatalf("stream closed before its first record: %v", <-errc)
			}
			cancel()

			if err := <-errc; !errors.Is(err, context.Canceled) {
				t.Errorf("stream error = %v, want %v", err, context.Canceled)
			}
		})
	}
}

func TestReadFile_MissingFile(t *testing.T) {
	t.Parallel()

	rc, errc := ReadFile(t.Context(), noopLogger{}, filepath.Join(t.TempDir(), "missing.json"))

	if _, ok := <-rc; ok {
		t.Error("missing file produced a record")
	}
	if err := <-errc; !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile error = %v, want %v", err, fs.ErrNotExist)
	}
}
