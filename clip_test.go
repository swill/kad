package kad

import "testing"

func TestToClipperCleansPath(t *testing.T) {
	cases := []struct {
		in   Path
		want int // points left
	}{
		{Path{{1, 1}, {1, 2}, {1, 2}, {2, 2}, {2, 2}, {2, 1}}, 4},       // repeated points
		{Path{{5, 5}, {5, 7.5}, {5, 10}, {10, 10}, {10, 5}, {5, 5}}, 4}, // collinear and closing points
		{Path{{0, 0}, {1, 0}, {2, 0}}, 0},                               // no area at all
	}
	for _, c := range cases {
		if got := toClipper(c.in); len(got) != c.want {
			t.Errorf("toClipper(%v) kept %d points %v, want %d", c.in, len(got), got, c.want)
		}
	}
}

func TestClipErrorsDoNotPanic(t *testing.T) {
	if _, err := runClip(func() clipperPaths { panic("boom") }); err == nil {
		t.Error("a panic in the clipping library must become an error")
	}
}

func TestClipDropsSlivers(t *testing.T) {
	// two squares touching at one corner, and a square with a zero-width spike
	got, err := unionPolygons([]Path{
		{{0, 0}, {10, 0}, {10, 10}, {0, 10}},
		{{10, 10}, {20, 10}, {20, 20}, {10, 20}},
		{{30, 0}, {40, 0}, {40, 10}, {30, 10}, {30, 5}, {25, 5}, {30, 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range got {
		if len(p) < 3 || SurfaceArea([]Path{p}) < minPolygonArea {
			t.Errorf("kept a sliver: %v", p)
		}
	}
}
