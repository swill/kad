package kad

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"reflect"
)

const (
	PRECISION float64 = 1000
	OVERLAP           = 0.001
)

// File formats Draw can produce. Every format is generated in Go, in memory.
const (
	FormatSVG = "svg"
	FormatDXF = "dxf"
	FormatEPS = "eps"
)

// KAD holds the settings of a drawing and, once Draw has run, its result.
// All dimensions are in millimetres.
type KAD struct {
	Hash           string  // identifies the drawing in log messages
	UOM            string  // unit written in the SVG width and height
	U1             float64 `json:"key-unit"`
	DMZ            float64
	Width          float64
	Height         float64
	LayoutCenter   Point
	CaseCenter     Point
	Fillet         float64 `json:"fillet"`
	Kerf           float64 `json:"kerf"`
	Xoff           float64
	TopPad         float64         `json:"top-padding"`
	LeftPad        float64         `json:"left-padding"`
	RightPad       float64         `json:"right-padding"`
	BottomPad      float64         `json:"bottom-padding"`
	Xgrow          float64         `json:"grow_x"`
	Ygrow          float64         `json:"grow_y"`
	SwitchType     int             `json:"switch-type"`
	StabType       int             `json:"stab-type"`
	ConnectedStabs bool            `json:"connected-stabs"` // join Cherry stabilizer housings through the switch opening (the default); false cuts each housing on its own
	Case           Case            `json:"case"`
	CustomPolygons []CustomPolygon `json:"custom"`
	RawLayout      []interface{}   `json:"layout"`
	Layout         [][]Key         `json:"-"` // ignore in 'unmarshal'
	Layers         map[string]*Layer
	SvgStyle       string  // style of every SVG polygon; the stroke width and colour are added to it
	LineColor      string  `json:"line-color"`
	LineWeight     float64 `json:"line-weight"`
	Result         Result
	Bounds         Bounds
	shift          Point // moves the layout so keys turned above or left of the origin stay on the plate
}

type Result struct {
	HasLayers bool                      `json:"has_layers"`
	Plates    []string                  `json:"plates"`
	Formats   []string                  `json:"formats"`
	Details   map[string]*ResultDetails `json:"details"`
}

type ResultDetails struct {
	Name    string   `json:"name"`
	Width   float64  `json:"width"`
	Height  float64  `json:"height"`
	Area    float64  `json:"area"`
	Exports []Export `json:"exports"`
}

// Export is one plate drawn in one file format.
type Export struct {
	Ext         string `json:"ext"`
	Url         string `json:"url"` // not set by kad: set it to wherever the caller serves Data from
	ContentType string `json:"-"`
	Data        []byte `json:"-"` // the file content
}

type Layer struct {
	CutPolys  []Path
	KeepPolys []Path
	Width     float64
	Height    float64
}

type Bounds struct {
	Xmin float64
	Xmax float64
	Ymin float64
	Ymax float64
}

func New() *KAD {
	return &KAD{
		Hash:           "",
		UOM:            "mm",
		U1:             19.05,
		DMZ:            5,
		Width:          0,
		Height:         0,
		LayoutCenter:   Point{},
		CaseCenter:     Point{},
		Fillet:         0,
		Kerf:           0,
		Xoff:           0,
		TopPad:         0,
		LeftPad:        0,
		RightPad:       0,
		BottomPad:      0,
		Xgrow:          0,
		Ygrow:          0,
		SwitchType:     SWITCHMXH,
		StabType:       STABCHERRYCOSTAR,
		ConnectedStabs: true,
		Case: Case{
			EdgeWidth:   0,
			LeftWidth:   0,
			RightWidth:  0,
			TopWidth:    0,
			BottomWidth: 0,
			UsbLocation: 0,
			UsbWidth:    10,
		},
		Layers:     make(map[string]*Layer),
		SvgStyle:   "fill:none",
		LineColor:  "black",
		LineWeight: 0.05,
		Result: Result{
			HasLayers: false,
			Plates:    []string{},
			Formats:   []string{FormatSVG, FormatDXF, FormatEPS},
			Details:   make(map[string]*ResultDetails),
		},
	}
}

