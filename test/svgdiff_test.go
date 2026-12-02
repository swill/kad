package kad

// Geometry-level comparison of two SVG drawings.
//
// Golden files are compared by what would be cut, not byte for byte: each SVG is parsed into
// closed polygons and two drawings match when they hold the same polygons within tolerance,
// regardless of polygon order, start vertex, winding direction, duplicate or collinear points,
// or how the numbers are formatted. That lets the SVG writer and the clipping library change
// without failing every golden file, while any change to a cut path still fails.

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// geomTol is the largest coordinate difference, in drawing units (mm), still treated as equal.
// The SVG output is written with 3 decimals, so this allows for rounding on both sides.
const geomTol = 0.002

type pt struct{ X, Y float64 }

type box struct{ MinX, MinY, MaxX, MaxY float64 }

func (b box) W() float64 { return b.MaxX - b.MinX }
func (b box) H() float64 { return b.MaxY - b.MinY }

func (b box) union(o box) box {
	return box{math.Min(b.MinX, o.MinX), math.Min(b.MinY, o.MinY), math.Max(b.MaxX, o.MaxX), math.Max(b.MaxY, o.MaxY)}
}

func (b box) grow(d float64) box { return box{b.MinX - d, b.MinY - d, b.MaxX + d, b.MaxY + d} }

type poly struct {
	Pts   []pt              // canonical points: see canonical()
	Style map[string]string // style properties and presentation attributes
}

func (p poly) bounds() box {
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, q := range p.Pts {
		b.MinX, b.MinY = math.Min(b.MinX, q.X), math.Min(b.MinY, q.Y)
		b.MaxX, b.MaxY = math.Max(b.MaxX, q.X), math.Max(b.MaxY, q.Y)
	}
	return b
}

type length struct {
	Val  float64
	Unit string
}

func (l length) String() string { return strconv.FormatFloat(l.Val, 'f', -1, 64) + l.Unit }

type drawing struct {
	Width, Height length
	ViewBox       *box
	Polys         []poly
}

// frame is the area the drawing shows: its viewBox, or the bounds of its polygons without one.
func (d *drawing) frame() box {
	if d.ViewBox != nil {
		return *d.ViewBox
	}
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range d.Polys {
		b = b.union(p.bounds())
	}
	if math.IsInf(b.MinX, 0) {
		return box{0, 0, 1, 1}
	}
	return b
}

var lengthRe = regexp.MustCompile(`^\s*([-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?)\s*([a-zA-Z%]*)\s*$`)

func parseLength(s string) (length, error) {
	m := lengthRe.FindStringSubmatch(s)
	if m == nil {
		return length{}, fmt.Errorf("not a length: %q", s)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	return length{v, strings.ToLower(m[2])}, err
}

func parseNumbers(s string) ([]float64, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' })
	out := make([]float64, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil, fmt.Errorf("bad number %q", f)
		}
		out = append(out, v)
	}
	return out, nil
}

