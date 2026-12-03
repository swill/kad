package kad

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	SWITCHMX         = 1
	SWITCHMXALPS     = 2
	SWITCHMXH        = 3
	SWITCHALPS       = 4
	STABREMOVE       = 0
	STABCHERRYCOSTAR = 1
	STABCHERRY       = 2
	STABCOSTAR       = 3
	STABALPS         = 4
)

type Key struct {
	Width         float64 `json:"w"`  // width in key units
	Height        float64 `json:"h"`  // height in key units
	AltWidth      float64 `json:"w2"` // alternate width in key units for strangely shaped keys
	AltHeight     float64 `json:"h2"` // alternate height in key units for strangely shaped keys
	Xrel          float64 `json:"x"`  // x relative position in key units
	Yrel          float64 `json:"y"`  // y relative position in key units
	Xabs          float64 `json:"rx"` // x absolute position in key units
	Yabs          float64 `json:"ry"` // y absolute position in key units
	Xalt          float64 `json:"x2"` // x relative position in key units for strangely shaped keys
	Yalt          float64 `json:"y2"` // y relative position in key units for strangely shaped keys
	Type          int     `json:"_t"` // switch type as int
	Stab          int     `json:"_s"` // stab type as int
	Kerf          float64 `json:"_k"` // kerf for this key
	Custom        string  `json:"_c"` // center point as custom index
	Decal         bool    `json:"d"`  // a KLE decal: a label, not a key, so nothing is cut
	Stacked       bool
	Bounds        Path
	Rotate        float64 `json:"_r"`  // rotate switch opening in degrees
	RotateStab    float64 `json:"_rs"` // rotate stabilizer opening in degrees
	RotateCluster float64 `json:"r"`   // rotate the following cluster of keys (in degrees)
	// set when r, rx or ry is written on the key, because 0 is a value KLE sets
	// (r:0 ends a rotated cluster) and the float zero value cannot say so
	HasRotateCluster bool `json:"-"`
	HasXabs          bool `json:"-"`
	HasYabs          bool `json:"-"`

	switchShape Path // the switch opening around the key centre, before it is turned into place
}

// GetCherryStabOffset is the distance from the key centre to each stabilizer stem. From 3u up
// the stems sit 1/2u in from each end of the key: (size - 1) × 19.05 / 2.
func GetCherryStabOffset(size float64) (float64, error) {
	switch size {
	case 2: // 2u
		return 11.9, nil
	case 2.25: // 2.25u
		return 11.9, nil
	case 2.5: // 2.5u, same stabilizers as 2u to 2.75u
		return 11.9, nil
	case 2.75: // 2.75u
		return 11.9, nil
	case 3: // 3u
		return 19.05, nil
	case 4: // 4u
		return 28.575, nil
	case 4.5: // 4.5u
		return 33.3375, nil
	case 5.5: // 5.5u
		return 42.8625, nil
	case 6: // 6u
		return 47.625, nil
	case 6.25: // 6.25u
		return 50, nil
	case 6.5: // 6.5u
		return 52.3875, nil
	case 7: // 7u
		return 57.15, nil
	case 8: // 8u
		return 66.675, nil
	case 9: // 9u
		return 66.675, nil
	case 10: // 10u
		return 66.675, nil
	default:
		return 0, errors.New(fmt.Sprintf("No cherry stabilizer offset defined for a %fu key.", size))
	}
}

func GetAlpsStabOffset(size float64) (float64, error) {
	switch size {
	case 1.75: // 1.75u
		return 11.938, nil
	case 2.0: // 2.0u
		return 14.096, nil
	case 2.25: // 2.25u
		return 14.096, nil
	case 2.75: // 2.75u
		return 14.096, nil
	case 6.25: // 6.25u
		return 41.859, nil
	case 6.5: // 6.5u
		return 45.3, nil
	default:
		return 0, errors.New(fmt.Sprintf("No alps stabilizer offset defined for a %fu key.", size))
	}
}

