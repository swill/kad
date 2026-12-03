KAD - Keyboard Automated Design
===============================

[![GoDoc](https://godoc.org/github.com/swill/kad?status.svg)](https://godoc.org/github.com/swill/kad)

KAD is the SVG CAD engine which powers the mechanical keyboard CAD generation site [builder.swillkb.com](http://builder.swillkb.com/).  If you are going to use this library, you should probably review the documentation site for the published builder in order to understand what all the different features are.  The documentation site is available and kept up to date at [builder-docs.swillkb.com](http://builder-docs.swillkb.com/).

KAD is a Golang library to aid in the design of mechanical keyboard plates and cases.  The keyboard layout uses the standard format developed by the [www.keyboard-layout-editor.com](http://www.keyboard-layout-editor.com/) project.  KAD is designed to produce SVG files which can be taken to a laser or water cutting fabrication shop to be cut.  KAD supports a huge number of features, including but not limited it; 4 switch types, 4 stabilizer types, 3 case types, rounded corners, padding, mount holes, usb cutouts, etc...


## Get Started

```
$ go get github.com/swill/kad
```

KAD is pure Go and needs Go 1.25 or later: SVG, DXF and EPS files are all generated in memory, with no external tools. Polygon clipping uses [go-clipper2](https://github.com/bolom009/go-clipper2).


## Command Line

The `kad` command draws plates from the same JSON settings that [builder.swillkb.com](http://builder.swillkb.com/) uses, and writes every plate in every format:

```
$ go install github.com/swill/kad/cmd/kad@latest
$ kad -out plates settings.json      # the JSON from the Usage example below
Switch Layer: 94.201 x 113.251 mm, 6548.2 mm²
  plates/settings_switch.svg
  plates/settings_switch.dxf
  plates/settings_switch.eps
  ...
```

A layout can be read from its own file with `-layout`, either the JSON that [keyboard-layout-editor.com](http://www.keyboard-layout-editor.com/) downloads or the text of its *Raw data* tab pasted as is, so a settings file is optional:

```
$ kad -layout my-split.txt -formats svg,dxf -name split
$ kad -layout my-split.txt settings.json   # the settings, with this layout
$ cat settings.json | kad -                # settings from stdin
```

Files are named `<name>_<plate>.<format>`. Run `kad -h` for every flag.


## Settings Added to the Builder's

- `"connected-stabs": false` cuts each Cherry (`stab-type` 1 or 2) stabilizer housing on its own, with its side notch on both sides, leaving plate between it and the switch opening, instead of joining both housings through the switch opening (the default). Where a housing on its own would touch the switch opening (2u to 2.75u keys with MX + Alps or Alps switch openings), that key keeps the joined opening. Costar and Alps stabilizers are always separate.
- `"sides": n` on a `custom-circle` (3 or more) draws a regular polygon with its corners on the circle, so `diameter` is its width across the corners (across the flats it is `diameter × cos(180° / n)`). One side is flat at the bottom; `"angle"` turns it clockwise, in degrees.


## Example

### Usage

``` go
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/swill/kad"
)

func main() {
	// you can define settings and the layout in JSON
	json_bytes := []byte(`{
		"switch-type":3,
		"stab-type":1,
		"layout":[
			["Num Lock","/","*","-"],
			[{"f":3},"7\nHome","8\n↑","9\nPgUp",{"h":2}," "],
			["4\n←","5","6\n→"],["1\nEnd","2\n↓","3\nPgDn",{"h":2},"Enter"],
			[{"w":2},"0\nIns",".\nDel"]
		],
		"case": {
			"case-type":"sandwich",
			"mount-holes-num":4,
			"mount-holes-size":3,
			"mount-holes-edge":6
		},
		"top-padding":9,
		"left-padding":9,
		"right-padding":9,
		"bottom-padding":9
	}`)

	// create a new KAD instance
	cad := kad.New()

	// populate the 'cad' instance with the JSON contents
	err := json.Unmarshal(json_bytes, cad)
	if err != nil {
		log.Fatalf("Failed to parse json data into the KAD file\nError: %s", err.Error())
	}

	// and you can define settings via the KAD instance
	cad.Case.UsbWidth = 12 // all dimension are in 'mm'
	cad.Fillet = 3         // 3mm radius on the rounded corners of the case

	// choose the file formats (svg, dxf and eps are all produced by default)
	cad.Result.Formats = []string{kad.FormatSVG, kad.FormatDXF}

	// lets draw the plates now
	err = cad.Draw()
	if err != nil {
		log.Fatalf("Failed to Draw the KAD file\nError: %s", err.Error())
	}

	// the files are returned in memory, one per plate and format
	for _, plate := range cad.Result.Plates {
		for _, file := range cad.Result.Details[plate].Exports {
			name := fmt.Sprintf("usage_example_%s.%s", plate, file.Ext)
			if err := os.WriteFile(name, file.Data, 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
}
```
`Draw` leaves the `Url` of each export empty: set it to wherever you serve `Data` from before sending `cad.Result` to a browser. `Draw` does not change the settings it was given, so it can be called again.

*For more examples, see the cases in `./test/testdata/cases/` and the tests in `./test/`.*


### Output

| Top Layer | Switch Layer |
|:---------:|:------------:|
| ![Top Layer](https://swill.github.io/kad/usage/usage_example_top.svg) | ![Switch Layer](https://swill.github.io/kad/usage/usage_example_switch.svg) |

| Closed Layer | Open Layer |
|:------------:|:----------:|
| ![Closed Layer](https://swill.github.io/kad/usage/usage_example_closed.svg) | ![Open Layer](https://swill.github.io/kad/usage/usage_example_open.svg) |

| Bottom Layer |
|:------------:|
| ![Bottom Layer](https://swill.github.io/kad/usage/usage_example_bottom.svg) |


## License

```
KAD generates SVG CAD files based on a keyboard layout described in JSON.

Copyright (C) 2015-2016  Will Stevens (swill)

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <http://www.gnu.org/licenses/>.
```

