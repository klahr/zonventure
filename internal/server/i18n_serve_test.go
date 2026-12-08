package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// /i18n.js carries every locale's dictionary, so it must be cacheable,
// revalidatable and gzipped rather than re-downloaded raw on every page.
func TestServeRenderedI18n_CachedAndGzipped(t *testing.T) {
	if err := initI18nFromJSON(); err != nil {
		t.Fatal(err)
	}
	h := serveRenderedI18n()

	req := httptest.NewRequest("GET", "/i18n.js", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if cc := rec.Header().Get("Cache-Control"); cc == "no-store" || cc == "" {
		t.Errorf("Cache-Control = %q, want a cacheable policy", cc)
	}
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", rec.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if !bytes.Equal(body, renderedI18nJS) {
		t.Error("gunzipped body differs from the rendered i18n.js")
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}

	req = httptest.NewRequest("GET", "/i18n.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Errorf("revalidation status = %d, want 304", rec.Code)
	}
}