// parseSVG reads the polygons of an SVG drawing. It understands the elements KAD writes
// (<polygon>, and <path> with straight segments) and refuses anything it would otherwise have
// to ignore, so that a writer change can never make part of a drawing silently disappear.
func parseSVG(data []byte) (*drawing, error) {
	d := &drawing{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	seenRoot := false
	for {
		tok, err := dec.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := map[string]string{}
		for _, a := range se.Attr {
			attrs[a.Name.Local] = a.Value
		}
		if _, ok := attrs["transform"]; ok {
			return nil, fmt.Errorf("<%s> has a transform, which the comparison does not support", se.Name.Local)
		}
		switch se.Name.Local {
		case "svg":
			if seenRoot {
				return nil, fmt.Errorf("nested <svg> is not supported")
			}
			seenRoot = true
			if d.Width, err = parseLength(attrs["width"]); err != nil {
				return nil, fmt.Errorf("svg width: %w", err)
			}
			if d.Height, err = parseLength(attrs["height"]); err != nil {
				return nil, fmt.Errorf("svg height: %w", err)
			}
			if vb, ok := attrs["viewBox"]; ok {
				n, err := parseNumbers(vb)
				if err != nil || len(n) != 4 {
					return nil, fmt.Errorf("bad viewBox %q", vb)
				}
				d.ViewBox = &box{n[0], n[1], n[0] + n[2], n[1] + n[3]}
			}
		case "polygon":
			n, err := parseNumbers(attrs["points"])
			if err != nil || len(n)%2 != 0 {
				return nil, fmt.Errorf("bad polygon points: %v", err)
			}
			pts := make([]pt, 0, len(n)/2)
			for i := 0; i < len(n); i += 2 {
				pts = append(pts, pt{n[i], n[i+1]})
			}
			d.Polys = append(d.Polys, poly{Pts: canonical(pts), Style: styleOf(attrs)})
		case "path":
			rings, err := parsePathData(attrs["d"])
			if err != nil {
				return nil, fmt.Errorf("path: %w", err)
			}
			for _, r := range rings {
				d.Polys = append(d.Polys, poly{Pts: canonical(r), Style: styleOf(attrs)})
			}
		case "g", "title", "desc", "metadata":
			// containers and annotations: nothing to compare
		default:
			return nil, fmt.Errorf("unsupported SVG element <%s>", se.Name.Local)
		}
	}
	if !seenRoot {
		return nil, fmt.Errorf("no <svg> element")
	}
	return d, nil
}

// parsePathData reads path data made of straight segments (M, L, H, V, Z in either case).
// Every subpath is treated as a closed ring, as every KAD path is a cut outline.
func parsePathData(s string) ([][]pt, error) {
	var rings [][]pt
	var cur []pt
	var pos, start pt
	cmd := byte(0)
	i := 0
	num := func() (float64, error) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		j := i
		if j < len(s) && (s[j] == '-' || s[j] == '+') {
			j++
		}
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
			j++
		}
		if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
			j++
			if j < len(s) && (s[j] == '-' || s[j] == '+') {
				j++
			}
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
		}
		v, err := strconv.ParseFloat(s[i:j], 64)
		if err != nil {
			return 0, fmt.Errorf("bad number at offset %d", i)
		}
		i = j
		return v, nil
	}
	flush := func() {
		if len(cur) > 0 {
			rings = append(rings, cur)
		}
		cur = nil
	}
	for {
		for i < len(s) && strings.IndexByte(" ,\t\n\r", s[i]) >= 0 {
			i++
		}
		if i >= len(s) {
			break
		}
		if c := s[i]; (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') && c != 'e' && c != 'E' {
			cmd = c
			i++
			if cmd == 'Z' || cmd == 'z' {
				flush()
				pos = start
				continue
			}
		} else if cmd == 0 {
			return nil, fmt.Errorf("path data must start with a command")
		}
		rel := cmd >= 'a'
		var x, y float64
		var err error
		switch cmd {
		case 'M', 'm', 'L', 'l':
			if x, err = num(); err != nil {
				return nil, err
			}
			if y, err = num(); err != nil {
				return nil, err
			}
			if rel {
				x, y = pos.X+x, pos.Y+y
			}
			if cmd == 'M' || cmd == 'm' {
				flush()
				start = pt{x, y}
				cmd = map[byte]byte{'M': 'L', 'm': 'l'}[cmd] // further pairs are line-tos
			}
		case 'H', 'h':
			if x, err = num(); err != nil {
				return nil, err
			}
			if rel {
				x += pos.X
			}
			y = pos.Y
		case 'V', 'v':
			if y, err = num(); err != nil {
				return nil, err
			}
			if rel {
				y += pos.Y
			}
			x = pos.X
		case 'Z', 'z':
			return nil, fmt.Errorf("numbers after Z")
		default:
			return nil, fmt.Errorf("unsupported path command %q (only straight segments are compared)", cmd)
		}
		pos = pt{x, y}
		cur = append(cur, pos)
	}
	flush()
	return rings, nil
}

