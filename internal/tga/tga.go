// Package tga decodes the TGA images WoW addons use for their icons
// (## IconTexture in the .toc). Only what addons ship: true-color and
// grayscale, uncompressed or RLE, 8/24/32 bits per pixel. Input is
// untrusted (any addon zip): sizes are capped and every read is checked.
package tga

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
)

// MaxSide caps width and height (addon icons are 64-512 px).
const MaxSide = 2048

// Decode reads one TGA image.
func Decode(r io.Reader) (image.Image, error) {
	br := bufio.NewReader(r)
	var h [18]byte
	if _, err := io.ReadFull(br, h[:]); err != nil {
		return nil, fmt.Errorf("tga header: %w", err)
	}
	idLen, cmapType, kind := int(h[0]), h[1], h[2]
	w := int(h[12]) | int(h[13])<<8
	ht := int(h[14]) | int(h[15])<<8
	bpp, desc := int(h[16]), h[17]
	if cmapType != 0 {
		return nil, errors.New("tga: color-mapped images are not supported")
	}
	gray := kind == 3 || kind == 11
	rle := kind == 10 || kind == 11
	if kind != 2 && kind != 3 && kind != 10 && kind != 11 {
		return nil, fmt.Errorf("tga: image type %d not supported", kind)
	}
	if w <= 0 || ht <= 0 || w > MaxSide || ht > MaxSide {
		return nil, fmt.Errorf("tga: bad size %dx%d", w, ht)
	}
	switch {
	case gray && bpp == 8, !gray && (bpp == 24 || bpp == 32):
	default:
		return nil, fmt.Errorf("tga: %d bits per pixel not supported", bpp)
	}
	if _, err := br.Discard(idLen); err != nil {
		return nil, fmt.Errorf("tga id: %w", err)
	}
	px := bpp / 8
	n := w * ht
	data := make([]byte, n*px)
	if rle {
		if err := readRLE(br, data, px); err != nil {
			return nil, err
		}
	} else if _, err := io.ReadFull(br, data); err != nil {
		return nil, fmt.Errorf("tga pixels: %w", err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, ht))
	topDown := desc&0x20 != 0
	rightLeft := desc&0x10 != 0
	alpha := bpp == 32 && desc&0x0f != 0
	for i := range n {
		x, y := i%w, i/w
		if !topDown {
			y = ht - 1 - y
		}
		if rightLeft {
			x = w - 1 - x
		}
		p := data[i*px : i*px+px]
		var c color.NRGBA
		switch {
		case gray:
			c = color.NRGBA{p[0], p[0], p[0], 255}
		case px == 3:
			c = color.NRGBA{p[2], p[1], p[0], 255}
		default:
			c = color.NRGBA{p[2], p[1], p[0], 255}
			if alpha {
				c.A = p[3]
			}
		}
		img.SetNRGBA(x, y, c)
	}
	return img, nil
}

// readRLE fills dst from run-length packets of px-byte pixels.
func readRLE(r *bufio.Reader, dst []byte, px int) error {
	for off := 0; off < len(dst); {
		hdr, err := r.ReadByte()
		if err != nil {
			return fmt.Errorf("tga rle: %w", err)
		}
		count := int(hdr&0x7f) + 1
		if off+count*px > len(dst) {
			return errors.New("tga rle: run past the end of the image")
		}
		if hdr&0x80 != 0 {
			var p [4]byte
			if _, err := io.ReadFull(r, p[:px]); err != nil {
				return fmt.Errorf("tga rle: %w", err)
			}
			for range count {
				copy(dst[off:], p[:px])
				off += px
			}
		} else {
			if _, err := io.ReadFull(r, dst[off:off+count*px]); err != nil {
				return fmt.Errorf("tga rle: %w", err)
			}
			off += count * px
		}
	}
	return nil
}