// Draw an individual switch/stabilizer opening.
func (key *Key) Draw(k *KAD, c Point, ctx Key, init bool) {
	// set the key defaults and update items like kerf to the functional value
	if !in_ints(key.Type, []int{SWITCHMX, SWITCHMXALPS, SWITCHMXH, SWITCHALPS}) {
		key.Type = k.SwitchType
	}
	if !in_ints(key.Stab, []int{STABREMOVE, STABCHERRYCOSTAR, STABCHERRY, STABCOSTAR, STABALPS}) {
		key.Stab = k.StabType
	}
	if key.Kerf != 0 {
		key.Kerf = key.Kerf / 2
	} else {
		key.Kerf = k.Kerf
	}
	// handle custom polygons centered at this key
	if key.Custom != "" {
		index_parts := strings.Split(strings.Replace(key.Custom, " ", "", -1), ",")
		for _, i := range index_parts {
			if index_int, err := strconv.ParseInt(i, 10, 64); err == nil {
				if int64(len(k.CustomPolygons)) > index_int {
					point_ary := strings.Split(strings.Replace(k.CustomPolygons[index_int].RelAbs, " ", "", -1), ";")
					point_ary = append(point_ary, fmt.Sprintf("[%f,%f]", c.X, c.Y))
					k.CustomPolygons[index_int].RelAbs = strings.Join(point_ary, ";")
				}
			}
		}
	}

	vertical := false
	if key.Height > key.Width {
		vertical = true
	}

	// determine the bounds of the keycap
	var bound_path Path
	b := c // bounds center point
	x_point := k.U1 * key.Width / 2
	y_point := k.U1 * key.Height / 2
	if key.AltWidth > key.Width {
		x_point = k.U1 * key.AltWidth / 2
		b = Point{b.X + k.U1*(key.AltWidth-key.Width)/2, b.Y}
	}
	if key.AltHeight > key.Height {
		y_point = k.U1 * key.AltHeight / 2
	}
	bound_path = Path{
		{x_point + OVERLAP, -y_point - OVERLAP},
		{x_point + OVERLAP, y_point + OVERLAP},
		{-x_point - OVERLAP, y_point + OVERLAP},
		{-x_point - OVERLAP, -y_point - OVERLAP},
	}
	// adapt the bounds to account for alternate offsets
	if key.Xalt != 0 {
		b = Point{b.X + k.U1*key.Xalt, b.Y}
	}
	bound_path.Rel(b) // make the path relative to key center
	if key.Rotate != 0 {
		bound_path.RotatePath(key.Rotate, b)
	}
	if ctx.RotateCluster != 0 {
		bound_path.RotatePath(ctx.RotateCluster, k.clusterOrigin(ctx))
	}
	k.UpdateBounds(bound_path, init)

	// add the top layer cutouts for sandwich cases
	if k.Case.Type == CASE_SANDWICH {
		k.Layers[TOPLAYER].CutPolys = append(k.Layers[TOPLAYER].CutPolys, bound_path)
	}

	// draw the switch cutout path
	var switch_path Path
	switch key.Type {
	case SWITCHMX: // standard square mx
		switch_path = Path{
			{7 - key.Kerf + k.Xgrow, -7 + key.Kerf - k.Ygrow}, {7 - key.Kerf + k.Xgrow, 7 - key.Kerf + k.Ygrow},
			{-7 + key.Kerf - k.Xgrow, 7 - key.Kerf + k.Ygrow}, {-7 + key.Kerf - k.Xgrow, -7 + key.Kerf - k.Ygrow},
		}
	case SWITCHMXALPS: // alps + mx compatible
		switch_path = Path{
			{7 - key.Kerf, -7 + key.Kerf}, {7 - key.Kerf, -6.4 + key.Kerf}, {7.8 - key.Kerf, -6.4 + key.Kerf}, {7.8 - key.Kerf, 6.4 - key.Kerf},
			{7 - key.Kerf, 6.4 - key.Kerf}, {7 - key.Kerf, 7 - key.Kerf}, {-7 + key.Kerf, 7 - key.Kerf}, {-7 + key.Kerf, 6.4 - key.Kerf},
			{-7.8 + key.Kerf, 6.4 - key.Kerf}, {-7.8 + key.Kerf, -6.4 + key.Kerf}, {-7 + key.Kerf, -6.4 + key.Kerf}, {-7 + key.Kerf, -7 + key.Kerf},
		}
	case SWITCHMXH: // mx with side wings
		switch_path = Path{
			{7 - key.Kerf, -7 + key.Kerf}, {7 - key.Kerf, -6 + key.Kerf}, {7.8 - key.Kerf, -6 + key.Kerf}, {7.8 - key.Kerf, -2.9 - key.Kerf},
			{7 - key.Kerf, -2.9 - key.Kerf}, {7 - key.Kerf, 2.9 + key.Kerf}, {7.8 - key.Kerf, 2.9 + key.Kerf}, {7.8 - key.Kerf, 6 - key.Kerf},
			{7 - key.Kerf, 6 - key.Kerf}, {7 - key.Kerf, 7 - key.Kerf}, {-7 + key.Kerf, 7 - key.Kerf}, {-7 + key.Kerf, 6 - key.Kerf},
			{-7.8 + key.Kerf, 6 - key.Kerf}, {-7.8 + key.Kerf, 2.9 + key.Kerf}, {-7 + key.Kerf, 2.9 + key.Kerf}, {-7 + key.Kerf, -2.9 - key.Kerf},
			{-7.8 + key.Kerf, -2.9 - key.Kerf}, {-7.8 + key.Kerf, -6 + key.Kerf}, {-7 + key.Kerf, -6 + key.Kerf}, {-7 + key.Kerf, -7 + key.Kerf},
		}
	case SWITCHALPS: // alps cutout
		switch_path = Path{
			{7.8 - key.Kerf, -6.4 + key.Kerf}, {7.8 - key.Kerf, 6.4 - key.Kerf},
			{-7.8 + key.Kerf, 6.4 - key.Kerf}, {-7.8 + key.Kerf, -6.4 + key.Kerf},
		}
	}

	if key.Width == 6 || (vertical && key.Height == 6) { // off-centre stem: the switch sits 1/2u along the key
		switch_path.Rel(Point{k.U1 / 2, 0}) // rotated with the key below, so vertical keys shift along their length
	}
	// the stabilizer is drawn in this same frame and turned with the switch, so it is
	// checked against this shape before either is turned into place
	key.switchShape = switch_path.Copy()
	if vertical {
		switch_path.RotatePath(90, Point{0, 0})
	}
	if key.Rotate != 0 {
		switch_path.RotatePath(key.Rotate, Point{0, 0})
	}
	switch_path.Rel(c) // make the path relative to center

	if ctx.RotateCluster != 0 {
		switch_path.RotatePath(ctx.RotateCluster, k.clusterOrigin(ctx))
	}

	// check if the key needs stabilizer cutouts
	flip_stab := false
	if ctx.RotateCluster > 0 && (key.Width >= 2 || (vertical && key.Height >= 2)) {
		flip_stab = true
	}

	switch key.Stab {
	case STABCHERRYCOSTAR: // cherry + costar stabilizer
		key.DrawCherryCostarStab(k, c, ctx, vertical, flip_stab)
	case STABCHERRY: // cherry spec stabilizer
		key.DrawCherryStab(k, c, ctx, vertical, flip_stab)
	case STABCOSTAR: // costar stabilizer
		key.DrawCostarStab(k, c, ctx, vertical, flip_stab)
	case STABALPS:
		key.DrawAlpsStab(k, c, ctx, vertical, flip_stab)
	}

	k.Layers[SWITCHLAYER].CutPolys = append(k.Layers[SWITCHLAYER].CutPolys, switch_path)
}

