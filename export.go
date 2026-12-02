package kad

// File writers. Each plate is a set of closed polygons in millimetres, on a canvas of
// Width+2*DMZ by Height+2*DMZ with the origin at the top left and y pointing down, as in SVG.

import (
	"bytes"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
)

type exporter struct {
	contentType string
	write       func(k *KAD, layer string) ([]byte, error)
}

var exporters = map[string]*exporter{
	FormatSVG: {"image/svg+xml", writeSVG},
	FormatDXF: {"image/vnd.dxf", writeDXF},
	FormatEPS: {"application/postscript", writeEPS},
}

const mmToPt = 72 / 25.4

// canvas returns the drawing size and the polygons of a plate.
func (k *KAD) canvas(layer string) (w, h float64, polys []Path) {
	for _, p := range k.Layers[layer].KeepPolys {
		if len(p) > 0 {
			polys = append(polys, p)
		}
	}
	return k.Width + 2*k.DMZ, k.Height + 2*k.DMZ, polys
}

func appendFloat(b []byte, v float64, decimals int) []byte {
	return strconv.AppendFloat(b, v, 'f', decimals, 64)
}

var attrEscaper = strings.NewReplacer(`&`, "&amp;", `<`, "&lt;", `>`, "&gt;", `"`, "&quot;", "'", "&#39;")

// writeSVG writes the plate as SVG, with coordinates to 0.001 mm.
func writeSVG(k *KAD, layer string) ([]byte, error) {
	w, h, polys := k.canvas(layer)
	style := attrEscaper.Replace(fmt.Sprintf("%s;stroke-width:%fmm;stroke:%s", k.SvgStyle, k.LineWeight, k.LineColor))
	unit := attrEscaper.Replace(k.UOM)

	b := make([]byte, 0, 4096)
	b = append(b, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\" width=\""...)
	b = appendFloat(b, w, 3)
	b = append(b, unit+`" height="`...)
	b = appendFloat(b, h, 3)
	b = append(b, unit+`" viewBox="0 0 `...)
	b = appendFloat(b, w, 3)
	b = append(b, ' ')
	b = appendFloat(b, h, 3)
	b = append(b, "\">\n"...)
	for _, p := range polys {
		b = append(b, `<polygon points="`...)
		for i, pt := range p {
			if i > 0 {
				b = append(b, ' ')
			}
			b = appendFloat(b, pt.X, 3)
			b = append(b, ',')
			b = appendFloat(b, pt.Y, 3)
		}
		b = append(b, `" style="`+style+"\"/>\n"...)
	}
	b = append(b, "</svg>\n"...)
	return b, nil
}

// writeDXF writes the plate as an AutoCAD R12 DXF in millimetres, with y pointing up and
// each polygon as one closed POLYLINE: the simplest DXF, which CAD and laser software reads.
func writeDXF(k *KAD, layer string) ([]byte, error) {
	w, h, polys := k.canvas(layer)
	color := aciColor(k.LineColor)
	var b bytes.Buffer
	pair := func(code int, value string) { fmt.Fprintf(&b, "%d\n%s\n", code, value) }
	num := func(code int, v float64) { pair(code, string(appendFloat(nil, v, 4))) }

	pair(0, "SECTION")
	pair(2, "HEADER")
	pair(9, "$ACADVER")
	pair(1, "AC1009")
	pair(9, "$INSUNITS") // millimetres; read by newer software, ignored by R12 readers
	pair(70, "4")
	pair(9, "$MEASUREMENT") // metric
	pair(70, "1")
	pair(9, "$EXTMIN")
	num(10, 0)
	num(20, 0)
	pair(9, "$EXTMAX")
	num(10, w)
	num(20, h)
	pair(0, "ENDSEC")

	pair(0, "SECTION")
	pair(2, "ENTITIES")
	for _, p := range polys {
		pair(0, "POLYLINE")
		pair(8, "0")
		pair(62, strconv.Itoa(color))
		pair(66, "1") // vertices follow
		num(10, 0)
		num(20, 0)
		num(30, 0)
		pair(70, "1") // closed
		for _, pt := range p {
			pair(0, "VERTEX")
			pair(8, "0")
			num(10, pt.X)
			num(20, h-pt.Y)
			num(30, 0)
		}
		pair(0, "SEQEND")
		pair(8, "0")
	}
	pair(0, "ENDSEC")
	pair(0, "EOF")
	return b.Bytes(), nil
}

