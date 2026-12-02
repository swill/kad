Contributing
============

KAD is a personal project which I try to maintain the the best of my ability on the side.  I have had a hard time keeping up with the maintenance in recent years, mainly due to time, but I do intend to continue to maintain this project.

Testing
-------

The tests in `./test` draw every case in `test/testdata/cases` and compare each plate's SVG with the saved copy in `test/testdata/golden/<case>/<layer>.svg`, along with the plate sizes and areas in `result.json`.

```bash
go test ./test                           # compare every case
go test ./test -run 'TestGolden/kerf'    # compare only cases whose name matches
go test ./test -v                        # also print where the report is
```

The comparison is by geometry, not by text.  Polygon order, start point, winding direction, duplicate or collinear points and number formatting are ignored; any change to a cut path, the canvas size, the line style or a reported size or area fails the test (coordinates within 0.002 mm count as equal).

### Reviewing changes

Every run writes `test/report/index.html` (ignored by git), and a failing run prints its path.  Changed cases come first, each plate with three panels: the expected render, the new render, and a difference overlay.  In the overlay:

* grey is material in both renders,
* red is material and outlines only in the expected (golden) render,
* blue is material and outlines only in the new render,
* every changed outline is boxed, so small changes are easy to find.

Click a panel to enlarge it.  There, `1`, `2` and `3` switch between expected, new and difference, `B` blinks between expected and new, the mouse wheel zooms, dragging pans and `0` resets the zoom.  Use `-report <path>` to write the report somewhere else, or `-report ''` to skip it.

### Accepting changes

When a change in the output is intended, review the report, then accept the new renders:

```bash
go test ./test -update
git diff --stat test/testdata/golden
```

`-update` rewrites only the files that changed, removes golden files for layers or cases that no longer exist, and writes a report showing what the update changed.

### Adding a case

Add a JSON file to `test/testdata/cases`: the same body that the builder posts to the engine, plus an optional `"description"` shown in the report.  Then run `go test ./test -update` to create its golden files and check them in the report before committing.
