// Command kad draws keyboard plates from a JSON file, the same settings that
// builder.swillkb.com sends to the engine, and writes each plate in each format.
//
//	kad [flags] settings.json
//
// The settings file holds the layout and the plate settings, for example:
//
//	{"switch-type": 3, "stab-type": 1, "layout": [["Esc", "Q"], ["A", "S"]]}
//
// With -layout, the layout is read from its own file instead, either the JSON that
// keyboard-layout-editor.com downloads or the text of its Raw data tab, so it can be
// pasted as is. A settings file is then optional.
//
// Files are named <name>_<plate>.<format>, for example kad_switch.svg.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/swill/kad"
)

func main() {
	log.SetFlags(0)
	err := run(os.Args[1:], os.Stdin, os.Stdout)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return
	case err != nil:
		fmt.Fprintln(os.Stderr, "kad:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("kad", flag.ContinueOnError)
	fs.SetOutput(stdout)
	layoutFile := fs.String("layout", "", "read the layout from this file, as KLE JSON or KLE raw data (overrides the settings' layout)")
	outDir := fs.String("out", ".", "directory to write the files to")
	name := fs.String("name", "", "file name prefix (default: the settings or layout file name, or kad)")
	formats := fs.String("formats", "svg,dxf,eps", "comma-separated formats to write: svg, dxf, eps")
	verbose := fs.Bool("v", false, "show the engine's log messages")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: kad [flags] [settings.json | -]")
		fmt.Fprintln(fs.Output(), "Draws keyboard plates from builder.swillkb.com settings. Use - to read the settings from stdin.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("expected one settings file, got %d", fs.NArg())
	}
	if !*verbose {
		log.SetOutput(io.Discard) // the engine logs every draw
	}

	cad := kad.New()
	settingsFile := fs.Arg(0)
	if settingsFile == "" && *layoutFile == "" {
		fs.Usage()
		return errors.New("give a settings file, a layout file (-layout), or both")
	}
	if settingsFile != "" {
		data, err := readInput(settingsFile, stdin)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(relaxJSON(data), cad); err != nil {
			return fmt.Errorf("reading the settings in %s: %w", settingsFile, err)
		}
	}
	if *layoutFile != "" {
		data, err := readInput(*layoutFile, stdin)
		if err != nil {
			return err
		}
		layout, err := parseLayout(data)
		if err != nil {
			return fmt.Errorf("reading the layout in %s: %w", *layoutFile, err)
		}
		cad.RawLayout = layout
	}
	if len(cad.RawLayout) == 0 {
		return errors.New("there is no layout: add \"layout\" to the settings or use -layout")
	}

	cad.Result.Formats = nil
	for _, f := range strings.Split(*formats, ",") {
		if f = strings.ToLower(strings.TrimSpace(f)); f != "" {
			cad.Result.Formats = append(cad.Result.Formats, f)
		}
	}
	prefix := *name
	if prefix == "" {
		prefix = baseName(settingsFile, *layoutFile)
	}
	cad.Hash = prefix
	if err := cad.Draw(); err != nil {
		return err
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	for _, plate := range cad.Result.Plates {
		d := cad.Result.Details[plate]
		fmt.Fprintf(stdout, "%s: %.3f x %.3f mm, %.1f mm²\n", d.Name, d.Width, d.Height, d.Area)
		for _, e := range d.Exports {
			path := filepath.Join(*outDir, fmt.Sprintf("%s_%s.%s", prefix, plate, e.Ext))
			if err := os.WriteFile(path, e.Data, 0o644); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "  %s\n", path)
		}
	}
	return nil
}

func readInput(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

// baseName is the default file name prefix: the name of the first input file that is a file.
func baseName(paths ...string) string {
	for _, p := range paths {
		if p != "" && p != "-" {
			return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		}
	}
	return "kad"
}

// parseLayout reads a layout as keyboard-layout-editor.com gives it: the downloaded JSON
// (an array of rows) or the Raw data text (the rows without the outer brackets, and
// with unquoted keys such as {w:2}).
func parseLayout(data []byte) ([]interface{}, error) {
	data = bytes.TrimSpace(relaxJSON(data))
	var layout []interface{}
	if err := json.Unmarshal(data, &layout); err == nil && isLayout(layout) {
		return layout, nil
	}
	wrapped := append(append([]byte{'['}, data...), ']')
	if err := json.Unmarshal(wrapped, &layout); err != nil {
		return nil, err
	}
	if !isLayout(layout) {
		return nil, errors.New("expected rows of keys, such as [\"Esc\",\"Q\"],[\"A\",\"S\"]")
	}
	return layout, nil
}

// isLayout reports whether v is a list of rows, which may start with a metadata object.
// A single row is not: its items are key labels and key properties.
func isLayout(v []interface{}) bool {
	if len(v) == 0 {
		return false
	}
	for i, item := range v {
		switch item.(type) {
		case []interface{}:
		case map[string]interface{}:
			if i != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// relaxJSON quotes the bare object keys that KLE raw data uses ({w:2} becomes {"w":2}),
// leaving strings untouched, so the standard JSON decoder can read it.
func relaxJSON(data []byte) []byte {
	out := make([]byte, 0, len(data)+len(data)/8)
	inString, escaped := false, false
	last := byte(0) // the last non-space byte outside a string
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString {
			out = append(out, ch)
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
				last = '"'
			}
			continue
		}
		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}
		if (last == '{' || last == ',') && isIdentStart(ch) {
			j := i
			for j < len(data) && isIdentPart(data[j]) {
				j++
			}
			k := j
			for k < len(data) && isSpace(data[k]) {
				k++
			}
			if k < len(data) && data[k] == ':' {
				out = append(out, '"')
				out = append(out, data[i:j]...)
				out = append(out, '"')
				last = '"'
				i = j - 1
				continue
			}
		}
		out = append(out, ch)
		if !isSpace(ch) {
			last = ch
		}
	}
	return out
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentPart(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
