package admin

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func buildZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSplitImportZipAcceptsNormalArchive(t *testing.T) {
	data := buildZip(t, map[string][]byte{
		"adventure.json": []byte(`{"format":"x"}`),
		"g1.png":         []byte("png"),
	})
	m, assets, err := splitImportZip(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(m) != `{"format":"x"}` || string(assets["g1.png"]) != "png" {
		t.Fatalf("unexpected contents: %q %v", m, assets)
	}
}

func TestSplitImportZipRejectsTotalSizeOverBudget(t *testing.T) {
	// Each entry is highly compressible and under the old per-entry cap,
	// but together they exceed the total decompressed budget.
	chunk := bytes.Repeat([]byte{0}, int(maxImportUncompressedBytes/4)+1)
	entries := map[string][]byte{"adventure.json": []byte(`{}`)}
	for i := range 4 {
		entries[fmt.Sprintf("g%d.bin", i)] = chunk
	}
	data := buildZip(t, entries)
	if int64(len(data)) > maxImportZipBytes {
		t.Fatalf("test archive unexpectedly large: %d", len(data))
	}
	_, _, err := splitImportZip(data)
	if err == nil || !strings.Contains(err.Error(), "allowed size") {
		t.Fatalf("expected size-budget error, got %v", err)
	}
}

func TestSplitImportZipRejectsTooManyEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i <= maxImportZipEntries; i++ {
		if _, err := zw.Create(fmt.Sprintf("e%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_, _, err := splitImportZip(buf.Bytes())
	if err == nil || !strings.Contains(err.Error(), "too many entries") {
		t.Fatalf("expected entry-count error, got %v", err)
	}
}

func TestSplitOrgImportZipRejectsTooManyEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i <= maxOrgImportZipEntries; i++ {
		if _, err := zw.Create(fmt.Sprintf("e%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_, _, err := splitOrgImportZip(buf.Bytes())
	if err == nil || !strings.Contains(err.Error(), "too many entries") {
		t.Fatalf("expected entry-count error, got %v", err)
	}
}
