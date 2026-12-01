package wui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// TrayIcon draws the archivum logo (frontend/img/logo.svg: a box with a
// lid and a handle) as a size x size PNG for the system tray, which wants
// raster bytes. Drawn in Go so no extra asset or image library is needed.
func TrayIcon(size int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size) / 32 // the SVG's viewBox is 32x32
	rect := func(x, y, w, h, r float64, c color.NRGBA) {
		x0, y0, x1, y1 := x*s, y*s, (x+w)*s, (y+h)*s
		r *= s
		for py := int(y0); py < int(y1+0.999) && py < size; py++ {
			for px := int(x0); px < int(x1+0.999) && px < size; px++ {
				cx, cy := float64(px)+0.5, float64(py)+0.5
				if cx < x0 || cx > x1 || cy < y0 || cy > y1 {
					continue
				}
				// rounded corners: outside the corner circle = skip
				dx := max(x0+r-cx, cx-(x1-r), 0)
				dy := max(y0+r-cy, cy-(y1-r), 0)
				if dx*dx+dy*dy > r*r {
					continue
				}
				img.SetNRGBA(px, py, c)
			}
		}
	}
	rect(3, 6, 26, 22, 4, color.NRGBA{0x5b, 0x8c, 0xff, 0xff})
	rect(6, 3, 20, 6, 2, color.NRGBA{0x7a, 0xa2, 0xff, 0xff})
	rect(11, 13, 10, 3, 1.5, color.NRGBA{0xff, 0xff, 0xff, 0xff})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // encoding an in-memory NRGBA image cannot fail
	}
	return buf.Bytes()
}