// Draw draws every plate of the layout in each format listed in Result.Formats.
// The files are returned in memory, in Result.Details[plate].Exports.
//
// Draw does not change the settings it was given, so it can be called again,
// for instance after changing a setting.
func (k *KAD) Draw() error {
	for _, f := range k.Result.Formats {
		if exporters[f] == nil {
			return fmt.Errorf("kad: unsupported format %q", f)
		}
	}

	d, err := k.drawKeys(Point{})
	if err != nil {
		return err
	}
	// the plate starts at the origin, so keys of a rotated cluster that turn above or left
	// of it would be cut off: draw them again, moved down and right by as much as they stick out
	if shift := d.overhang(); shift.X > 0 || shift.Y > 0 {
		if d, err = k.drawKeys(shift); err != nil {
			return err
		}
	}
	d.UpdateLayerDimensions()
	d.DrawHoles()
	if err := d.FinalizePolygons(); err != nil {
		return err
	}
	d.FinalizeLayerDimensions()
	if err := d.export(); err != nil {
		log.Printf("ERROR exporting %s: %s", d.Hash, err.Error())
		return err
	}

	// hand back what was drawn, leaving the settings as they were
	k.Result = d.Result
	k.Layout, k.Layers, k.Bounds = d.Layout, d.Layers, d.Bounds
	k.Width, k.Height = d.Width, d.Height
	k.CaseCenter, k.LayoutCenter = d.CaseCenter, d.LayoutCenter
	return nil
}

// drawKeys draws the switch and stabilizer openings on a working copy of the settings,
// with the layout moved by shift.
func (k *KAD) drawKeys(shift Point) (*KAD, error) {
	d := k.workingCopy()
	d.shift = shift
	d.Kerf = d.Kerf / 2 // set kerf to be half of the real kerf as we are working from the center of the kerf

	d.InitCaseLayers()
	d.InitCaseEdges()

	if err := d.ParseLayout(); err != nil { // populates d.Layout with Keys
		log.Printf("ERROR in ParseLayout, exiting early...")
		return nil, err
	}
	// grow_x and grow_y are the total growth of a cut-out, so each side grows by half,
	// whether they were set at the top level or in the layout's settings
	d.Xgrow, d.Ygrow = d.Xgrow/2, d.Ygrow/2
	d.DrawLayout()
	return d, nil
}

// overhang is how far the drawn keycaps reach above and left of where an unrotated key
// at the origin would sit, which is where the padding starts. It is 0 when they don't.
func (k *KAD) overhang() Point {
	o := k.origin()
	edge := Point{o.X + k.Kerf - OVERLAP, o.Y + k.Kerf - OVERLAP} // top-left of a key at the origin
	const tolerance = 1e-6                                        // mm; rounding is not an overhang
	var shift Point
	if d := edge.X - k.Bounds.Xmin; d > tolerance {
		shift.X = d
	}
	if d := edge.Y - k.Bounds.Ymin; d > tolerance {
		shift.Y = d
	}
	return shift
}

// origin is where the layout's 0,0 sits on the plate.
func (k *KAD) origin() Point {
	return Point{k.DMZ + k.LeftPad + k.shift.X, k.DMZ + k.TopPad + k.shift.Y}
}

// clusterOrigin is the point a rotated cluster turns about: its rx, ry.
func (k *KAD) clusterOrigin(ctx Key) Point {
	o := k.origin()
	return Point{o.X + ctx.Xabs*k.U1, o.Y + ctx.Yabs*k.U1}
}

// workingCopy returns a copy of the settings with fresh drawing state, which Draw
// can change freely.
func (k *KAD) workingCopy() *KAD {
	d := *k
	d.CustomPolygons = append([]CustomPolygon(nil), k.CustomPolygons...)
	d.Layout = nil
	d.Layers = make(map[string]*Layer)
	d.Bounds = Bounds{}
	d.Result = Result{
		HasLayers: k.Result.HasLayers,
		Plates:    []string{},
		Formats:   append([]string(nil), k.Result.Formats...),
		Details:   make(map[string]*ResultDetails),
	}
	return &d
}