// writeEPS writes the plate as Encapsulated PostScript, in points with y pointing up.
func writeEPS(k *KAD, layer string) ([]byte, error) {
	w, h, polys := k.canvas(layer)
	wpt, hpt := w*mmToPt, h*mmToPt
	r, g, bl := parseColor(k.LineColor)
	var b bytes.Buffer
	fmt.Fprintf(&b, "%%!PS-Adobe-3.0 EPSF-3.0\n")
	fmt.Fprintf(&b, "%%%%Creator: kad\n")
	fmt.Fprintf(&b, "%%%%Title: %s\n", strings.Map(printableASCII, layer))
	fmt.Fprintf(&b, "%%%%BoundingBox: 0 0 %d %d\n", int(math.Ceil(wpt)), int(math.Ceil(hpt)))
	fmt.Fprintf(&b, "%%%%HiResBoundingBox: 0 0 %.4f %.4f\n", wpt, hpt)
	fmt.Fprintf(&b, "%%%%LanguageLevel: 2\n%%%%Pages: 1\n%%%%EndComments\n")
	fmt.Fprintf(&b, "%%%%BeginProlog\n/m { moveto } bind def\n/l { lineto } bind def\n/z { closepath } bind def\n%%%%EndProlog\n")
	fmt.Fprintf(&b, "%%%%Page: 1 1\ngsave\n")
	fmt.Fprintf(&b, "%.4f %.4f %.4f setrgbcolor\n", float64(r)/255, float64(g)/255, float64(bl)/255)
	fmt.Fprintf(&b, "%.4f setlinewidth\n1 setlinejoin\n1 setlinecap\nnewpath\n", k.LineWeight*mmToPt)
	line := make([]byte, 0, 64)
	for _, p := range polys {
		for i, pt := range p {
			line = appendFloat(line[:0], pt.X*mmToPt, 3)
			line = append(line, ' ')
			line = appendFloat(line, (h-pt.Y)*mmToPt, 3)
			if i == 0 {
				line = append(line, " m\n"...)
			} else {
				line = append(line, " l\n"...)
			}
			b.Write(line)
		}
		b.WriteString("z\n")
	}
	b.WriteString("stroke\ngrestore\nshowpage\n%%EOF\n")
	return b.Bytes(), nil
}

func printableASCII(r rune) rune {
	if r < 0x20 || r > 0x7e {
		return '_'
	}
	return r
}

var namedColors = map[string][3]uint8{
	"black": {0, 0, 0}, "white": {255, 255, 255}, "red": {255, 0, 0}, "lime": {0, 255, 0},
	"green": {0, 128, 0}, "blue": {0, 0, 255}, "yellow": {255, 255, 0}, "cyan": {0, 255, 255},
	"aqua": {0, 255, 255}, "magenta": {255, 0, 255}, "fuchsia": {255, 0, 255}, "gray": {128, 128, 128},
	"grey": {128, 128, 128}, "silver": {192, 192, 192}, "maroon": {128, 0, 0}, "olive": {128, 128, 0},
	"navy": {0, 0, 128}, "purple": {128, 0, 128}, "teal": {0, 128, 128}, "orange": {255, 165, 0},
}

// parseColor reads a colour name or a #rgb / #rrggbb value. Anything else is black.
func parseColor(s string) (r, g, b uint8) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := namedColors[s]; ok {
		return c[0], c[1], c[2]
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if v, err := strconv.ParseUint(hex, 16, 32); err == nil && len(hex) == 6 {
			return uint8(v >> 16), uint8(v >> 8), uint8(v)
		}
	}
	if s != "" {
		log.Printf("unknown line colour %q: using black for DXF and EPS", s)
	}
	return 0, 0, 0
}

// aciColor returns the AutoCAD colour index closest to a colour. Index 7 is drawn black on
// a white background and white on a black one, so it stands for both.
func aciColor(s string) int {
	r, g, b := parseColor(s)
	palette := []struct {
		index   int
		r, g, b float64
	}{
		{1, 255, 0, 0}, {2, 255, 255, 0}, {3, 0, 255, 0}, {4, 0, 255, 255}, {5, 0, 0, 255},
		{6, 255, 0, 255}, {7, 0, 0, 0}, {7, 255, 255, 255}, {8, 128, 128, 128}, {9, 192, 192, 192},
	}
	best, bestDist := 7, math.Inf(1)
	for _, c := range palette {
		d := math.Pow(float64(r)-c.r, 2) + math.Pow(float64(g)-c.g, 2) + math.Pow(float64(b)-c.b, 2)
		if d < bestDist {
			best, bestDist = c.index, d
		}
	}
	return best
}
