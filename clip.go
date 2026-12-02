package kad

// Polygon clipping. Everything that touches the clipping library is in this file, so the
// rest of the package only deals in Path and the library can be swapped without changing
// the API.

import (
	"fmt"
	"math"

	clipper "github.com/bolom009/go-clipper2"
)

// toClipper converts a path to integer coordinates in 1/PRECISION mm and removes repeated
// points and points on a straight line between their neighbours.
func toClipper(ps Path) clipper.Path64 {
	p := make(clipper.Path64, 0, len(ps))
	for _, pt := range ps {
		p = append(p, clipper.Point64{X: int64(pt.X * PRECISION), Y: int64(pt.Y * PRECISION)})
	}
	return cleanClipper(p)
}

func cleanClipper(p clipper.Path64) clipper.Path64 {
	return clipper.TrimCollinear64(clipper.StripDuplicates(p, true), false)
}

func toClipperPaths(polys []Path) clipper.Paths64 {
	out := make(clipper.Paths64, 0, len(polys))
	for _, p := range polys {
		if cp := toClipper(p); len(cp) > 0 {
			out = append(out, cp)
		}
	}
	return out
}

func fromClipper(cp clipper.Path64) Path {
	cp = cleanClipper(cp)
	p := make(Path, 0, len(cp))
	for _, pt := range cp {
		p = append(p, Point{float64(pt.X) / PRECISION, float64(pt.Y) / PRECISION})
	}
	return p
}

// unionPolygons merges overlapping polygons, filling with the non-zero rule.
func unionPolygons(polys []Path) ([]Path, error) {
	return runClip(func() clipper.Paths64 {
		return clipper.UnionPaths64(toClipperPaths(polys), clipper.NonZero)
	})
}

// differencePolygons removes the cut polygons from the keep polygons.
func differencePolygons(keep, cut []Path) ([]Path, error) {
	return runClip(func() clipper.Paths64 {
		return clipper.DifferenceWithClipPaths64(toClipperPaths(keep), toClipperPaths(cut), clipper.NonZero)
	})
}

type clipperPaths = clipper.Paths64

// minPolygonArea is the smallest polygon, in mm², kept from a clipping result. Anything
// smaller is a sliver or a stray point left where shapes touch, far below what can be cut.
const minPolygonArea = 0.0001

// runClip runs a clipping operation, turning a panic in the library into an error so one
// bad drawing cannot take down a server.
func runClip(op func() clipperPaths) (out []Path, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("polygon clipping failed: %v", r)
		}
	}()
	out = make([]Path, 0)
	for _, cp := range op() {
		cp = cleanClipper(cp)
		if len(cp) < 3 || math.Abs(clipper.Area64(cp)) < minPolygonArea*PRECISION*PRECISION {
			continue
		}
		out = append(out, fromClipper(cp))
	}
	return out, nil
}