// export draws every plate in every requested format.
func (k *KAD) export() error {
	for _, layer := range k.Result.Plates {
		exports := make([]Export, 0, len(k.Result.Formats))
		for _, ext := range k.Result.Formats {
			e := exporters[ext]
			data, err := e.write(k, layer)
			if err != nil {
				return fmt.Errorf("%s %s: %w", layer, ext, err)
			}
			exports = append(exports, Export{Ext: ext, ContentType: e.contentType, Data: data})
		}
		k.Result.Details[layer].Exports = exports
	}
	return nil
}

// Parse the layout and populate all the important information in the KAD object.
func (k *KAD) ParseLayout() error {
	var err error
	kad_map := false // if there is user data passed to be added to the KAD object
	// see if the first element in the list is a map of user defined settings
	if len(k.RawLayout) > 0 && (reflect.ValueOf(k.RawLayout[0])).Kind() == reflect.Map {
		log.Printf("user settings: %s\n", json_str(k.RawLayout[0]))
		tmp_json, err := json.Marshal(k.RawLayout[0])
		if err != nil {
			log.Printf("ERROR Marshaling user settings\nRawLayout[0]: %s\n%s", json_str(k.RawLayout[0]), err.Error())
			return err
		}
		err = json.Unmarshal(tmp_json, &k) // popluate the KAD with the user specified
		if err != nil {
			log.Printf("ERROR Unmarshaling user settings\nRawLayout[0]: %s\n%s", json_str(k.RawLayout[0]), err.Error())
			return err
		}
		kad_map = true
	}
	// parse the keyboard layout from the slice of slices
	key_map := false // boolean to track if the key has already been handled by a map
	// we now need to make it a [][]interface{} as we now know it has that format (in theory)
	raw_layout := make([][]interface{}, 0)
	var tmp_raw []byte
	if kad_map && len(k.RawLayout) > 1 {
		tmp_raw, err = json.Marshal(k.RawLayout[1:])
		if err != nil {
			log.Printf("ERROR Marshaling layout\nRawLayout[1:]: %s\n%s", json_str(k.RawLayout[1:]), err.Error())
			return err
		}
	} else {
		tmp_raw, err = json.Marshal(k.RawLayout)
		if err != nil {
			log.Printf("ERROR Marshaling layout\nRawLayout: %s\n%s", json_str_ary(k.RawLayout), err.Error())
			return err
		}
	}
	err = json.Unmarshal(tmp_raw, &raw_layout) // use provided description of the key
	if err != nil {
		log.Printf("ERROR Unmarshaling layout\nRawLayout: %s\n%s", json_str_ary(k.RawLayout), err.Error())
		return err
	}
	for row := range raw_layout {
		row_layout := make([]Key, 0)
		for k := range raw_layout[row] {
			key := &Key{}
			key.Stab = -1 // since 0 is a valid entry
			// populate the Key
			if (reflect.ValueOf(raw_layout[row][k])).Kind() == reflect.Map {
				tmp_key, err := json.Marshal(raw_layout[row][k])
				if err != nil {
					log.Printf("ERROR Marshaling key details\nraw_layout[row][k]: %s\n%s", json_str(raw_layout[row][k]), err.Error())
					return err
				}
				err = json.Unmarshal(tmp_key, &key) // use provided description of the key
				if err != nil {
					log.Printf("ERROR Unmarshaling key details\nraw_layout[row][k]: %s\n%s", json_str(raw_layout[row][k]), err.Error())
					return err
				}
				m := raw_layout[row][k].(map[string]interface{})
				_, key.HasRotateCluster = m["r"]
				_, key.HasXabs = m["rx"]
				_, key.HasYabs = m["ry"]
				if key.Width < 1 {
					key.Width = 1
				}
				if key.Height < 1 {
					key.Height = 1
				}
				if key.Xrel < 0 && len(row_layout) > 0 { // set stacked on previous key
					prev_key := row_layout[len(row_layout)-1] // get the prev_key
					prev_key.Stacked = true                   // set stacked for prev_key
					row_layout[len(row_layout)-1] = prev_key  // update the row_layout
				}
				row_layout = append(row_layout, *key)
				key_map = true // this will ignore the next non-map key
			} else {
				if !key_map { // only handle if it was not already handled as a key_map, set to defaults
					key.Width = 1
					key.Height = 1
					row_layout = append(row_layout, *key)
				}
				key_map = false
			}
		}
		// add the row of Keys
		k.Layout = append(k.Layout, row_layout)
	}
	return nil
}