// stabSize is the length of the key along its stabilizer, in key units.
func (key *Key) stabSize(vertical bool) float64 {
	if vertical {
		return key.Height
	}
	return key.Width
}

// placeStab turns the stabilizer openings, drawn around the key centre with the key
// horizontal, into position and adds them to the switch plate.
func (key *Key) placeStab(k *KAD, c Point, ctx Key, vertical, flip_stab bool, paths ...Path) {
	for _, path := range paths {
		if vertical {
			path.RotatePath(90, Point{0, 0})
		}
		if flip_stab {
			path.RotatePath(180, Point{0, 0})
		}
		if key.RotateStab != 0 {
			path.RotatePath(key.RotateStab, Point{0, 0})
		}
		if key.Rotate != 0 { // the stabilizer turns with the switch
			path.RotatePath(key.Rotate, Point{0, 0})
		}
		path.Rel(c)
		if ctx.RotateCluster != 0 {
			path.RotatePath(ctx.RotateCluster, k.clusterOrigin(ctx))
		}
		k.Layers[SWITCHLAYER].CutPolys = append(k.Layers[SWITCHLAYER].CutPolys, path)
	}
}

// cherryStabOpenings returns a Cherry style stabilizer opening: both housings joined by
// the channel through the switch opening, or, with connected-stabs off, the two housings
// on their own, leaving the plate between them and the switch.
//
// path is the joined opening, drawn as the right housing from the top of the channel
// round to its bottom, then the left housing the same way, so each half without its two
// channel points is a housing. Each housing has a side notch on its outer side; on its
// inner side the channel used to cover the same place, so a housing on its own gets the
// notch mirrored onto its inner side.
//
// If a housing on its own would touch the switch opening (the notch of a 2u to 2.75u
// stabilizer reaches 7.7mm from the key centre, and MX + Alps and Alps openings are 7.8mm
// wide there), the two cannot be separate, so the key keeps the joined opening.
func (key *Key) cherryStabOpenings(k *KAD, path Path, s float64) []Path {
	if k.ConnectedStabs {
		return []Path{path}
	}
	kf := key.Kerf
	top, bottom := -2.3+kf, 0.5-kf // the side notch, as drawn
	inner := s - 4.2 + kf          // the inner notch's edge nearest the switch, as drawn

	// the cut edges sit kf outside the drawn paths, so the plate left between the notch
	// and the switch opening is the drawn gap less 2kf
	right, left := switchReach(key.switchShape, top, bottom)
	if inner-kf <= right+kf || inner-kf <= left+kf {
		return []Path{path}
	}

	half := len(path) / 2
	// each housing runs from one end of its inner side round to the other end, then
	// back along its inner side through the notch
	rh := append(Path{}, path[1:half-1]...)
	rh = append(rh,
		Point{s - 3.375 + kf, bottom}, Point{s - 4.2 + kf, bottom},
		Point{s - 4.2 + kf, top}, Point{s - 3.375 + kf, top})
	lh := append(Path{}, path[half+1:len(path)-1]...)
	lh = append(lh,
		Point{-s + 3.375 - kf, top}, Point{-s + 4.2 - kf, top},
		Point{-s + 4.2 - kf, bottom}, Point{-s + 3.375 - kf, bottom})
	return []Path{rh, lh}
}

