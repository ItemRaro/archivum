package tga

import (
	"bytes"
	"image/color"
	"testing"
)

// header builds an 18-byte TGA header.
func header(kind byte, w, h int, bpp, desc byte) []byte {
	return []byte{0, 0, kind, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		byte(w), byte(w >> 8), byte(h), byte(h >> 8), bpp, desc}
}

func TestDecodeUncompressedBottomUp(t *testing.T) {
	// 2x2, 24 bpp, bottom-up: first row in the file is the bottom row.
	b := header(2, 2, 2, 24, 0)
	b = append(b,
		0, 0, 255, 0, 255, 0, // bottom: red, green (BGR)
		255, 0, 0, 255, 255, 255) // top: blue, white
	img, err := Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	want := map[[2]int]color.NRGBA{
		{0, 0}: {0, 0, 255, 255}, {1, 0}: {255, 255, 255, 255},
		{0, 1}: {255, 0, 0, 255}, {1, 1}: {0, 255, 0, 255},
	}
	for p, c := range want {
		if got := color.NRGBAModel.Convert(img.At(p[0], p[1])); got != c {
			t.Errorf("pixel %v = %v, want %v", p, got, c)
		}
	}
}

func TestDecodeRLE32TopDownAlpha(t *testing.T) {
	// 3x1, 32 bpp RLE, top-down, 8 alpha bits: run of 2 + 1 raw pixel.
	b := header(10, 3, 1, 32, 0x28)
	b = append(b, 0x81, 10, 20, 30, 128, 0x00, 1, 2, 3, 0)
	img, err := Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{30, 20, 10, 128}) {
		t.Errorf("run pixel = %v", got)
	}
	if got := color.NRGBAModel.Convert(img.At(2, 0)); got != (color.NRGBA{3, 2, 1, 0}) {
		t.Errorf("raw pixel = %v", got)
	}
}

func TestDecodeRejects(t *testing.T) {
	cases := map[string][]byte{
		"short header":   {0, 0, 2},
		"colormap":       append(header(1, 1, 1, 8, 0), 0),
		"too big":        header(2, 4096, 1, 24, 0),
		"zero size":      header(2, 0, 1, 24, 0),
		"16 bpp":         append(header(2, 1, 1, 16, 0), 0, 0),
		"truncated data": append(header(2, 2, 2, 24, 0), 1, 2, 3),
		"rle overrun":    append(header(10, 1, 1, 24, 0), 0x85, 1, 2, 3),
	}
	for name, b := range cases {
		if _, err := Decode(bytes.NewReader(b)); err == nil {
			t.Errorf("%s: decoded, want error", name)
		}
	}
}
