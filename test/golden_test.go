package kad

// Golden-file tests: every case in testdata/cases is drawn and each plate's SVG is compared
// with the copy saved in testdata/golden/<case>/<layer>.svg, along with the plate sizes and
// areas in testdata/golden/<case>/result.json.
//
//	go test ./test                      compare, and write the visual report
//	go test ./test -update              accept the current renders as the new golden files
//	go test ./test -run 'TestGolden/kerf' compare only the cases whose name matches
//
// Each run writes test/report/index.html showing expected and new renders side by side with
// a difference overlay. With -update the report shows what the update changed.

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/swill/kad"
)

var (
	update     = flag.Bool("update", false, "rewrite the golden files in testdata/golden from the current renders")
	reportPath = flag.String("report", filepath.Join("report", "index.html"), "where to write the visual HTML report; empty to skip it")
)

const (
	casesDir  = "testdata/cases"
	goldenDir = "testdata/golden"
	// tolerances for result.json values
	sizeTol = 0.002 // mm
	areaTol = 0.01  // mm²
)

func TestMain(m *testing.M) {
	flag.Parse()
	if !testing.Verbose() {
		log.SetOutput(io.Discard) // kad logs every draw; keep the test output readable
	}
	os.Exit(m.Run())
}

// goldenCase is one input file from testdata/cases. The file holds the JSON body that
// swillkb posts to the engine, plus an optional "description" the engine ignores.
type goldenCase struct {
	Name        string
	Description string
	Input       []byte
}

func loadCases(t *testing.T) []goldenCase {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(casesDir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no cases found in %s: %v", casesDir, err)
	}
	sort.Strings(files)
	cases := make([]goldenCase, 0, len(files))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			Description string `json:"description"`
		}
		if err := json.Unmarshal(data, &meta); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		cases = append(cases, goldenCase{
			Name:        strings.TrimSuffix(filepath.Base(f), ".json"),
			Description: meta.Description,
			Input:       data,
		})
	}
	return cases
}

// resultSummary is the part of kad.Result that describes the drawing, without file URLs.
type resultSummary struct {
	Plates []plateSummary `json:"plates"`
}

