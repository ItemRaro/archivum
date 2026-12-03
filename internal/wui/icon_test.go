package wui

import (
	"bytes"
	"image/png"
	"testing"
)

// TestIcons checks the embedded tray/window icons: right size, round
// (transparent corners) and the emblem's gold ring at the top edge.
func TestIcons(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		size int
	}{{"tray", TrayIcon(), 64}, {"app", AppIcon(), 256}} {
		img, err := png.Decode(bytes.NewReader(c.data))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if b := img.Bounds(); b.Dx() != c.size || b.Dy() != c.size {
			t.Fatalf("%s: size %v, want %d", c.name, b, c.size)
		}
		for _, p := range [][2]int{{0, 0}, {c.size - 1, 0}, {0, c.size - 1}, {c.size - 1, c.size - 1}} {
			if _, _, _, a := img.At(p[0], p[1]).RGBA(); a != 0 {
				t.Errorf("%s: corner %v not transparent", c.name, p)
			}
		}
		// the ring's gold band, ~6% below the top in the middle
		r, g, b, a := img.At(c.size/2, c.size*6/100).RGBA()
		if a>>8 < 200 || r>>8 < 120 || r < b || g < b {
			t.Errorf("%s: no gold ring at the top: %d %d %d %d", c.name, r>>8, g>>8, b>>8, a>>8)
		}
	}
}