// switchReach is how far a switch opening reaches to the right and to the left of the key
// centre between top and bottom. Switch openings are made of horizontal and vertical edges,
// so the farthest point of any edge in that band is one of its ends.
func switchReach(shape Path, top, bottom float64) (right, left float64) {
	for i := range shape {
		a, b := shape[i], shape[(i+1)%len(shape)]
		if math.Max(a.Y, b.Y) < top || math.Min(a.Y, b.Y) > bottom {
			continue // the edge is above or below the band
		}
		right = math.Max(right, math.Max(a.X, b.X))
		left = math.Max(left, -math.Min(a.X, b.X))
	}
	return right, left
}

// path for cherry + costar stabilizer
func (key *Key) DrawCherryCostarStab(k *KAD, c Point, ctx Key, vertical, flip_stab bool) {
	s, err := GetCherryStabOffset(key.stabSize(vertical))
	if err != nil {
		return
	}

	stab_path := Path{
		{s - 3.375 + key.Kerf, -2.3 + key.Kerf}, {s - 3.375 + key.Kerf, -5.53 + key.Kerf}, {s - 1.65 + key.Kerf, -5.53 + key.Kerf},
		{s - 1.65 + key.Kerf, -6.45 + key.Kerf}, {s + 1.65 - key.Kerf, -6.45 + key.Kerf}, {s + 1.65 - key.Kerf, -5.53 + key.Kerf},
		{s + 3.375 - key.Kerf, -5.53 + key.Kerf}, {s + 3.375 - key.Kerf, -2.3 + key.Kerf}, {s + 4.2 - key.Kerf, -2.3 + key.Kerf},
		{s + 4.2 - key.Kerf, 0.5 - key.Kerf}, {s + 3.375 - key.Kerf, 0.5 - key.Kerf}, {s + 3.375 - key.Kerf, 6.77 - key.Kerf},
		{s + 1.65 - key.Kerf, 6.77 - key.Kerf}, {s + 1.65 - key.Kerf, 7.75 - key.Kerf}, {s - 1.65 + key.Kerf, 7.75 - key.Kerf},
		{s - 1.65 + key.Kerf, 6.77 - key.Kerf}, {s - 3.375 + key.Kerf, 6.77 - key.Kerf}, {s - 3.375 + key.Kerf, 2.3 - key.Kerf},
		{-s + 3.375 - key.Kerf, 2.3 - key.Kerf}, {-s + 3.375 - key.Kerf, 6.77 - key.Kerf}, {-s + 1.65 - key.Kerf, 6.77 - key.Kerf},
		{-s + 1.65 - key.Kerf, 7.75 - key.Kerf}, {-s - 1.65 + key.Kerf, 7.75 - key.Kerf}, {-s - 1.65 + key.Kerf, 6.77 - key.Kerf},
		{-s - 3.375 + key.Kerf, 6.77 - key.Kerf}, {-s - 3.375 + key.Kerf, 0.5 - key.Kerf}, {-s - 4.2 + key.Kerf, 0.5 - key.Kerf},
		{-s - 4.2 + key.Kerf, -2.3 + key.Kerf}, {-s - 3.375 + key.Kerf, -2.3 + key.Kerf}, {-s - 3.375 + key.Kerf, -5.53 + key.Kerf},
		{-s - 1.65 + key.Kerf, -5.53 + key.Kerf}, {-s - 1.65 + key.Kerf, -6.45 + key.Kerf}, {-s + 1.65 - key.Kerf, -6.45 + key.Kerf},
		{-s + 1.65 - key.Kerf, -5.53 + key.Kerf}, {-s + 3.375 - key.Kerf, -5.53 + key.Kerf}, {-s + 3.375 - key.Kerf, -2.3 + key.Kerf},
	}
	key.placeStab(k, c, ctx, vertical, flip_stab, key.cherryStabOpenings(k, stab_path, s)...)
}