type plateSummary struct {
	Layer  string  `json:"layer"`
	Name   string  `json:"name"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Area   float64 `json:"area"`
}

type rendering struct {
	Plates []string                     // layer names, in the order the engine lists them
	SVG    map[string][]byte            // SVG file content by layer name
	Files  map[string]map[string][]byte // every file, by layer name and format
	Result resultSummary
}

// render draws one case through the public API and collects the SVG of every plate.
// It is the only code here that knows how the engine hands back its files.
func render(name string, input []byte, formats ...string) (*rendering, error) {
	cad := kad.New()
	if err := json.Unmarshal(input, cad); err != nil {
		return nil, fmt.Errorf("decoding the case: %w", err)
	}
	if len(formats) == 0 {
		formats = []string{kad.FormatSVG}
	}
	cad.Result.Formats = formats
	cad.Hash = name
	if err := cad.Draw(); err != nil {
		return nil, fmt.Errorf("Draw: %w", err)
	}
	r := &rendering{Plates: cad.Result.Plates, SVG: map[string][]byte{}, Files: map[string]map[string][]byte{}}
	for _, layer := range cad.Result.Plates {
		d := cad.Result.Details[layer]
		r.Files[layer] = map[string][]byte{}
		for _, e := range d.Exports {
			r.Files[layer][e.Ext] = e.Data
		}
		r.SVG[layer] = r.Files[layer][kad.FormatSVG]
		r.Result.Plates = append(r.Result.Plates, plateSummary{
			Layer: layer, Name: d.Name, Width: round3(d.Width), Height: round3(d.Height), Area: round3(d.Area),
		})
	}
	return r, nil
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// Status of a case or a layer in the report.
const (
	statusSame    = "same"
	statusChanged = "changed"
	statusNew     = "new"     // no golden file yet
	statusMissing = "missing" // golden file the render no longer produces
	statusError   = "error"
)

type caseResult struct {
	Name        string
	Description string
	Input       string
	Status      string
	Issues      []string // case-level: render errors and result.json differences
	Layers      []*layerResult
}

type layerResult struct {
	Layer    string
	Status   string
	Issues   []string
	Exp, Act *drawing
	Diff     *layerDiff
	DiffPNG  []byte
	DiffArea float64
	Frame    box
}

func TestGolden(t *testing.T) {
	cases := loadCases(t)
	var results []*caseResult
	for _, c := range cases {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			res := checkCase(t, c)
			results = append(results, res)
			if res.Status == statusSame {
				return
			}
			if *update {
				t.Logf("updated golden files (%s)", res.Status)
				return
			}
			var b strings.Builder
			for _, s := range res.Issues {
				fmt.Fprintf(&b, "\n  %s", s)
			}
			for _, l := range res.Layers {
				for _, s := range l.Issues {
					fmt.Fprintf(&b, "\n  %s: %s", l.Layer, s)
				}
			}
			t.Errorf("render differs from the golden files:%s\nrun with -update to accept it", b.String())
		})
	}
	if *update {
		pruneGolden(t, cases)
	}
	if *reportPath != "" && len(results) > 0 {
		path, err := writeReport(*reportPath, results, *update)
		if err != nil {
			t.Errorf("writing the report: %v", err)
			return
		}
		changed := 0
		for _, r := range results {
			if r.Status != statusSame {
				changed++
			}
		}
		if changed > 0 || testing.Verbose() {
			t.Logf("visual report (%d of %d cases changed): file://%s", changed, len(results), path)
		}
	}
}

// checkCase renders one case, compares it with its golden files and, with -update,
// writes the new golden files.
func checkCase(t *testing.T, c goldenCase) *caseResult {
	res := &caseResult{Name: c.Name, Description: c.Description, Input: string(c.Input), Status: statusSame}
	dir := filepath.Join(goldenDir, c.Name)

	r, err := render(c.Name, c.Input)
	if err != nil {
		res.Status = statusError
		res.Issues = append(res.Issues, "render failed: "+err.Error())
		if *update {
			t.Errorf("not updating %s: %v", c.Name, err)
		}
		return res
	}

	// layers: those rendered, in engine order, then golden ones no longer rendered
	golden := map[string][]byte{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.svg"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		golden[strings.TrimSuffix(filepath.Base(f), ".svg")] = data
	}
	layers := append([]string(nil), r.Plates...)
	var stale []string
	for l := range golden {
		if _, ok := r.SVG[l]; !ok {
			stale = append(stale, l)
		}
	}
	sort.Strings(stale)
	layers = append(layers, stale...)

	for _, layer := range layers {
		lr := compareLayer(layer, golden[layer], r.SVG[layer])
		res.Layers = append(res.Layers, lr)
		if lr.Status != statusSame {
			res.Status = statusChanged
		}
	}

	// sizes and areas
	var want resultSummary
	data, err := os.ReadFile(filepath.Join(dir, "result.json"))
	switch {
	case err != nil:
		res.Issues = append(res.Issues, "no golden result.json")
		res.Status = statusChanged
	case json.Unmarshal(data, &want) != nil:
		res.Issues = append(res.Issues, "golden result.json is not valid JSON")
		res.Status = statusChanged
	default:
		if issues := compareResults(want, r.Result); len(issues) > 0 {
			res.Issues = append(res.Issues, issues...)
			res.Status = statusChanged
		}
	}
	if len(golden) == 0 && err != nil {
		res.Status = statusNew
	}

	if *update && res.Status != statusSame {
		if err := writeGolden(dir, r, stale); err != nil {
			t.Fatalf("writing golden files: %v", err)
		}
	}
	return res
}

func compareLayer(layer string, golden, rendered []byte) *layerResult {
	lr := &layerResult{Layer: layer, Status: statusSame}
	var err error
	if golden != nil {
		if lr.Exp, err = parseSVG(golden); err != nil {
			lr.Issues = append(lr.Issues, "cannot read the golden SVG: "+err.Error())
		}
	}
	if rendered != nil {
		if lr.Act, err = parseSVG(rendered); err != nil {
			lr.Issues = append(lr.Issues, "cannot read the rendered SVG: "+err.Error())
		}
	}
	switch {
	case golden == nil:
		lr.Status = statusNew
		lr.Issues = append(lr.Issues, "new layer with no golden file")
	case rendered == nil:
		lr.Status = statusMissing
		lr.Issues = append(lr.Issues, "layer is no longer rendered")
	case lr.Exp == nil || lr.Act == nil:
		lr.Status = statusError
	default:
		lr.Diff = compareDrawings(lr.Exp, lr.Act)
		if lr.Diff.changed() {
			lr.Status = statusChanged
			lr.Issues = append(lr.Issues, lr.Diff.Issues...)
		}
	}
	switch {
	case lr.Exp != nil && lr.Act != nil:
		lr.Frame = lr.Exp.frame().union(lr.Act.frame())
	case lr.Exp != nil:
		lr.Frame = lr.Exp.frame()
	case lr.Act != nil:
		lr.Frame = lr.Act.frame()
	}
	if lr.Status == statusChanged {
		png, area, err := materialDiff(lr.Exp, lr.Act, lr.Frame)
		if err == nil {
			lr.DiffPNG, lr.DiffArea = png, area
			lr.Issues = append(lr.Issues, fmt.Sprintf("material added or removed: about %.3f mm²", area))
		}
	}
	return lr
}

func compareResults(want, got resultSummary) []string {
	var issues []string
	wl, gl := layerNames(want), layerNames(got)
	if wl != gl {
		issues = append(issues, fmt.Sprintf("plates changed: %s → %s", wl, gl))
	}
	byLayer := map[string]plateSummary{}
	for _, p := range want.Plates {
		byLayer[p.Layer] = p
	}
	for _, g := range got.Plates {
		w, ok := byLayer[g.Layer]
		if !ok {
			continue
		}
		if w.Name != g.Name {
			issues = append(issues, fmt.Sprintf("%s: name %q → %q", g.Layer, w.Name, g.Name))
		}
		if math.Abs(w.Width-g.Width) > sizeTol || math.Abs(w.Height-g.Height) > sizeTol {
			issues = append(issues, fmt.Sprintf("%s: reported size %.3f × %.3f → %.3f × %.3f mm", g.Layer, w.Width, w.Height, g.Width, g.Height))
		}
		if math.Abs(w.Area-g.Area) > areaTol {
			issues = append(issues, fmt.Sprintf("%s: reported area %.3f → %.3f mm²", g.Layer, w.Area, g.Area))
		}
	}
	return issues
}

func layerNames(r resultSummary) string {
	names := make([]string, len(r.Plates))
	for i, p := range r.Plates {
		names[i] = p.Layer
	}
	return strings.Join(names, ", ")
}

// writeGolden saves a case's renders as its golden files, leaving unchanged files untouched.
func writeGolden(dir string, r *rendering, stale []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, layer := range r.Plates {
		if err := writeIfChanged(filepath.Join(dir, layer+".svg"), r.SVG[layer]); err != nil {
			return err
		}
	}
	for _, layer := range stale {
		if err := os.Remove(filepath.Join(dir, layer+".svg")); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(r.Result, "", "  ")
	if err != nil {
		return err
	}
	return writeIfChanged(filepath.Join(dir, "result.json"), append(data, '\n'))
}

func writeIfChanged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return os.WriteFile(path, data, 0o644)
}

// pruneGolden removes golden directories whose case file no longer exists.
func pruneGolden(t *testing.T, cases []goldenCase) {
	known := map[string]bool{}
	for _, c := range cases {
		known[c.Name] = true
	}
	dirs, _ := os.ReadDir(goldenDir)
	for _, d := range dirs {
		if d.IsDir() && !known[d.Name()] {
			t.Logf("removing golden files of deleted case %s", d.Name())
			if err := os.RemoveAll(filepath.Join(goldenDir, d.Name())); err != nil {
				t.Error(err)
			}
		}
	}
}
