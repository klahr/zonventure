package ods

import (
	"archive/zip"
	"bytes"
	"errors"
	"reflect"
	"testing"
)

func odsFile(t *testing.T, table string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("content.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:spreadsheet><table:table table:name="Sheet1">` + table + `</table:table></office:spreadsheet></office:body></office:document-content>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A row of 10,000 cells repeated 100,000 times passes the per-row and
// per-column caps on their own; the total-cells cap must reject it.
func TestReadRows_RejectsRowTimesColumnAmplification(t *testing.T) {
	data := odsFile(t, `<table:table-row table:number-rows-repeated="100000"><table:table-cell table:number-columns-repeated="10000" office:string-value="x"/></table:table-row>`)
	if _, err := (impl{}).ReadRows(bytes.NewReader(data)); !errors.Is(err, errRepeatTooLarge) {
		t.Fatalf("err = %v, want errRepeatTooLarge", err)
	}
}

// Writers pad rows with empty cells to their column limit and the
// sheet with empty rows to its row limit; neither counts against the
// caps, and interior empty cells keep their column.
func TestReadRows_TrailingEmptyPadding(t *testing.T) {
	data := odsFile(t, `
<table:table-row><table:table-cell office:string-value="Alpha"/><table:table-cell table:number-columns-repeated="2"/><table:table-cell><text:p>bob</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16384"/></table:table-row>
<table:table-row table:number-rows-repeated="1048575"><table:table-cell table:number-columns-repeated="16384"/></table:table-row>`)
	rows, err := impl{}.ReadRows(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"Alpha", "", "", "bob"}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %q, want %q", rows, want)
	}
}

func TestReadRows_RejectsWideRow(t *testing.T) {
	data := odsFile(t, `<table:table-row><table:table-cell table:number-columns-repeated="20000"/><table:table-cell office:string-value="x"/></table:table-row>`)
	if _, err := (impl{}).ReadRows(bytes.NewReader(data)); !errors.Is(err, errRepeatTooLarge) {
		t.Fatalf("err = %v, want errRepeatTooLarge", err)
	}
}
