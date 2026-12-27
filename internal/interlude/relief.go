package interlude

import (
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
)

// DrawRelief uses the highest walkable layer at 64 world units per sample.
// The palette is illustrative. Elevation does not establish a traversable route.
func DrawRelief(dst io.Writer, dir string) error {
	geo, err := loadRegion(dir)
	if err != nil {
		return err
	}
	const w, h = 11 * 512, 16 * 512
	heights := make([]int16, w*h)
	for y := range h {
		for x := range w {
			v, ok := geo.nearest(point{int32(x*64 - 131072 + 32), int32(y*64 - 262144 + 32), 32767})
			if !ok {
				v.z = -9999
			}
			heights[y*w+x] = int16(v.z)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := y*w + x
			z := int(heights[i])
			d := func(dx, dy int) float64 {
				k := max(0, min(h-1, y+dy))*w + max(0, min(w-1, x+dx))
				return float64(max(-600, min(600, int(heights[k])-z)))
			}
			diff := d(-1, 0) + d(0, -1) - d(1, 0) - d(0, 1)
			slope := math.Abs(d(1, 0)) + math.Abs(d(0, 1))
			shade := .96 + .34*math.Tanh(diff/190) + .16*math.Tanh((d(-5, -5)-d(5, 5))/390)
			c := color.RGBA{128, 151, 104, 255}
			switch {
			case z < -3850:
				c = color.RGBA{66, 121, 147, 255}
				shade = 1
			case z < -3750:
				c = color.RGBA{205, 195, 146, 255}
			case z > 1300:
				c = color.RGBA{201, 207, 197, 255}
			case slope > 150 || z > 0:
				c = color.RGBA{152, 141, 118, 255}
			case z > -1600:
				c = color.RGBA{99, 129, 100, 255}
			case slope < 10:
				c = color.RGBA{162, 173, 114, 255}
			}
			channel := func(v uint8) uint8 { return uint8(min(255, float64(v)*shade)) }
			img.SetRGBA(x, y, color.RGBA{channel(c.R), channel(c.G), channel(c.B), 255})
		}
	}
	return jpeg.Encode(dst, img, &jpeg.Options{Quality: 86})
}
