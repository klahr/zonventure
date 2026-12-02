package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Every server-rendered marketing page gets the theme pre-paint script
// through {{THEME_INIT}}; a page that forgets the substitution would
// leak the placeholder and flash the wrong theme.
func TestThemeInitScriptRendered(t *testing.T) {
	check := func(t *testing.T, body string) {
		t.Helper()
		if strings.Contains(body, "{{THEME_INIT}}") {
			t.Fatal("{{THEME_INIT}} placeholder left unreplaced")
		}
		if !strings.Contains(body, themeInitScript) {
			t.Fatal("theme pre-paint script missing")
		}
	}
	t.Run("404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		renderErrorPage(rec, httptest.NewRequest("GET", "/nope", nil), http.StatusNotFound, "t", "h", "b")
		check(t, rec.Body.String())
	})
	t.Run("landing", func(t *testing.T) {
		check(t, string(buildLandingBody("en", "https://example.test", "Acme", "")))
	})
	for _, p := range []string{"web/pricing.html", "web/manual.html"} {
		t.Run(p, func(t *testing.T) {
			rec := httptest.NewRecorder()
			renderTopbarPage(rec, httptest.NewRequest("GET", "/", nil), p)
			check(t, rec.Body.String())
		})
	}
	for _, p := range []string{"privacy.html", "terms.html"} {
		t.Run(p, func(t *testing.T) {
			rec := httptest.NewRecorder()
			renderLegalPage(rec, p, "en", LegalConfig{})
			check(t, rec.Body.String())
		})
	}
}
