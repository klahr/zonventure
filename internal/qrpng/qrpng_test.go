package qrpng

import (
	"bytes"
	"image/png"
	"testing"
)

func TestEncode(t *testing.T) {
	t.Parallel()
	for _, size := range []int{1, 320, 360, 600} {
		data, err := Encode("https://example.com/t/ABC123?x=åäö", size)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		if b.Dx() != b.Dy() || (size > 100 && b.Dx() != size) {
			t.Fatalf("size %d: got %v", size, b)
		}
		dark := func(x, y int) bool { r, _, _, _ := img.At(x, y).RGBA(); return r == 0 }
		if dark(0, 0) || dark(b.Dx()-1, b.Dy()-1) {
			t.Errorf("size %d: quiet zone corner is dark", size)
		}
		// The top-left finder pattern's outer ring must be dark somewhere
		// along the diagonal inside the quiet zone.
		found := false
		for i := range b.Dx() / 4 {
			if dark(i, i) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("size %d: no finder pattern found", size)
		}
	}
}
