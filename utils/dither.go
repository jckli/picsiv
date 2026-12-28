package utils

import (
	"image"
	"image/color"
)

type rgb [3]int32

// Each cell stores only colors that could be closest to a pixel in it.
// Keeping palette order preserves the standard library's tie breaking.
type paletteIndex struct {
	colors []rgb
	cells  [4096][]byte
}

func indexPalette(palette color.Palette) *paletteIndex {
	index := &paletteIndex{colors: make([]rgb, len(palette))}
	for i, c := range palette {
		r, g, b, _ := c.RGBA()
		index.colors[i] = rgb{int32(r), int32(g), int32(b)}
	}
	var distances [256]uint32
	for cell := range index.cells {
		center := rgb{int32(cell>>8)*4096 + 2048, int32(cell>>4&15)*4096 + 2048, int32(cell&15)*4096 + 2048}
		best := ^uint32(0)
		var closest rgb
		for i, c := range index.colors {
			d := distance(center, c)
			distances[i] = d
			if d < best {
				best, closest = d, c
			}
		}
		// Within half a cell the squared-distance gap can shrink by at most
		// 2*2048/4 per unit of color separation, plus rounding on three axes.
		for i, c := range index.colors {
			var separation int32
			for k, v := range c {
				separation += max(v-closest[k], closest[k]-v)
			}
			if distances[i]-best <= uint32(separation)*1024+3 {
				index.cells[cell] = append(index.cells[cell], byte(i))
			}
		}
	}
	return index
}

func square(d int32) uint32 {
	return uint32(d*d) >> 2
}

func distance(p, c rgb) uint32 {
	return square(p[0]-c[0]) + square(p[1]-c[1]) + square(p[2]-c[2])
}

func (index *paletteIndex) nearest(p rgb) byte {
	cell := p[0]>>12<<8 | p[1]>>12<<4 | p[2]>>12
	best := ^uint32(0)
	var chosen byte
	for _, i := range index.cells[cell] {
		d := distance(p, index.colors[i])
		if d < best {
			best, chosen = d, i
		}
	}
	return chosen
}

// Floyd–Steinberg diffusion for opaque JPEG frames, using Go's 16-bit color
// arithmetic so the indexed output matches image/draw.FloydSteinberg.
func (index *paletteIndex) dither(dst *image.Paletted, src image.Image) {
	width := dst.Rect.Dx()
	current, next := make([]rgb, width+2), make([]rgb, width+2)
	at := func(x, y int) (uint32, uint32, uint32, uint32) { return src.At(x, y).RGBA() }
	if jpeg, ok := src.(*image.YCbCr); ok {
		at = func(x, y int) (uint32, uint32, uint32, uint32) { return jpeg.YCbCrAt(x, y).RGBA() }
	}
	for y := range dst.Rect.Dy() {
		for x := range width {
			r, g, b, _ := at(x, y)
			p := rgb{int32(r), int32(g), int32(b)}
			for k := range p {
				p[k] = min(65535, max(0, p[k]+current[x+1][k]/16))
			}
			i := index.nearest(p)
			dst.Pix[y*width+x] = i
			for k, v := range p {
				diff := v - index.colors[i][k]
				current[x+2][k] += diff * 7
				next[x][k] += diff * 3
				next[x+1][k] += diff * 5
				next[x+2][k] += diff
			}
		}
		current, next = next, current
		clear(next)
	}
}
