# Known bugs to fix in phase 4

Phase 4 replaces `swill/go.clipper` with a Clipper2 port (`bolom009/go-clipper2` to evaluate) and fixes the geometry bugs below.
Every bug that can be reproduced has a golden case in `test/testdata/cases`, which records today's (wrong) output.
A fix therefore shows up as a change in the visual report (`go test ./test`). Review it there, then accept it with `go test ./test -update`.

## Community reports (GitHub issues on swill/kad)

| Issue | Problem | Golden case | Notes |
|---|---|---|---|
| [#24](https://github.com/swill/kad/issues/24) | A key raised above the first row (`y:0.25` then `y:-0.75`) is dropped; a lone offset key above a column is cut off at the plate edge. | `bug_24_offset_key_above_row`, `bug_24_offset_key_over_column` | Reproduced. The plate outline is sized from the layout bounds, which start at the first key, so keys above or beyond it fall outside the outline and are clipped away. |
| [#26](https://github.com/swill/kad/issues/26) | With a large corner radius, mount holes are cut into by the rounded corners. | `bug_26_holes_rounded_corners` | Reproduced. Holes sit at half the edge width from both edges whatever the fillet. Possible fixes: move corner holes in along the diagonal, or add a hole-offset setting. |
| [#39](https://github.com/swill/kad/issues/39) | A 2.5u key gets no stabilizer. | `bug_39_stab_2_5u` | Reproduced. `GetCherryStabOffset` has no 2.5u entry. 2u to 2.75u all use 11.9 mm, so 2.5u most likely should too. |
| [#38](https://github.com/swill/kad/issues/38) | The 4.5u Cherry offset (34.671 mm) disagrees with the `(size - 1) × 19.05 / 2` rule, which gives 33.3375 mm; 6u is 47.5 vs 47.625 and 6.5u is 52.38 vs 52.3875. | `stab_cherry_costar_sizes`, `stab_cherry_sizes`, `stab_costar_sizes` | The reporter's table says 33.375 for 4.5u, but the formula gives 33.3375. ai03's builder uses the formula. Confirm against a real 4.5u spacebar before changing. |
| [#37](https://github.com/swill/kad/issues/37) | The GH60 centre mount hole should be at `{-14.3, -0.3}`, not `{-14.3, 0}`. | `poker_holes`, `poker_no_slots` | Per komar007's GH60 rev C drawings. One-line change in `GetPokerHoles`. |
| [#17](https://github.com/swill/kad/issues/17), [#2](https://github.com/swill/kad/issues/2) | KLE decals (`d:true`, used as labels) are cut as keys. | `bug_17_kle_decals` | Reproduced: `Key` does not read `d`. Skip decal keys in `DrawLayout`, but keep them in the layout position calculation. |
| [#12](https://github.com/swill/kad/issues/12) | Reported rounding errors from floating point. | none | No concrete example. Coordinates go through Clipper as integers at 1/1000 mm (`PRECISION`), which is well within cutting tolerance. Re-check once Clipper2 is in, which works in float64 with a set precision. |
| [#19](https://github.com/swill/kad/issues/19), PR [#31](https://github.com/swill/kad/pull/31) | Custom "cut" polygons were not applied. | `custom_cut_shapes` | Already fixed by the 2022 revert (`acd6b65`); the golden case shows cuts working. PR #31 can be closed. |
| [#29](https://github.com/swill/kad/issues/29) | EPS files not created. | none | Inkscape CLI problem; goes away in phase 2, which writes EPS and DXF natively. |

Feature requests in the tracker that are not bugs: #3, #5, #6 (Agile switch), #15 (PCB-mount stabilizers), #20 / PR (Choc stabilizers), #22 (list of key centres), #9 / PR (non-square 1u), #13 / PR (hexagon shape), #16 / PR (cli tool).

## Found while writing the golden tests

| Problem | Golden case | Notes |
|---|---|---|
| A custom polygon with points but an empty `rel_to`, and no key referencing it with `_c`, is silently dropped. The builder UI allows an empty `rel_to`. | `custom_empty_rel_to` | `ParsePoints` only emits paths for `rel_to` points. Defaulting an empty `rel_to` to `[0,0]` (the plate centre) seems to be the intent. |
| `_r` rotates a key's switch cut-out but not its stabilizer, so a rotated 2u key gets a merged, misaligned cut-out. | `keys_rotated` | Stabilizers only follow `_rs`. Probably `_r` should rotate both, with `_rs` as an extra stabilizer rotation. |
| With mount holes only on the top and bottom edges, the corner holes still sit at half the edge width from the sides, so they cut into the narrow left/right walls of the open and closed layers. | `sandwich_holes_top_bottom` (and `sandwich_holes_left_right` for the mirror case) | Holes should be placed inside the material that actually exists on that side. |
| The off-centre stem adjustment for 6u keys moves the switch along x even for a vertical 6u key, so a vertical 6u key's switch moves sideways out of its stabilizer line. | `stab_vertical` | `key.go`, the `key.Width == 6 || (vertical && key.Height == 6)` branch: the shift should be along y when vertical. |
| The reported area subtracts the full area of every cut, including cuts that extend past the plate edge (the USB cut-out always does), so the area is too low. | `result.json` of every sandwich case | Compute the area from the final polygons (outline area minus hole areas) after the difference step. |
| `grow_x` / `grow_y` are halved when given in the layout's first element (the settings map) but used as given when sent as top-level JSON fields, so the same value grows the MX cut-outs by different amounts. | `grow_settings_map` | `ParseLayout` halves them only in the settings-map branch. Pick one meaning and apply it in both places. |

## Fixed in phase 2

- `Draw` halved `Kerf`, appended to `SvgStyle` and re-parsed the layout in place, so drawing twice with one `KAD` gave wrong output. `Draw` now works on a copy of the settings (`TestDrawTwice`).
- `line-color` and `line-weight` given in the layout's settings map were ignored, because the SVG style was built before the layout was parsed. The style is now built when the files are written.
