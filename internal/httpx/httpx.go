// Package httpx has tiny helpers for JSON request/response handling so
// handlers don't need to repeat the same encoding boilerplate.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"time"
)

// JSON writes v as JSON with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("httpx: encode: %v", err)
	}
}

// Error writes a JSON error object with the given status and message.
func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// ServerErr writes a generic public-facing message and logs the
// internal err for operator debugging. Use this anywhere a 5xx
// response (or a 409 backed by a DB-engine error) would otherwise
// echo a Postgres / external-service message verbatim and leak
// schema names, constraint names, or co-tenant row values to the
// caller. The msg should be the user-facing summary ("save failed");
// err goes to the log only.
func ServerErr(w http.ResponseWriter, status int, msg string, err error) {
	if err != nil {
		log.Printf("httpx.server_err: %s: %v", msg, err)
	}
	Error(w, status, msg)
}

// DecodeJSON decodes a JSON request body into dst, enforcing a 1 MiB limit
// and rejecting unknown fields. Returns a user-safe error string via Error
// on failure (the caller should still return after calling this).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			Error(w, http.StatusBadRequest, "empty request body")
		} else {
			Error(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		}
		return false
	}
	return true
}

// ExtendDeadlines lifts the server-wide read/write timeouts for one
// request whose body or response is too large for them on a slow
// mobile link (uploads, exports, video). Best-effort: a writer that
// can't reach the connection keeps the server defaults.
func ExtendDeadlines(w http.ResponseWriter, d time.Duration) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(d)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
}

// ReadUpload reads the multipart file in field from r, capped at max
// bytes, and writes the error response itself when it can't: 400 for a
// malformed form or a missing field, 413 (code "too_long") for a file
// over max. The cap is checked three ways — the body reader, the
// client-declared hdr.Size, and the bytes actually read — because the
// declared size is advisory. On ok the caller has the bytes and the
// part's header (Content-Type, Filename).
func ReadUpload(w http.ResponseWriter, r *http.Request, field string, max int64) (data []byte, hdr *multipart.FileHeader, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, max+(1<<20))
	if err := r.ParseMultipartForm(max); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			uploadTooLarge(w)
			return nil, nil, false
		}
		Error(w, http.StatusBadRequest, "bad multipart form")
		return nil, nil, false
	}
	f, hdr, err := r.FormFile(field)
	if err != nil {
		Error(w, http.StatusBadRequest, field+" field required")
		return nil, nil, false
	}
	defer f.Close()
	if hdr.Size > max {
		uploadTooLarge(w)
		return nil, nil, false
	}
	data, err = io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		ServerErr(w, http.StatusInternalServerError, "read failed", err)
		return nil, nil, false
	}
	if int64(len(data)) > max {
		uploadTooLarge(w)
		return nil, nil, false
	}
	return data, hdr, true
}

func uploadTooLarge(w http.ResponseWriter) {
	JSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "the file is too large", "code": "too_long"})
}
