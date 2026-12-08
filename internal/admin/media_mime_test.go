package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/klahr/zonventure/internal/graph"
)

// TestImportGraphSniffsAudioVideo refuses imported audio or video whose
// bytes aren't that kind, whatever the archive's mime_type says — the
// stored type must never be the archive's string, which could carry an
// active second type that /media/ would serve.
func TestImportGraphSniffsAudioVideo(t *testing.T) {
	t.Parallel()
	html := []byte("<!DOCTYPE html><html><script>alert(1)</script></html>")
	for _, m := range []exportGraphMedia{
		{ID: 1, Kind: graph.MediaAudio, File: "x", MimeType: "audio/mpeg,text/html"},
		{ID: 1, Kind: graph.MediaAudio, File: "x", MimeType: "audio/mpeg"},
		{ID: 1, Kind: graph.MediaVideo, File: "x", MimeType: "video/mp4,text/html"},
	} {
		env := &graph.Envelope{Format: graph.FormatV2}
		_, err := importGraph(context.Background(), nil, 1, 1, env, []exportGraphMedia{m}, map[string][]byte{"x": html}, false)
		if err == nil || !strings.Contains(err.Error(), "is not "+string(m.Kind)) {
			t.Errorf("import %s %q: %v, want a refusal", m.Kind, m.MimeType, err)
		}
	}
}

func TestServedMediaType(t *testing.T) {
	t.Parallel()
	for stored, want := range map[string]string{
		"audio/mpeg":              "audio/mpeg",
		"video/mp4":               "video/mp4",
		"image/png":               "image/png",
		"application/pdf":         "application/pdf",
		"audio/wave; codecs=1":    "audio/wave",
		"audio/mpeg,text/html":    "application/octet-stream",
		"text/html":               "application/octet-stream",
		"image/svg+xml":           "application/octet-stream",
		"audio/mpeg\r\ntext/html": "application/octet-stream",
		"":                        "application/octet-stream",
	} {
		if got := servedMediaType(stored); got != want {
			t.Errorf("servedMediaType(%q) = %q, want %q", stored, got, want)
		}
	}
}