// path for cherry stabilizer
func (key *Key) DrawCherryStab(k *KAD, c Point, ctx Key, vertical, flip_stab bool) {
	s, err := GetCherryStabOffset(key.stabSize(vertical))
	if err != nil {
		return
	}

	stab_path := Path{
		{s - 3.375 + key.Kerf, -2.3 + key.Kerf}, {s - 3.375 + key.Kerf, -5.53 + key.Kerf}, {s + 3.375 - key.Kerf, -5.53 + key.Kerf},
		{s + 3.375 - key.Kerf, -2.3 + key.Kerf}, {s + 4.2 - key.Kerf, -2.3 + key.Kerf}, {s + 4.2 - key.Kerf, 0.5 - key.Kerf},
		{s + 3.375 - key.Kerf, 0.5 - key.Kerf}, {s + 3.375 - key.Kerf, 6.77 - key.Kerf}, {s + 1.65 - key.Kerf, 6.77 - key.Kerf},
		{s + 1.65 - key.Kerf, 7.97 - key.Kerf}, {s - 1.65 + key.Kerf, 7.97 - key.Kerf}, {s - 1.65 + key.Kerf, 6.77 - key.Kerf},
		{s - 3.375 + key.Kerf, 6.77 - key.Kerf}, {s - 3.375 + key.Kerf, 2.3 - key.Kerf}, {-s + 3.375 - key.Kerf, 2.3 - key.Kerf},
		{-s + 3.375 - key.Kerf, 6.77 - key.Kerf}, {-s + 1.65 - key.Kerf, 6.77 - key.Kerf}, {-s + 1.65 - key.Kerf, 7.97 - key.Kerf},
		{-s - 1.65 + key.Kerf, 7.97 - key.Kerf}, {-s - 1.65 + key.Kerf, 6.77 - key.Kerf}, {-s - 3.375 + key.Kerf, 6.77 - key.Kerf},
		{-s - 3.375 + key.Kerf, 0.5 - key.Kerf}, {-s - 4.2 + key.Kerf, 0.5 - key.Kerf}, {-s - 4.2 + key.Kerf, -2.3 + key.Kerf},
		{-s - 3.375 + key.Kerf, -2.3 + key.Kerf}, {-s - 3.375 + key.Kerf, -5.53 + key.Kerf}, {-s + 3.375 - key.Kerf, -5.53 + key.Kerf},
		{-s + 3.375 - key.Kerf, -2.3 + key.Kerf},
	}
	key.placeStab(k, c, ctx, vertical, flip_stab, key.cherryStabOpenings(k, stab_path, s)...)
}

