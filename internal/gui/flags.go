package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"fyne.io/fyne/v2"

	"shiva.ddns.net/aerona-bot/archivum/internal/i18n"
)

// Flags are drawn in code (no image files, no emoji font needed).
var flags = map[string]fyne.Resource{
	i18n.EN: flagPNG("flag-en.png", drawUS),
	i18n.PT: flagPNG("flag-pt-BR.png", drawBR),
}

func flagIcon(lang string) fyne.Resource { return flags[lang] }

const flagW, flagH = 60, 42

func flagPNG(name string, draw func(x, y int) color.RGBA) fyne.Resource {
	img := image.NewRGBA(image.Rect(0, 0, flagW, flagH))
	for y := 0; y < flagH; y++ {
		for x := 0; x < flagW; x++ {
			img.SetRGBA(x, y, draw(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // encoding an in-memory RGBA image cannot fail
	}
	return fyne.NewStaticResource(name, buf.Bytes())
}

func drawBR(x, y int) color.RGBA {
	cx, cy := float64(flagW)/2, float64(flagH)/2
	dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
	if dx*dx+dy*dy <= 9.5*9.5 {
		if y >= int(cy)-1 && y <= int(cy) && x > int(cx)-9 && x < int(cx)+9 {
			return color.RGBA{255, 255, 255, 255} // the band
		}
		return color.RGBA{0, 39, 118, 255}
	}
	if abs(dx)/(cx-5)+abs(dy)/(cy-4) <= 1 {
		return color.RGBA{254, 221, 0, 255}
	}
	return color.RGBA{0, 151, 57, 255}
}

func drawUS(x, y int) color.RGBA {
	stripe := y * 13 / flagH
	if x < flagW*2/5 && stripe < 7 {
		if x%6 == 3 && y%5 == 2 {
			return color.RGBA{255, 255, 255, 255} // stars, roughly
		}
		return color.RGBA{10, 49, 97, 255}
	}
	if stripe%2 == 0 {
		return color.RGBA{179, 25, 66, 255}
	}
	return color.RGBA{255, 255, 255, 255}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
