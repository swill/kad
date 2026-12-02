package kad

// The DXF and EPS files must describe exactly the polygons of the SVG file: they are read
// back here and compared with it for every golden case.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/swill/kad"
)

const mmToPt = 72 / 25.4

func TestExportFormats(t *testing.T) {
	for _, c := range loadCases(t) {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			r, err := render(c.Name, c.Input, kad.FormatSVG, kad.FormatDXF, kad.FormatEPS)
			if err != nil {
				t.Fatal(err)
			}
			for _, layer := range r.Plates {
				svg, err := parseSVG(r.Files[layer][kad.FormatSVG])
				if err != nil {
					t.Fatalf("%s svg: %v", layer, err)
				}
				h := svg.frame().H()
				for ext, parse := range map[string]func([]byte, float64) ([]poly, error){
					kad.FormatDXF: parseDXF,
					kad.FormatEPS: parseEPS,
				} {
					data := r.Files[layer][ext]
					if len(data) == 0 {
						t.Errorf("%s: no %s file", layer, ext)
						continue
					}
					polys, err := parse(data, h)
					if err != nil {
						t.Errorf("%s %s: %v", layer, ext, err)
						continue
					}
					other := &drawing{Width: svg.Width, Height: svg.Height, ViewBox: svg.ViewBox, Polys: polys}
					for i := range other.Polys {
						other.Polys[i].Style = svg.Polys[0].Style // style is checked on the SVG only
					}
					if d := compareDrawings(svg, other); d.changed() {
						t.Errorf("%s: %s does not match the SVG: %s", layer, ext, strings.Join(d.Issues, "; "))
					}
				}
			}
		})
	}
}

// Draw must not change the settings it is given, so drawing twice gives the same files.
func TestDrawTwice(t *testing.T) {
	for _, name := range []string{"kerf_sandwich", "grow_settings_map", "custom_key_centered", "custom_cut_shapes"} {
		var c goldenCase
		for _, gc := range loadCases(t) {
			if gc.Name == name {
				c = gc
			}
		}
		cad := kad.New()
		if err := json.Unmarshal(c.Input, cad); err != nil {
			t.Fatal(err)
		}
		files := func() map[string][]byte {
			if err := cad.Draw(); err != nil {
				t.Fatal(err)
			}
			out := map[string][]byte{}
			for _, l := range cad.Result.Plates {
				for _, e := range cad.Result.Details[l].Exports {
					out[l+"."+e.Ext] = e.Data
				}
			}
			return out
		}
		first, second := files(), files()
		if len(first) == 0 || len(first) != len(second) {
			t.Errorf("%s: drew %d files, then %d", name, len(first), len(second))
		}
		for f, data := range first {
			if !bytes.Equal(data, second[f]) {
				t.Errorf("%s: %s differs when drawn a second time", name, f)
			}
		}
	}
}

func TestUnknownFormat(t *testing.T) {
	cad := kad.New()
	cad.RawLayout = []interface{}{[]interface{}{""}}
	cad.Result.Formats = []string{kad.FormatSVG, "pdf"}
	if err := cad.Draw(); err == nil {
		t.Error("Draw accepted an unknown format")
	}
}

// parseDXF reads the closed POLYLINEs of a DXF and flips them back to SVG coordinates.
func parseDXF(data []byte, h float64) ([]poly, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	var pairs [][2]string
	for sc.Scan() {
		code := strings.TrimSpace(sc.Text())
		if !sc.Scan() {
			return nil, fmt.Errorf("group code %s has no value", code)
		}
		pairs = append(pairs, [2]string{code, strings.TrimSpace(sc.Text())})
	}
	var polys []poly
	var cur []pt
	in, closed := "", false
	var x float64
	for _, p := range pairs {
		switch {
		case p[0] == "0":
			if p[1] == "SEQEND" || p[1] == "POLYLINE" {
				if cur != nil {
					if !closed {
						return nil, fmt.Errorf("open polyline")
					}
					polys = append(polys, poly{Pts: canonical(cur)})
				}
				cur, closed = nil, false
				if p[1] == "POLYLINE" {
					cur = []pt{}
				}
			} else if p[1] != "VERTEX" && p[1] != "SECTION" && p[1] != "ENDSEC" && p[1] != "EOF" {
				return nil, fmt.Errorf("unexpected entity %s", p[1])
			}
			in = p[1]
		case in == "POLYLINE" && p[0] == "70":
			closed = p[1] == "1"
		case in == "VERTEX" && p[0] == "10":
			v, err := strconv.ParseFloat(p[1], 64)
			if err != nil {
				return nil, err
			}
			x = v
		case in == "VERTEX" && p[0] == "20":
			y, err := strconv.ParseFloat(p[1], 64)
			if err != nil {
				return nil, err
			}
			cur = append(cur, pt{x, h - y})
		}
	}
	return polys, nil
}

// parseEPS reads the "x y m", "x y l" and "z" path operators of the EPS file and converts
// them back to SVG coordinates in millimetres.
func parseEPS(data []byte, h float64) ([]poly, error) {
	if !bytes.HasPrefix(data, []byte("%!PS-Adobe-3.0 EPSF-3.0")) {
		return nil, fmt.Errorf("missing EPS header")
	}
	var polys []poly
	var cur []pt
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && (f[2] == "m" || f[2] == "l"):
			x, err1 := strconv.ParseFloat(f[0], 64)
			y, err2 := strconv.ParseFloat(f[1], 64)
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("bad coordinates %q", line)
			}
			if f[2] == "m" && len(cur) > 0 {
				return nil, fmt.Errorf("path not closed before moveto")
			}
			cur = append(cur, pt{x / mmToPt, h - y/mmToPt})
		case len(f) == 1 && f[0] == "z":
			polys = append(polys, poly{Pts: canonical(cur)})
			cur = nil
		}
	}
	if len(cur) > 0 {
		return nil, fmt.Errorf("unclosed path at the end")
	}
	return polys, nil
}
