package kad

import (
	"math"
	"testing"

	"github.com/swill/kad"
)

// Rendering is covered by the golden-file tests in golden_test.go.

func TestSurfaceArea(t *testing.T) {
	cases := []struct {
		paths []kad.Path
		area  float64
	}{
		{[]kad.Path{{{2, 2}, {2, 4}, {4, 4}, {4, 2}}}, 4},
		{[]kad.Path{{{2, 2}, {4, 2}, {4, 4}, {2, 4}}}, 4},
	}
	for _, c := range cases {
		sa := kad.SurfaceArea(c.paths)
		if sa != c.area {
			t.Errorf("SurfaceArea([]Path) == %f, expected %f", sa, c.area)
		}
	}
}

func TestRegularPolygon(t *testing.T) {
	const eps = 1e-9
	for _, sides := range []int{3, 4, 5, 6, 8} {
		p := kad.RegularPolygon(10, 20, 5, sides, 0)
		if len(p) != sides {
			t.Fatalf("%d sides: got %d points", sides, len(p))
		}
		bottom := math.Inf(-1)
		for _, pt := range p {
			if r := math.Hypot(pt.X-10, pt.Y-20); math.Abs(r-5) > eps {
				t.Errorf("%d sides: corner %v is %f from the centre, want 5", sides, pt, r)
			}
			bottom = math.Max(bottom, pt.Y)
		}
		// one flat side at the bottom: exactly two corners share the lowest y (y points down)
		lowest := 0
		for _, pt := range p {
			if math.Abs(pt.Y-bottom) < eps {
				lowest++
			}
		}
		if lowest != 2 {
			t.Errorf("%d sides: %d corners at the bottom, want a flat side (2)", sides, lowest)
		}
		// the side at the bottom is the distance across the flats / 2 below the centre
		if want := 20 + 5*math.Cos(math.Pi/float64(sides)); math.Abs(bottom-want) > eps {
			t.Errorf("%d sides: bottom at %f, want %f", sides, bottom, want)
		}
	}
	// turning a square 45° puts a corner straight below the centre
	sq := kad.RegularPolygon(0, 0, 5, 4, 45)
	found := false
	for _, pt := range sq {
		if math.Abs(pt.X) < eps && math.Abs(pt.Y-5) < eps {
			found = true
		}
	}
	if !found {
		t.Errorf("square at 45°: no corner at (0,5): %v", sq)
	}
}
