package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRelaxJSON(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{w:2}`, `{"w":2}`},
		{`[{r:-3,rx:0, ry : 0},"a"]`, `[{"r":-3,"rx":0, "ry" : 0},"a"]`},
		{`["{w:2}","x:y",{a:"b,c:d"}]`, `["{w:2}","x:y",{"a":"b,c:d"}]`}, // strings are left alone
		{`["say \"w:2\"",{d:true}]`, `["say \"w:2\"",{"d":true}]`},
		{`{"switch-type":3,"layout":[[1,true]]}`, `{"switch-type":3,"layout":[[1,true]]}`}, // strict JSON is unchanged
	}
	for _, c := range cases {
		if got := string(relaxJSON([]byte(c.in))); got != c.want {
			t.Errorf("relaxJSON(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestParseLayout(t *testing.T) {
	want := []interface{}{
		[]interface{}{map[string]interface{}{"w": 2.0}, "A", "B"},
		[]interface{}{"C"},
	}
	cases := map[string]string{
		"KLE JSON download":     `[[{"w":2},"A","B"],["C"]]`,
		"KLE raw data":          "[{w:2},\"A\",\"B\"],\n[\"C\"]",
		"raw data with spacing": "\n  [{w:2},\"A\",\"B\"],\n  [\"C\"]\n",
	}
	for name, in := range cases {
		got, err := parseLayout([]byte(in))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %#v", name, got)
		}
	}

	// a single row of raw data is a layout of one row
	got, err := parseLayout([]byte(`[{w:2},"A"]`))
	if err != nil || len(got) != 1 {
		t.Errorf("single row: got %#v, %v", got, err)
	}
	// KLE metadata comes first and is kept
	got, err = parseLayout([]byte(`{name:"pad"},["A"]`))
	if err != nil || len(got) != 2 {
		t.Errorf("metadata: got %#v, %v", got, err)
	}
	if _, err := parseLayout([]byte(`"just a label"`)); err == nil {
		t.Error("a bare string should not be a layout")
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "pad.json")
	layout := filepath.Join(dir, "split.txt")
	// a sandwich case from the settings, with a layout pasted from KLE's raw data
	// (a rotated column, then r:0 to straighten the rest)
	os.WriteFile(settings, []byte(`{"case":{"case-type":"sandwich"},"top-padding":5,"left-padding":5,"right-padding":5,"bottom-padding":5,"layout":[["ignored"]]}`), 0o644)
	os.WriteFile(layout, []byte("[{r:-3,rx:0,ry:0,y:1.21,x:0.44},\"a\",\"e\"],\n[{x:0.44},\"b\",\"b\"],\n[{r:0,y:-2.5,x:2.75},\"z\",\"Z\"]"), 0o644)

	out := filepath.Join(dir, "out")
	var stdout bytes.Buffer
	if err := run([]string{"-layout", layout, "-out", out, "-formats", "svg, dxf", settings}, nil, &stdout); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(out, "*"))
	if len(files) != 10 { // 5 sandwich plates in 2 formats
		t.Errorf("wrote %d files, want 10:\n%s", len(files), strings.Join(files, "\n"))
	}
	svg, err := os.ReadFile(filepath.Join(out, "pad_switch.svg"))
	if err != nil || !bytes.HasPrefix(svg, []byte("<?xml")) {
		t.Errorf("pad_switch.svg is not an SVG: %v", err)
	}
	if !strings.Contains(stdout.String(), "Switch Layer:") {
		t.Errorf("summary missing the switch plate:\n%s", stdout.String())
	}

	// settings from stdin, named with -name
	stdin := strings.NewReader(`{"layout":[["A","B"]]}`)
	stdout.Reset()
	if err := run([]string{"-out", out, "-name", "piped", "-formats", "svg", "-"}, stdin, &stdout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "piped_switch.svg")); err != nil {
		t.Error(err)
	}
}

func TestRunErrors(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.json")
	os.WriteFile(empty, []byte(`{}`), 0o644)
	var stdout bytes.Buffer
	for name, args := range map[string][]string{
		"no input":       {},
		"no layout":      {empty},
		"bad format":     {"-formats", "png", "-layout", "/dev/null", empty},
		"too many files": {empty, empty},
	} {
		if err := run(args, nil, &stdout); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	// the settings must still be valid JSON once keys are quoted
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte(`{layout:[["A"]`), 0o644)
	if err := run([]string{bad}, nil, &stdout); err == nil {
		t.Error("bad JSON: expected an error")
	}
}
