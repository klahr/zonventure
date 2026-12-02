package imageutil

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func imageReq(t *testing.T, mime string, body []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="p"`)
	h.Set("Content-Type", mime)
	fw, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(body)
	mw.Close()
	r := httptest.NewRequest("POST", "/", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r
}

func TestReadUpload(t *testing.T) {
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 40, 20)))

	w := httptest.NewRecorder()
	data, mime, ok := ReadUpload(w, imageReq(t, "image/png", pic.Bytes()), 16)
	if !ok || mime != "image/png" || len(data) == 0 {
		t.Fatalf("ok=%v mime=%q body=%s", ok, mime, w.Body)
	}

	w = httptest.NewRecorder()
	if _, _, ok := ReadUpload(w, imageReq(t, "application/pdf", pic.Bytes()), 16); ok || !strings.Contains(w.Body.String(), "image_type") {
		t.Fatalf("pdf: ok=%v body=%s", ok, w.Body)
	}

	// Decoder detail is logged, never sent.
	w = httptest.NewRecorder()
	if _, _, ok := ReadUpload(w, imageReq(t, "image/png", []byte("garbage")), 16); ok || w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "image_unreadable") || strings.Contains(w.Body.String(), "png:") {
		t.Fatalf("garbage: ok=%v code=%d body=%s", ok, w.Code, w.Body)
	}
}