// Draw the switch and stabilizer openings for this KAD layout.
func (k *KAD) DrawLayout() {
	prev_width := 0.0
	prev_y_off := 0.0
	c := &Key{}
	o := k.origin()
	p := &Point{o.X + k.Kerf, o.Y + k.Kerf}
	drawn := false
	for ri, row := range k.Layout {
		for ki, key := range row {
			// handle absolute positioned keys and rotated clusters
			// a value of 0 is applied too: r:0 ends a rotated cluster and rx:0 or ry:0 moves its origin
			if key.HasRotateCluster {
				c.RotateCluster = key.RotateCluster
			}
			if key.HasXabs {
				c.Xabs = key.Xabs
			}
			if key.HasYabs {
				c.Yabs = key.Yabs
			}
			switch {
			case ri == 0 && ki == 0: // first key
				p.X += key.Xrel*k.U1 + key.Width*k.U1/2
				p.Y += key.Yrel*k.U1 + k.U1/2
				if c.Xabs != 0 || c.Yabs != 0 { // handle absolute positioned keys
					p.X += c.Xabs * k.U1
					p.Y += c.Yabs * k.U1
				}
			case ki == 0: // change rows
				p.X = o.X + k.Kerf + key.Xrel*k.U1 + key.Width*k.U1/2
				switch {
				case key.HasXabs || key.HasYabs: // the first row in a cluster
					p.X += c.Xabs * k.U1
					p.Y = o.Y + k.Kerf + c.Yabs*k.U1 + key.Yrel*k.U1 + k.U1/2
				case c.Xabs != 0 || c.Yabs != 0: // a cluster row, but not the first cluster row
					p.X += c.Xabs * k.U1
					p.Y += key.Yrel*k.U1 + k.U1
				default: // all other keys
					p.Y += key.Yrel*k.U1 + k.U1
				}
			default:
				p.X += prev_width*k.U1/2 + key.Xrel*k.U1 + key.Width*k.U1/2
			}
			if prev_y_off != 0 {
				p.Y += -prev_y_off
				prev_y_off = 0.0
			}
			if key.Height > 1 {
				prev_y_off = key.Height*k.U1/2 - k.U1/2
				p.Y += prev_y_off
			}
			prev_width = key.Width
			if key.Decal { // decals are labels: they move the layout along but are not cut
				continue
			}
			key.Draw(k, *p, *c, !drawn) // the first key drawn starts the bounds
			drawn = true
		}
	}
}

// update the dimensions of the kad based on what has been added
func (k *KAD) UpdateLayerDimensions() {
	k.Width = k.Bounds.Xmax + k.RightPad + k.Kerf - k.DMZ
	k.Height = k.Bounds.Ymax + k.BottomPad + k.Kerf - k.DMZ
	k.CaseCenter = Point{k.DMZ + (k.Width / 2), k.DMZ + (k.Height / 2)}
	k.LayoutCenter = Point{
		(k.Bounds.Xmax-k.Bounds.Xmin)/2 + k.Bounds.Xmin,
		(k.Bounds.Ymax-k.Bounds.Ymin)/2 + k.Bounds.Ymin}

	// update the result dimensions while we are at it
	for _, layer := range k.Result.Plates {
		switch {
		case (layer == OPENLAYER || layer == CLOSEDLAYER) && k.TopPad < 0 && k.BottomPad < 0:
			if k.Case.EdgeWidth > 0 {
				k.Result.Details[layer].Width = 2*k.Case.EdgeWidth + 4*k.Kerf + 10 // layout the two parts 10mm apart
			} else {
				k.Result.Details[layer].Width = k.LeftPad + k.RightPad + 4*k.Kerf + 10 // layout the two parts 10mm apart
			}
			k.Result.Details[layer].Height = k.Height
		case (layer == OPENLAYER || layer == CLOSEDLAYER) && k.LeftPad < 0 && k.RightPad < 0:
			if k.Case.EdgeWidth > 0 {
				k.Result.Details[layer].Height = 2*k.Case.EdgeWidth + 4*k.Kerf + 10 // layout the two parts 10mm apart
			} else {
				k.Result.Details[layer].Height = k.TopPad + k.BottomPad + 4*k.Kerf + 10 // layout the two parts 10mm apart
			}
			k.Result.Details[layer].Width = k.Width
		default:
			k.Result.Details[layer].Width = k.Width
			k.Result.Details[layer].Height = k.Height
		}
	}
}

