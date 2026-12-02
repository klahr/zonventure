package imageutil

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/klahr/zonventure/internal/httpx"
)

// MaxUploadBytes is the per-image upload cap. Defaults to 5 MiB; an
// operator can lower it for a small self-host box (or raise it for a
// dedicated arranger machine) by setting ZV_MAX_IMAGE_BYTES. Anything
// non-positive falls back to the default — the gate is "explicit
// override or sane default", never "no cap".
var MaxUploadBytes int64 = func() int64 {
	const def int64 = 5 * 1024 * 1024
	if s := os.Getenv("ZV_MAX_IMAGE_BYTES"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return def
}()

// ReadUpload reads the multipart `file` field as an image under
// MaxUploadBytes and normalises it with NormalizeUpload (re-encoding
// defangs polyglots; SVG is rasterised). It writes the error response
// itself when it can't; a decoder error is logged, never sent, since
// its text can carry decoder internals. This is the one place the
// image-upload policy lives — every picture route goes through it.
func ReadUpload(w http.ResponseWriter, r *http.Request, maxDim int) (data []byte, mime string, ok bool) {
	raw, hdr, ok := httpx.ReadUpload(w, r, "file", MaxUploadBytes)
	if !ok {
		return nil, "", false
	}
	data, mime, err := NormalizeUpload(raw, hdr.Header.Get("Content-Type"), maxDim)
	if errors.Is(err, ErrUnsupportedMIME) {
		httpx.JSON(w, http.StatusBadRequest, map[string]string{"error": "use a PNG, JPEG, WebP or SVG picture", "code": "image_type"})
		return nil, "", false
	}
	if err != nil {
		log.Printf("imageutil.upload: unreadable image: %v", err)
		httpx.JSON(w, http.StatusBadRequest, map[string]string{"error": "the picture could not be read", "code": "image_unreadable"})
		return nil, "", false
	}
	return data, mime, true
}
