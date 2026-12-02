// Package qrpng renders text as a QR code PNG.
package qrpng

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/boombuler/barcode/qr"
)

// quietZone is the border, in modules, the QR spec requires around the code.
const quietZone = 4

// Encode returns a size×size PNG of text as a QR code with medium (~15%)
// error correction and a standard quiet zone. If size is too small to give
// each module at least one pixel, the image grows to fit.
func Encode(text string, size int) ([]byte, error) {
	code, err := qr.Encode(text, qr.M, qr.Auto)
	if err != nil {
		return nil, err
	}
	b := code.Bounds()
	modules := b.Dx()
	total := modules + 2*quietZone
	if size < total {
		size = total
	}
	scale := size / total
	offset := (size - modules*scale) / 2

	img := image.NewPaletted(image.Rect(0, 0, size, size), color.Palette{color.White, color.Black})
	for y := range modules {
		for x := range modules {
			if r, _, _, _ := code.At(b.Min.X+x, b.Min.Y+y).RGBA(); r != 0 {
				continue // light module; background is already white
			}
			x0, y0 := offset+x*scale, offset+y*scale
			for py := y0; py < y0+scale; py++ {
				for px := x0; px < x0+scale; px++ {
					img.SetColorIndex(px, py, 1)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
