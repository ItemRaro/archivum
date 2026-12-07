package wui

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// TestDecodeIcon: addon icons may be .png/.jpg too (Chattynator,
// DialogKey); sizes are checked before decoding, garbage fails.
func TestDecodeIcon(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	img.Set(5, 5, color.NRGBA{255, 0, 0, 255})
	var p, j bytes.Buffer
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	for ext, data := range map[string][]byte{".png": p.Bytes(), ".PNG": p.Bytes(), ".jpg": j.Bytes(), ".jpeg": j.Bytes()} {
		got, err := decodeIcon(bytes.NewReader(data), ext)
		if err != nil || got.Bounds().Dx() != 128 {
			t.Fatalf("%s: %v", ext, err)
		}
	}
	if _, err := decodeIcon(bytes.NewReader(p.Bytes()), ".blp"); err == nil {
		t.Fatal(".blp decoded")
	}
	if _, err := decodeIcon(bytes.NewReader([]byte("not an image")), ".png"); err == nil {
		t.Fatal("garbage decoded")
	}
	// a small file claiming a huge image is refused before decoding
	big := image.NewGray(image.Rect(0, 0, maxIconSide+1, 1))
	var b bytes.Buffer
	if err := png.Encode(&b, big); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeIcon(bytes.NewReader(b.Bytes()), ".png"); err == nil {
		t.Fatal("oversized icon decoded")
	}
}