// draw the costar stabilizer: two separate openings
func (key *Key) DrawCostarStab(k *KAD, c Point, ctx Key, vertical, flip_stab bool) {
	s, err := GetCherryStabOffset(key.stabSize(vertical))
	if err != nil {
		return
	}

	stab_path_l := Path{
		{-s + 1.65 - key.Kerf, -6.45 + key.Kerf}, {-s - 1.65 + key.Kerf, -6.45 + key.Kerf}, {-s - 1.65 + key.Kerf, 7.75 - key.Kerf},
		{-s + 1.65 - key.Kerf, 7.75 - key.Kerf},
	}
	stab_path_r := Path{
		{s - 1.65 + key.Kerf, -6.45 + key.Kerf}, {s + 1.65 - key.Kerf, -6.45 + key.Kerf}, {s + 1.65 - key.Kerf, 7.75 - key.Kerf},
		{s - 1.65 + key.Kerf, 7.75 - key.Kerf},
	}
	key.placeStab(k, c, ctx, vertical, flip_stab, stab_path_l, stab_path_r)
}

// draw the alps stabilizer: two separate openings
func (key *Key) DrawAlpsStab(k *KAD, c Point, ctx Key, vertical, flip_stab bool) {
	s, err := GetAlpsStabOffset(key.stabSize(vertical))
	if err != nil { // not a known size, draw a costar instead...
		key.DrawCostarStab(k, c, ctx, vertical, flip_stab)
		return
	}

	stab_path_l := Path{
		{-s - 1.333 + key.Kerf, 3.873 + key.Kerf}, {-s + 1.333 - key.Kerf, 3.873 + key.Kerf},
		{-s + 1.333 - key.Kerf, 9.08 - key.Kerf}, {-s - 1.333 + key.Kerf, 9.08 - key.Kerf},
	}
	stab_path_r := Path{
		{s - 1.333 + key.Kerf, 3.873 + key.Kerf}, {s + 1.333 - key.Kerf, 3.873 + key.Kerf},
		{s + 1.333 - key.Kerf, 9.08 - key.Kerf}, {s - 1.333 + key.Kerf, 9.08 - key.Kerf},
	}
	key.placeStab(k, c, ctx, vertical, flip_stab, stab_path_l, stab_path_r)
}
