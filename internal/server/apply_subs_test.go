package server

import "testing"

// A value spliced in is never expanded by a later key, and where two
// groups name the same key the first one wins.
func TestApplySubsSinglePass(t *testing.T) {
	got := applySubs([]byte("{{ORG_NAME}} {{STORE_API_BASE}} {{X}}"),
		[][2]string{{"{{ORG_NAME}}", "Acme {{STORE_API_BASE}}"}, {"{{X}}", "first"}},
		[][2]string{{"{{STORE_API_BASE}}", "/api"}, {"{{X}}", "second"}},
	)
	if want := "Acme {{STORE_API_BASE}} /api first"; got != want {
		t.Fatalf("applySubs = %q, want %q", got, want)
	}
}
