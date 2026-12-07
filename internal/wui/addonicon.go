package wui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/tga"
)

// iconSide is the size the addon icons are sent at (shown at 36-48 px).
const iconSide = 64

// addonIcons fills Icon for groups whose .toc names a readable icon
// (.tga, .png, .jpg)
// in dir (Interface/AddOns). Decoded once per file state (iconCache).
func (a *App) addonIcons(dir string, groups []AddonGroup) {
	for i := range groups {
		if groups[i].iconPath == "" {
			continue
		}
		if f := addons.IconFile(dir, groups[i].iconPath); f != "" {
			groups[i].Icon = a.addonIcon(f)
		}
	}
}

func (a *App) addonIcon(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := "addon:" + path
	a.mu.Lock()
	c, ok := a.icons[key]
	a.mu.Unlock()
	if ok && c.mod == st.ModTime().UnixNano() && c.size == st.Size() {
		return c.url
	}
	url := ""
	if f, err := os.Open(path); err == nil {
		img, derr := decodeIcon(f, filepath.Ext(path))
		_ = f.Close()
		if derr == nil {
			var buf bytes.Buffer
			if png.Encode(&buf, shrink(img, iconSide)) == nil {
				url = "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
			}
		}
	}
	a.mu.Lock()
	a.icons[key] = iconCache{mod: st.ModTime().UnixNano(), size: st.Size(), url: url}
	a.mu.Unlock()
	return url
}

// maxIconSide caps PNG/JPEG icons before decoding (an addon's file is
// untrusted: a tiny file can claim a huge image).
const maxIconSide = 4096

// decodeIcon reads a .tga, .png or .jpg/.jpeg addon icon.
func decodeIcon(f io.ReadSeeker, ext string) (image.Image, error) {
	var cfg func(io.Reader) (image.Config, error)
	var dec func(io.Reader) (image.Image, error)
	switch strings.ToLower(ext) {
	case ".tga":
		return tga.Decode(f)
	case ".png":
		cfg, dec = png.DecodeConfig, png.Decode
	case ".jpg", ".jpeg":
		cfg, dec = jpeg.DecodeConfig, jpeg.Decode
	default:
		return nil, fmt.Errorf("unsupported icon type %q", ext)
	}
	c, err := cfg(f)
	if err != nil {
		return nil, err
	}
	if c.Width <= 0 || c.Height <= 0 || c.Width > maxIconSide || c.Height > maxIconSide {
		return nil, fmt.Errorf("icon is %dx%d", c.Width, c.Height)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return dec(f)
}

// shrink scales img down to fit side x side (box average); smaller images
// are kept as they are.
func shrink(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= side && h <= side {
		return img
	}
	nw, nh := side, side
	if w > h {
		nh = max(1, h*side/w)
	} else {
		nw = max(1, w*side/h)
	}
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for y := range nh {
		y0, y1 := b.Min.Y+y*h/nh, b.Min.Y+(y+1)*h/nh
		for x := range nw {
			x0, x1 := b.Min.X+x*w/nw, b.Min.X+(x+1)*w/nw
			var r, g, bl, al, n uint64
			for yy := y0; yy < max(y1, y0+1); yy++ {
				for xx := x0; xx < max(x1, x0+1); xx++ {
					cr, cg, cb, ca := img.At(xx, yy).RGBA()
					r, g, bl, al, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), al+uint64(ca), n+1
				}
			}
			// premultiplied average -> straight alpha
			o := out.PixOffset(x, y)
			a := al / n
			out.Pix[o+3] = uint8(a >> 8)
			if a > 0 {
				out.Pix[o+0] = uint8(min(255, r*255/al))
				out.Pix[o+1] = uint8(min(255, g*255/al))
				out.Pix[o+2] = uint8(min(255, bl*255/al))
			}
		}
	}
	return out
}