// Finalize the polygons before they go for file processing
func (k *KAD) FinalizeLayerDimensions() {
	// update the bounds again
	for _, layer := range k.Result.Plates {
		for _, path := range k.Layers[layer].KeepPolys {
			k.UpdateBounds(path, false)
		}
	}

	// determine the offset from the new bounds
	offset := &Point{0.0, 0.0}
	if k.Bounds.Xmin-k.DMZ < 0 {
		offset.X = -(k.Bounds.Xmin - k.DMZ)
	}
	if k.Bounds.Ymin-k.DMZ < 0 {
		offset.Y = -(k.Bounds.Ymin - k.DMZ)
	}

	// get the new dimensions
	k.Width = k.Bounds.Xmax - k.Bounds.Xmin
	k.Height = k.Bounds.Ymax - k.Bounds.Ymin
	k.CaseCenter.X += offset.X
	k.CaseCenter.Y += offset.Y
	k.LayoutCenter.X += offset.X
	k.LayoutCenter.Y += offset.Y

	// shift the points based on the updated dimensions
	for _, layer := range k.Result.Plates {
		// shift points by offset
		for p := range k.Layers[layer].KeepPolys {
			k.Layers[layer].KeepPolys[p].Rel(*offset)
		}
		// update result sizes
		switch {
		case (layer == OPENLAYER || layer == CLOSEDLAYER) && k.TopPad < 0 && k.BottomPad < 0:
			k.Result.Details[layer].Height = k.Height
		case (layer == OPENLAYER || layer == CLOSEDLAYER) && k.LeftPad < 0 && k.RightPad < 0:
			k.Result.Details[layer].Width = k.Width
		default:
			k.Result.Details[layer].Width = k.Width
			k.Result.Details[layer].Height = k.Height
		}
	}
}

// determine the size of the canvas by checking the bounds of the keys.
func (k *KAD) UpdateBounds(path Path, init bool) {
	for i, point := range path {
		if init && i == 0 { // start the bounds from the first point, then grow them
			k.Bounds = Bounds{Xmin: point.X, Xmax: point.X, Ymin: point.Y, Ymax: point.Y}
			continue
		}
		k.Bounds.Xmin = math.Min(k.Bounds.Xmin, point.X)
		k.Bounds.Xmax = math.Max(k.Bounds.Xmax, point.X)
		k.Bounds.Ymin = math.Min(k.Bounds.Ymin, point.Y)
		k.Bounds.Ymax = math.Max(k.Bounds.Ymax, point.Y)
	}
}

func json_str_ary(input []interface{}) string {
	raw_json, err := json.Marshal(input)
	if err != nil {
		return fmt.Sprintf("%+v", input)
	}
	return string(raw_json)
}

func json_str(input interface{}) string {
	raw_json, err := json.Marshal(input)
	if err != nil {
		return fmt.Sprintf("%+v", input)
	}
	return string(raw_json)
}

func in_strings(query string, strings []string) bool {
	for _, x := range strings {
		if x == query {
			return true
		}
	}
	return false
}

func in_ints(query int, ints []int) bool {
	for _, x := range ints {
		if x == query {
			return true
		}
	}
	return false
}

func in_floats(query float64, floats []float64) bool {
	for _, x := range floats {
		if x == query {
			return true
		}
	}
	return false
}
