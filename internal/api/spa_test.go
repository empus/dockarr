package api

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// The web app manifest is served as one, so phones offer to install dockarr;
// unknown paths fall back to index.html for the SPA's routes.
func TestSPA(t *testing.T) {
	h := spaHandler(fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>")},
		"manifest.webmanifest": {Data: []byte(`{"name":"dockarr"}`)},
	})
	for path, want := range map[string]string{
		"/manifest.webmanifest": "application/manifest+json",
		"/downloads":            "text/html; charset=utf-8",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if got := rec.Header().Get("Content-Type"); rec.Code != 200 || got != want {
			t.Errorf("%s: %d %q, want %q", path, rec.Code, got, want)
		}
	}
}
