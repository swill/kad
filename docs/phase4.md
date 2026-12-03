# Phase 4: clipping library and geometry bugs

Phase 4 replaced `swill/go.clipper` with [`bolom009/go-clipper2`](https://github.com/bolom009/go-clipper2) and fixed the geometry bugs reported on GitHub and found while writing the golden tests.
Every bug that could be reproduced has a golden case in `test/testdata/cases`, so a regression shows up in the visual report (`make report`).

## Clipping library

`bolom009/go-clipper2` v1.3.0 is a pure Go port of Clipper2 (Boost licence). All clipping goes through `clip.go`, so the library can be replaced without touching the rest of the package.

Evaluation against the golden files:

- 37 of 40 cases came out identical.
- The other three differed only by degenerate output: zero-area slivers or single points left where shapes touch, which the old library produced in two cases and the new one in one. Clipping results smaller than 0.0001 mm² are now discarded, which made all three correct, and the plate in `custom_add_shapes` lost a 0.013 mm sliver that had widened it.
- A panic in the library becomes an error from `Draw` instead of crashing the caller.

Costs: the module requires Go 1.25, and the library is young (first release September 2025) with a single maintainer.

## Fixed

| Issue | Problem | Fix | Golden case |
|---|---|---|---|
| [#24](https://github.com/swill/kad/issues/24) | A key raised above the first row was dropped; a lone offset key above a column was cut off. | The bounds of the drawing were started from the first key's last corner only (its top-left), so its right and bottom edges were lost. They now start from its first point and grow with every point. | `bug_24_offset_key_above_row`, `bug_24_offset_key_over_column` |
| [#26](https://github.com/swill/kad/issues/26) | Rounded corners cut into the corner mount holes. | A corner hole that the fillet would cut is moved inward along the diagonal, midway between the rounded edge and the inner edge of the wall. Holes that fit are not moved; holes stay aligned on every layer. | `bug_26_holes_rounded_corners` |
| [#39](https://github.com/swill/kad/issues/39) | No stabilizer on 2.5u keys. | 2.5u uses the 11.9 mm offset of the 2u to 2.75u stabilizers. | `bug_39_stab_2_5u` |
| [#38](https://github.com/swill/kad/issues/38) | Cherry/Costar offsets off the `(size - 1) × 19.05 / 2` rule. | 4.5u 34.671 → 33.3375 mm, 6u 47.5 → 47.625 mm, 6.5u 52.38 → 52.3875 mm. | `stab_*_sizes`, `stab_vertical` |
| [#37](https://github.com/swill/kad/issues/37) | GH60 centre mount hole position. | `{-14.3, 0}` → `{-14.3, -0.3}`, per komar007's GH60 rev C drawings. | `poker_holes`, `poker_no_slots` |
| [#17](https://github.com/swill/kad/issues/17), [#2](https://github.com/swill/kad/issues/2) | KLE decals (`d:true`) were cut as keys. | Decals move the layout along but are not drawn. | `bug_17_kle_decals` |
| [#19](https://github.com/swill/kad/issues/19), PR [#31](https://github.com/swill/kad/pull/31) | Custom cut polygons were not applied. | Already fixed by the 2022 revert (`acd6b65`). PR #31 can be closed. | `custom_cut_shapes` |
| [#29](https://github.com/swill/kad/issues/29) | EPS files not created. | Fixed in phase 2: EPS and DXF are written in Go. | |
| | The reported plate area subtracted the whole of every cut, including cut-outs reaching past the edge (the USB cut-out always does). | The area is measured on the finished outline and holes; `TestReportedArea` checks it against every SVG. | every `result.json` |
| | Custom polygons with points but an empty `rel_to`, and no key referencing them with `_c`, were dropped. | Their points are taken relative to the plate centre, as the builder's placeholder suggests. | `custom_empty_rel_to` |
| | `_r` rotated a key's switch but not its stabilizer. | `_r` turns both; `_rs` is an extra rotation of the stabilizer only. | `keys_rotated` |
| | Vertical 6u keys shifted their off-centre stem sideways. | The shift is applied in the key's own frame, so it follows the key's rotation. | `stab_vertical` |
| | `grow_x` / `grow_y` were halved from the layout's settings but not as top-level fields. | Both mean the total growth of a cut-out, halved once per side whatever the source. | `grow_settings_map`, `grow_top_level` |
| | `r:0` was ignored, so a cluster stayed rotated (reported by email: users wrote `r:0.1` instead). `rx:0` / `ry:0` were ignored the same way. KLE writes `r:0` when a layout leaves a rotated cluster, so KLE data with a rotated cluster drew wrong. | `r`, `rx` and `ry` are applied whenever they are present, including 0, and a row that sets `rx` or `ry` starts a cluster. | `cluster_rotation_zero` |
| | Keys of a rotated cluster that turned above or left of the origin were cut off by the plate edge (users padded their first row with `x`/`y` to avoid it). The reported plate size included them but the outline did not. | The keys are drawn once to measure how far they reach past the origin, then drawn again moved down and right by that much, so every keycap keeps the padding. Layouts that don't reach past the origin are drawn exactly as before. | `cluster_rotation_overhang`, `cluster_rotation_zero`, `keys_rotated` |
| | v0.1.0: with `connected-stabs: false`, each separate Cherry housing lost the side notch on the side facing the switch, which the joining channel had covered. | A separate housing gets the notch mirrored onto its inner side, so it is symmetric. A key whose separate housing would touch the switch opening (2u to 2.75u with MX + Alps or Alps openings) keeps the joined opening. | `stab_separate`, `stab_separate_cherry`, `stab_separate_settings_map`, `stab_separate_fallback`; `TestSeparateStabHousingsAreSymmetric`, `TestSeparateStabFallsBackWhenTouchingSwitch` |
| [#26](https://github.com/swill/kad/issues/26) | v0.1.1: a corner hole was only moved when the rounded edge would cut the hole, so a hole could be left a few hundredths of a millimetre from the edge, with its screw head reaching past it. | A corner hole is moved when its screw's head, taken as twice the hole's diameter, would reach past the rounded edge. Only the hole nearest each corner is moved, so a second hole near a corner is never stacked on it. | `holes_screw_head_clearance`, `sandwich_60_8_holes`; `TestCornerHoleClearsScrewHead` |

Fixed in phase 2: `Draw` can be called more than once on the same `KAD`, and `line-color` / `line-weight` set in the layout's settings now apply.

## Not bugs

- [#12](https://github.com/swill/kad/issues/12) (rounding): no example was given. Coordinates are clipped as integers at 1/1000 mm, well inside cutting tolerance.
- Mount holes along the top and bottom only, with narrow side walls (`sandwich_holes_top_bottom`): on a closer look the corner holes sit inside the full-width top and bottom strips, about 1.5 mm from the inner cut-out.
- A row of decals above the keys still leaves its 1u of plate, because the plate starts at the layout's origin, as KLE positions keys.

Feature requests in the tracker: #3, #5, #6 (Agile switch), #15 (PCB-mount stabilizers), #20 / PR (Choc stabilizers), #22 (list of key centres), #9 / PR (non-square 1u), #13 / PR (hexagon shape), #16 / PR (cli tool).
