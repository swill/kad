package kad

import (
	"testing"

	clipper "github.com/swill/go.clipper"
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

func TestClipperCleanPolygon(t *testing.T) {
	cases := []struct {
		input  clipper.Path
		output clipper.Path
	}{
		{
			clipper.Path{{1, 1}, {1, 2}, {1, 2}, {2, 2}, {2, 2}, {2, 1}},
			clipper.Path{{1, 1}, {1, 2}, {2, 2}, {2, 1}},
		},
		{
			clipper.Path{{5, 5}, {5, 10}, {5, 10}, {10, 10}, {10, 10}, {10, 5}},
			clipper.Path{{5, 5}, {5, 10}, {10, 10}, {10, 5}},
		},
	}
	for _, c := range cases {
		p := clipper.NewClipper(clipper.IoNone)
		r := p.CleanPolygon(c.input, .7) // In order to just clean duplicate points: .7*.7 = 0.49 < 0.5
		if len(r) != len(c.output) {
			t.Errorf("CleanPolygon(clipper.Path) == %#v, expected %#v", r, c.output)
		}
	}
}
