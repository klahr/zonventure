package httpx

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func multipartReq(t *testing.T, field string, body []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, "x.bin")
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
	w := httptest.NewRecorder()
	data, hdr, ok := ReadUpload(w, multipartReq(t, "file", []byte("hello")), "file", 10)
	if !ok || string(data) != "hello" || hdr.Filename != "x.bin" {
		t.Fatalf("ok=%v data=%q", ok, data)
	}

	w = httptest.NewRecorder()
	if _, _, ok := ReadUpload(w, multipartReq(t, "file", []byte("hello world")), "file", 10); ok || w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "too_long") {
		t.Fatalf("over cap: ok=%v code=%d body=%s", ok, w.Code, w.Body)
	}

	w = httptest.NewRecorder()
	if _, _, ok := ReadUpload(w, multipartReq(t, "other", []byte("hi")), "file", 10); ok || w.Code != http.StatusBadRequest {
		t.Fatalf("missing field: ok=%v code=%d", ok, w.Code)
	}

	w = httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/", strings.NewReader("not multipart"))
	if _, _, ok := ReadUpload(w, r, "file", 10); ok || w.Code != http.StatusBadRequest {
		t.Fatalf("bad form: ok=%v code=%d", ok, w.Code)
	}

	// A body far past the cap trips the MaxBytesReader while parsing.
	w = httptest.NewRecorder()
	if _, _, ok := ReadUpload(w, multipartReq(t, "file", bytes.Repeat([]byte("a"), 3<<20)), "file", 10); ok || w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("huge body: ok=%v code=%d", ok, w.Code)
	}
}
