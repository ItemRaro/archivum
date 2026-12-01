package wui

import (
	"bytes"
	"image/png"
	"testing"
)

func TestTrayIcon(t *testing.T) {
	for _, size := range []int{16, 64, 256} {
		img, err := png.Decode(bytes.NewReader(TrayIcon(size)))
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			t.Fatalf("size %d: got %v", size, b)
		}
		// corner = transparent (rounded box), centre of the handle = white,
		// box body below the handle = logo blue
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("size %d: corner not transparent", size)
		}
		px := func(x, y float64) (uint32, uint32, uint32) {
			r, g, b, _ := img.At(int(x*float64(size)/32), int(y*float64(size)/32)).RGBA()
			return r >> 8, g >> 8, b >> 8
		}
		if r, g, b := px(16, 14.5); r != 0xff || g != 0xff || b != 0xff {
			t.Errorf("size %d: handle = %x %x %x", size, r, g, b)
		}
		if r, g, b := px(16, 22); r != 0x5b || g != 0x8c || b != 0xff {
			t.Errorf("size %d: body = %x %x %x", size, r, g, b)
		}
	}
}
