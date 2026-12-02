package kad

// Rasterized material difference, for the visual report.
//
// A drawing's material is the even-odd fill of all of its polygons: the plate outline minus
// every cut-out. Rasterizing the expected and the actual material onto the same grid shows
// where material was added or removed, and how much, whatever happened to the vertices.

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
)

var (
	colBoth    = color.RGBA{0xd5, 0xdb, 0xe5, 0xff} // material in both drawings
	colRemoved = color.RGBA{0xd6, 0x27, 0x28, 0xff} // material only in the expected drawing
	colAdded   = color.RGBA{0x1f, 0x6f, 0xd1, 0xff} // material only in the actual drawing
	colNone    = color.RGBA{0xff, 0xff, 0xff, 0x00}
)

// rasterScale picks pixels per drawing unit so the larger side is at most 1600 px and no
// finer than 20 px/mm.
func rasterScale(fr box) float64 {
	side := math.Max(fr.W(), fr.H())
	if side <= 0 {
		return 1
	}
	return math.Min(20, 1600/side)
}

// rasterize fills the polygons with the even-odd rule, sampling each pixel at its centre.
func rasterize(polys []poly, fr box, scale float64, w, h int) []bool {
	rows := make([][]float64, h)
	for _, p := range polys {
		n := len(p.Pts)
		for i := 0; i < n; i++ {
			a, b := p.Pts[i], p.Pts[(i+1)%n]
			ax, ay := (a.X-fr.MinX)*scale, (a.Y-fr.MinY)*scale
			bx, by := (b.X-fr.MinX)*scale, (b.Y-fr.MinY)*scale
			if ay == by {
				continue
			}
			lo, hi := math.Min(ay, by), math.Max(ay, by)
			r0 := int(math.Ceil(lo - 0.5))
			r1 := int(math.Ceil(hi-0.5)) - 1
			if r0 < 0 {
				r0 = 0
			}
			if r1 > h-1 {
				r1 = h - 1
			}
			for r := r0; r <= r1; r++ {
				yc := float64(r) + 0.5
				rows[r] = append(rows[r], ax+(yc-ay)*(bx-ax)/(by-ay))
			}
		}
	}
	mask := make([]bool, w*h)
	for r, xs := range rows {
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			c0 := int(math.Ceil(xs[i] - 0.5))
			c1 := int(math.Ceil(xs[i+1]-0.5)) - 1
			if c0 < 0 {
				c0 = 0
			}
			if c1 > w-1 {
				c1 = w - 1
			}
			for c := c0; c <= c1; c++ {
				mask[r*w+c] = true
			}
		}
	}
	return mask
}

// materialDiff rasterizes both drawings over the frame and returns a PNG of the difference
// and the area, in square drawing units, of material that was added or removed.
func materialDiff(exp, act *drawing, fr box) (pngData []byte, diffArea float64, err error) {
	scale := rasterScale(fr)
	w := int(math.Ceil(fr.W() * scale))
	h := int(math.Ceil(fr.H() * scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	em := rasterize(exp.Polys, fr, scale, w, h)
	am := rasterize(act.Polys, fr, scale, w, h)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	diff := 0
	for i := range em {
		c := colNone
		switch {
		case em[i] && am[i]:
			c = colBoth
		case em[i]:
			c, diff = colRemoved, diff+1
		case am[i]:
			c, diff = colAdded, diff+1
		}
		img.SetRGBA(i%w, i/w, c)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), float64(diff) / (scale * scale), nil
}