// styleOf collects the style properties and presentation attributes of an element.
func styleOf(attrs map[string]string) map[string]string {
	st := map[string]string{}
	for _, k := range []string{"fill", "stroke", "stroke-width", "fill-rule"} {
		if v, ok := attrs[k]; ok {
			st[k] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	for _, decl := range strings.Split(attrs["style"], ";") {
		if kv := strings.SplitN(decl, ":", 2); len(kv) == 2 {
			st[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.ToLower(strings.TrimSpace(kv[1]))
		}
	}
	return st
}

func near(a, b pt) bool { return math.Abs(a.X-b.X) <= geomTol && math.Abs(a.Y-b.Y) <= geomTol }

func signedArea(pts []pt) float64 {
	a := 0.0
	for i := range pts {
		j := (i + 1) % len(pts)
		a += pts[i].X*pts[j].Y - pts[j].X*pts[i].Y
	}
	return a / 2
}

// canonical removes the closing point, repeated points and points that lie on the straight
// line between their neighbours, and orders the ring with a positive signed area. None of
// those change the shape that is cut.
func canonical(in []pt) []pt {
	pts := append([]pt(nil), in...)
	for changed := true; changed && len(pts) >= 3; {
		changed = false
		out := pts[:0:0]
		for _, p := range pts {
			if len(out) > 0 && near(out[len(out)-1], p) {
				changed = true
				continue
			}
			out = append(out, p)
		}
		if len(out) > 1 && near(out[0], out[len(out)-1]) {
			out = out[:len(out)-1]
			changed = true
		}
		pts = out
		if len(pts) < 3 {
			break
		}
		for i := 0; i < len(pts) && len(pts) >= 3; i++ {
			a, b, c := pts[(i+len(pts)-1)%len(pts)], pts[i], pts[(i+1)%len(pts)]
			ab, ac := pt{b.X - a.X, b.Y - a.Y}, pt{c.X - a.X, c.Y - a.Y}
			l := math.Hypot(ac.X, ac.Y)
			if l == 0 {
				continue
			}
			dist := math.Abs(ab.X*ac.Y-ab.Y*ac.X) / l // distance of b from the line a-c
			along := (ab.X*ac.X + ab.Y*ac.Y) / (l * l)
			if dist <= geomTol/2 && along > 0 && along < 1 { // b sits between a and c
				pts = append(pts[:i], pts[i+1:]...)
				changed = true
				i--
			}
		}
	}
	if signedArea(pts) < 0 {
		for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}
	return pts
}

// samePoly reports whether two canonical rings describe the same outline: the same
// vertices, or, when the vertex lists differ (a jog smaller than the tolerance can be
// cleaned up differently after rounding), outlines that lie within tolerance of each other.
func samePoly(a, b []pt) bool {
	if len(a) == len(b) && sameRing(a, b) {
		return true
	}
	if len(a) == 0 || len(b) == 0 || math.Abs(perimeter(a)-perimeter(b)) > geomTol*float64(len(a)+len(b)) {
		return false // a spike or retraced edge changes the cut length even when it stays on the outline
	}
	return nearOutline(a, b) && nearOutline(b, a)
}

func perimeter(r []pt) float64 {
	l := 0.0
	for i := range r {
		q := r[(i+1)%len(r)]
		l += math.Hypot(q.X-r[i].X, q.Y-r[i].Y)
	}
	return l
}

func sameRing(a, b []pt) bool {
	if len(a) == 0 {
		return true
	}
	for off := range b {
		if !near(a[0], b[off]) {
			continue
		}
		ok := true
		for j := range a {
			if !near(a[j], b[(off+j)%len(b)]) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// nearOutline reports whether every edge of ring a, sampled at its ends and along its
// length, lies within tolerance of ring b's outline.
func nearOutline(a, b []pt) bool {
	for i := range a {
		p, q := a[i], a[(i+1)%len(a)]
		for _, f := range []float64{0, 0.25, 0.5, 0.75} {
			s := pt{p.X + (q.X-p.X)*f, p.Y + (q.Y-p.Y)*f}
			if distToRing(s, b) > geomTol {
				return false
			}
		}
	}
	return true
}

func distToRing(p pt, r []pt) float64 {
	best := math.Inf(1)
	for i := range r {
		a, b := r[i], r[(i+1)%len(r)]
		dx, dy := b.X-a.X, b.Y-a.Y
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l))
		}
		best = math.Min(best, math.Hypot(p.X-(a.X+t*dx), p.Y-(a.Y+t*dy)))
	}
	return best
}

type layerDiff struct {
	Issues       []string
	ExpUnmatched []int // indexes into the expected drawing's polygons that have no match
	ActUnmatched []int // indexes into the actual drawing's polygons that have no match
}

func (d *layerDiff) changed() bool { return len(d.Issues) > 0 }

// compareDrawings lists every difference between the expected and the actual drawing.
func compareDrawings(exp, act *drawing) *layerDiff {
	d := &layerDiff{}
	if !sameLength(exp.Width, act.Width) || !sameLength(exp.Height, act.Height) {
		d.Issues = append(d.Issues, fmt.Sprintf("size changed: %s × %s → %s × %s", exp.Width, exp.Height, act.Width, act.Height))
	}
	switch {
	case (exp.ViewBox == nil) != (act.ViewBox == nil):
		d.Issues = append(d.Issues, "viewBox added or removed")
	case exp.ViewBox != nil:
		e, a := *exp.ViewBox, *act.ViewBox
		if !near(pt{e.MinX, e.MinY}, pt{a.MinX, a.MinY}) || !near(pt{e.MaxX, e.MaxY}, pt{a.MaxX, a.MaxY}) {
			d.Issues = append(d.Issues, fmt.Sprintf("viewBox changed: %s → %s", fmtBox(e), fmtBox(a)))
		}
	}

	used := make([]bool, len(act.Polys))
	var styleDiffs []string
	for i, ep := range exp.Polys {
		found := -1
		eb := ep.bounds()
		for j, ap := range act.Polys {
			if used[j] {
				continue
			}
			ab := ap.bounds()
			if !near(pt{eb.MinX, eb.MinY}, pt{ab.MinX, ab.MinY}) || !near(pt{eb.MaxX, eb.MaxY}, pt{ab.MaxX, ab.MaxY}) {
				continue
			}
			if samePoly(ep.Pts, ap.Pts) {
				found = j
				break
			}
		}
		if found < 0 {
			d.ExpUnmatched = append(d.ExpUnmatched, i)
			continue
		}
		used[found] = true
		if s := styleDiff(ep.Style, act.Polys[found].Style); s != "" {
			styleDiffs = append(styleDiffs, s)
		}
	}
	for j := range act.Polys {
		if !used[j] {
			d.ActUnmatched = append(d.ActUnmatched, j)
		}
	}
	if len(exp.Polys) != len(act.Polys) {
		d.Issues = append(d.Issues, fmt.Sprintf("polygon count changed: %d → %d", len(exp.Polys), len(act.Polys)))
	}
	if n := len(d.ExpUnmatched); n > 0 {
		d.Issues = append(d.Issues, fmt.Sprintf("%d of %d expected polygons are gone or changed", n, len(exp.Polys)))
	}
	if n := len(d.ActUnmatched); n > 0 {
		d.Issues = append(d.Issues, fmt.Sprintf("%d of %d new polygons are new or changed", n, len(act.Polys)))
	}
	if len(styleDiffs) > 0 {
		sort.Strings(styleDiffs)
		d.Issues = append(d.Issues, fmt.Sprintf("style changed on %d polygons, e.g. %s", len(styleDiffs), styleDiffs[0]))
	}
	return d
}

func sameLength(a, b length) bool { return a.Unit == b.Unit && math.Abs(a.Val-b.Val) <= geomTol }

func fmtBox(b box) string {
	return fmt.Sprintf("%.3f %.3f %.3f %.3f", b.MinX, b.MinY, b.W(), b.H())
}

// styleDiff describes how two style maps differ, comparing numeric values as numbers so
// that "0.050000mm" and "0.05mm" are equal. It returns "" when they match.
func styleDiff(a, b map[string]string) string {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	var diffs []string
	for _, k := range names {
		av, bv := a[k], b[k]
		if av == bv {
			continue
		}
		la, ea := parseLength(av)
		lb, eb := parseLength(bv)
		if ea == nil && eb == nil && la.Unit == lb.Unit && math.Abs(la.Val-lb.Val) <= 1e-9 {
			continue
		}
		diffs = append(diffs, fmt.Sprintf("%s: %q → %q", k, av, bv))
	}
	return strings.Join(diffs, ", ")
}

func TestCompareDrawings(t *testing.T) {
	const head = `<svg width="20mm" height="10mm" viewBox="0 0 20 10" xmlns="http://www.w3.org/2000/svg">`
	base := head + `<polygon points="1,1 9,1 9,9 1,9" style="fill:none;stroke-width:0.050000mm;stroke:black"/>` +
		`<polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.050000mm;stroke:black"/></svg>`
	equal := map[string]string{
		"same file":           base,
		"polygons reordered":  head + `<polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="1,1 9,1 9,9 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"start and winding":   head + `<polygon points="9,9 9,1 1,1 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="19,1 19,9 11,9 11,1" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"extra points":        head + `<polygon points="1,1 5,1 9,1 9,9 9,9 1,9 1,1" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"rounding":            head + `<polygon points="1.0004,1 9,0.9996 9,9 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"as paths":            head + `<path d="M1 1H9V9L1 9Z m10 0 h8 v8 h-8 z" fill="none" stroke="black" stroke-width="0.05mm"/></svg>`,
		"sub-tolerance jog":   head + `<polygon points="1,1 9,1 9,4 8.999,4 8.999,6 9,6 9,9 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"attribute style mix": head + `<g><polygon points="1,1 9,1 9,9 1,9" fill="none" stroke="black" stroke-width="0.05mm"/><polygon points="11,1 19,1 19,9 11,9" fill="none" stroke="black" stroke-width="0.05mm"/></g></svg>`,
	}
	differ := map[string]string{
		"vertex moved":       head + `<polygon points="1,1 9,1 9,9.01 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"polygon gone":       head + `<polygon points="1,1 9,1 9,9 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"size changed":       `<svg width="21mm" height="10mm" viewBox="0 0 20 10"><polygon points="1,1 9,1 9,9 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"style changed":      head + `<polygon points="1,1 9,1 9,9 1,9" style="fill:none;stroke-width:0.1mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.1mm;stroke:black"/></svg>`,
		"vertices reordered": head + `<polygon points="1,1 9,9 9,1 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
		"spike is shape":     head + `<polygon points="1,1 9,1 5,1 9,1 9,9 1,9" style="fill:none;stroke-width:0.05mm;stroke:black"/><polygon points="11,1 19,1 19,9 11,9" style="fill:none;stroke-width:0.05mm;stroke:black"/></svg>`,
	}
	exp, err := parseSVG([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	for name, src := range equal {
		act, err := parseSVG([]byte(src))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if d := compareDrawings(exp, act); d.changed() {
			t.Errorf("%s: want equal, got %v", name, d.Issues)
		}
	}
	for name, src := range differ {
		act, err := parseSVG([]byte(src))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if d := compareDrawings(exp, act); !d.changed() {
			t.Errorf("%s: want a difference, got none", name)
		}
	}
	if _, err := parseSVG([]byte(head + `<circle cx="1" cy="1" r="1"/></svg>`)); err == nil {
		t.Error("an unsupported element must be refused, not ignored")
	}
}
