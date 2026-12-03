package kad

import (
	"encoding/json"
	"fmt"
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

// drawSwitchPlate draws a layout and returns the switch plate's polygons: its outline and
// every opening in it.
func drawSwitchPlate(t *testing.T, settings string) []kad.Path {
	t.Helper()
	cad := kad.New()
	if err := json.Unmarshal([]byte(settings), cad); err != nil {
		t.Fatal(err)
	}
	cad.Result.Formats = []string{kad.FormatSVG}
	if err := cad.Draw(); err != nil {
		t.Fatal(err)
	}
	return cad.Layers[kad.SWITCHLAYER].KeepPolys
}

func bbox(p kad.Path) (xmin, xmax, ymin, ymax float64) {
	xmin, ymin = math.Inf(1), math.Inf(1)
	xmax, ymax = math.Inf(-1), math.Inf(-1)
	for _, pt := range p {
		xmin, xmax = math.Min(xmin, pt.X), math.Max(xmax, pt.X)
		ymin, ymax = math.Min(ymin, pt.Y), math.Max(ymax, pt.Y)
	}
	return
}

// A Cherry stabilizer housing cut on its own has the side notch on both sides, so it is
// a mirror image of itself about its own centre line. Without the notch on the side
// facing the switch (which the joining channel used to cover), it is not.
func TestSeparateStabHousingsAreSymmetric(t *testing.T) {
	const eps = 0.0015 // clipping rounds points to 0.001mm
	for _, stab := range []int{kad.STABCHERRYCOSTAR, kad.STABCHERRY} {
		for _, sw := range []int{kad.SWITCHMX, kad.SWITCHMXH} {
			for _, kerf := range []float64{0, 0.2} {
				settings := fmt.Sprintf(`{"switch-type":%d,"stab-type":%d,"kerf":%g,"connected-stabs":false,
					"layout":[[{"w":2},"",{"w":2.75},"",{"w":3},"",{"w":6.25},""]]}`, sw, stab, kerf)
				housings := 0
				for _, p := range drawSwitchPlate(t, settings) {
					xmin, xmax, _, _ := bbox(p)
					if w := xmax - xmin; w < 6 || w > 9 {
						continue // the plate outline and the switch openings
					}
					housings++
					cx := (xmin + xmax) / 2
					for _, pt := range p {
						mirrored := false
						for _, q := range p {
							if math.Abs(q.X-(2*cx-pt.X)) < eps && math.Abs(q.Y-pt.Y) < eps {
								mirrored = true
								break
							}
						}
						if !mirrored {
							t.Errorf("switch %d, stab %d, kerf %g: housing at x %.3f is not symmetric: no mirror of %v",
								sw, stab, kerf, cx, pt)
							break
						}
					}
				}
				if housings != 8 {
					t.Errorf("switch %d, stab %d, kerf %g: %d separate housings, want 8", sw, stab, kerf, housings)
				}
			}
		}
	}
}

// A separate housing that would touch the switch opening keeps the joined opening: the
// notch of a 2u to 2.75u stabilizer reaches 7.7mm from the key centre, and the MX + Alps
// and Alps openings are 7.8mm wide there. Longer stabilizers are clear of the switch.
func TestSeparateStabFallsBackWhenTouchingSwitch(t *testing.T) {
	cases := []struct {
		sw       int
		w        float64
		openings int // openings for the key: 1 when joined, 3 when separate
	}{
		{kad.SWITCHMX, 2, 3},
		{kad.SWITCHMXH, 2, 3},
		{kad.SWITCHMXALPS, 2, 1},
		{kad.SWITCHALPS, 2, 1},
		{kad.SWITCHMXALPS, 2.75, 1},
		{kad.SWITCHMXALPS, 3, 3},
		{kad.SWITCHALPS, 6.25, 3},
	}
	for _, c := range cases {
		settings := fmt.Sprintf(`{"switch-type":%d,"stab-type":1,"connected-stabs":false,"layout":[[{"w":%g},""]]}`, c.sw, c.w)
		if got := len(drawSwitchPlate(t, settings)) - 1; got != c.openings { // less the plate outline
			t.Errorf("switch %d, %gu: %d openings, want %d", c.sw, c.w, got, c.openings)
		}
	}
}
