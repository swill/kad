package kad

// The visual report: one self-contained HTML file that shows, for every case that changed,
// the expected and the new render of each plate side by side, plus an overlay of the two.

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type reportData struct {
	Generated     string
	Update        bool
	ExpLabel      string
	ActLabel      string
	Total         int
	Changed       int
	ChangedLayers int
	Cases         []reportCase
}

type reportCase struct {
	Name, Description, Input, Status string
	Issues                           []string
	Layers                           []reportLayer
}

type reportLayer struct {
	Layer, Status             string
	Issues                    []string
	Expected, Actual, Overlay template.HTML // empty when there is nothing to show
}

func writeReport(path string, results []*caseResult, updated bool) (string, error) {
	data := reportData{
		Generated: time.Now().Format("2006-01-02 15:04:05"),
		Update:    updated,
		ExpLabel:  "Expected (golden)",
		ActLabel:  "New render",
		Total:     len(results),
	}
	if updated {
		data.ExpLabel, data.ActLabel = "Before update", "After update"
	}
	sorted := append([]*caseResult(nil), results...)
	sort.SliceStable(sorted, func(i, j int) bool {
		ci, cj := sorted[i].Status != statusSame, sorted[j].Status != statusSame
		if ci != cj {
			return ci
		}
		return sorted[i].Name < sorted[j].Name
	})
	for _, r := range sorted {
		rc := reportCase{Name: r.Name, Description: r.Description, Input: r.Input, Status: r.Status, Issues: r.Issues}
		if r.Status != statusSame {
			data.Changed++
		}
		for _, l := range r.Layers {
			rl := reportLayer{Layer: l.Layer, Status: l.Status, Issues: l.Issues}
			if l.Status != statusSame {
				data.ChangedLayers++
			}
			fr := l.Frame.grow(math.Max(l.Frame.W(), l.Frame.H()) * 0.015)
			if l.Exp != nil {
				rl.Expected = panelSVG(l.Exp, fr)
			}
			if l.Act != nil && l.Status != statusSame {
				rl.Actual = panelSVG(l.Act, fr)
			}
			if l.Status == statusChanged {
				rl.Overlay = overlaySVG(l, fr)
			}
			rc.Layers = append(rc.Layers, rl)
		}
		data.Cases = append(data.Cases, rc)
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(abs)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := reportTmpl.Execute(f, data); err != nil {
		return "", err
	}
	return abs, f.Close()
}

func f3(v float64) string { return fmt.Sprintf("%.3f", v) }

func viewBox(fr box) string {
	return fmt.Sprintf("%s %s %s %s", f3(fr.MinX), f3(fr.MinY), f3(fr.W()), f3(fr.H()))
}

// pathData joins polygons into one path, so that filling it with the even-odd rule shows
// the plate's material.
func pathData(polys []poly, only []int) string {
	var b strings.Builder
	add := func(p poly) {
		for i, q := range p.Pts {
			if i == 0 {
				b.WriteString("M")
			} else {
				b.WriteString("L")
			}
			b.WriteString(f3(q.X) + " " + f3(q.Y))
		}
		b.WriteString("Z")
	}
	if only == nil {
		for _, p := range polys {
			add(p)
		}
	} else {
		for _, i := range only {
			add(polys[i])
		}
	}
	return b.String()
}

func panelSVG(d *drawing, fr box) template.HTML {
	return template.HTML(fmt.Sprintf(
		`<svg viewBox="%s" preserveAspectRatio="xMidYMid meet"><path class="mat" fill-rule="evenodd" d="%s"/></svg>`,
		viewBox(fr), pathData(d.Polys, nil)))
}

// overlaySVG draws the rasterized material difference with the outlines of both drawings
// on top: unchanged outlines thin and grey, outlines only in the expected drawing red,
// outlines only in the new drawing blue, each changed outline boxed so small changes stand out.
func overlaySVG(l *layerResult, fr box) template.HTML {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="%s" preserveAspectRatio="xMidYMid meet">`, viewBox(fr))
	if l.DiffPNG != nil {
		fmt.Fprintf(&b, `<image href="data:image/png;base64,%s" x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none"/>`,
			base64.StdEncoding.EncodeToString(l.DiffPNG), f3(l.Frame.MinX), f3(l.Frame.MinY), f3(l.Frame.W()), f3(l.Frame.H()))
	}
	matched := make([]int, 0, len(l.Act.Polys))
	unmatched := map[int]bool{}
	for _, i := range l.Diff.ActUnmatched {
		unmatched[i] = true
	}
	for i := range l.Act.Polys {
		if !unmatched[i] {
			matched = append(matched, i)
		}
	}
	if len(matched) > 0 {
		fmt.Fprintf(&b, `<path class="ol-same" d="%s"/>`, pathData(l.Act.Polys, matched))
	}
	if len(l.Diff.ExpUnmatched) > 0 {
		fmt.Fprintf(&b, `<path class="ol-removed" d="%s"/>`, pathData(l.Exp.Polys, l.Diff.ExpUnmatched))
	}
	if len(l.Diff.ActUnmatched) > 0 {
		fmt.Fprintf(&b, `<path class="ol-added" d="%s"/>`, pathData(l.Act.Polys, l.Diff.ActUnmatched))
	}
	// box every changed outline, unless nearly everything changed and boxes would only clutter
	pad := math.Max(fr.W(), fr.H()) * 0.012
	marks := func(polys []poly, idx []int, class string) {
		if len(idx) > 40 {
			return
		}
		for _, i := range idx {
			bb := polys[i].bounds().grow(pad)
			fmt.Fprintf(&b, `<rect class="%s" x="%s" y="%s" width="%s" height="%s"/>`, class, f3(bb.MinX), f3(bb.MinY), f3(bb.W()), f3(bb.H()))
		}
	}
	marks(l.Exp.Polys, l.Diff.ExpUnmatched, "mk-removed")
	marks(l.Act.Polys, l.Diff.ActUnmatched, "mk-added")
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

var reportTmpl = template.Must(template.New("report").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>KAD golden report</title>
<style>
:root {
  --ink: #1d2330; --muted: #5d6677; --line: #d9dde5; --paper: #f6f7f9; --card: #fff;
  --mat: #e4e9f2; --removed: #d62728; --added: #1f6fd1; --amber: #b7791f;
}
* { box-sizing: border-box; }
body { margin: 0; font: 14px/1.45 system-ui, -apple-system, "Segoe UI", sans-serif; color: var(--ink); background: var(--paper); }
header { position: sticky; top: 0; z-index: 5; background: var(--card); border-bottom: 1px solid var(--line); padding: 12px 24px; display: flex; flex-wrap: wrap; gap: 8px 28px; align-items: center; }
header h1 { font-size: 16px; margin: 0; }
.summary { color: var(--muted); }
.summary b { color: var(--ink); }
.legend { display: flex; gap: 14px; color: var(--muted); font-size: 13px; }
.legend i { display: inline-block; width: 12px; height: 12px; border-radius: 2px; vertical-align: -1px; margin-right: 5px; }
label.toggle { margin-left: auto; color: var(--muted); cursor: pointer; user-select: none; }
main { padding: 20px 24px 60px; max-width: 1800px; margin: 0 auto; }
nav.jump { margin: 0 0 18px; color: var(--muted); display: flex; flex-wrap: wrap; gap: 4px 12px; }
nav.jump a { color: var(--ink); }
.case { background: var(--card); border: 1px solid var(--line); border-radius: 8px; padding: 14px 18px; margin: 0 0 16px; }
.case h2 { font-size: 15px; margin: 0; display: flex; align-items: center; gap: 10px; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
.case > p { margin: 4px 0 0; color: var(--muted); }
body:not(.show-same) .case.same { display: none; }
.badge { font: 600 11px/1 system-ui, sans-serif; text-transform: uppercase; letter-spacing: .04em; padding: 4px 7px; border-radius: 4px; background: #e6ebe7; color: #3f6b4a; }
.badge.changed { background: #fbefd9; color: var(--amber); }
.badge.new { background: #e1ecfb; color: var(--added); }
.badge.missing, .badge.error { background: #fbe1e1; color: var(--removed); }
ul.issues { margin: 8px 0 0; padding-left: 18px; color: var(--ink); }
ul.issues li { margin: 1px 0; }
.layer { margin-top: 14px; }
.layer h3 { font-size: 13px; margin: 0 0 6px; display: flex; gap: 8px; align-items: center; font-weight: 600; }
.panels { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
.case.same .panels { grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); }
figure { margin: 0; border: 1px solid var(--line); border-radius: 6px; background: #fff; cursor: zoom-in; overflow: hidden; }
figure:hover { border-color: #9aa4b5; }
figure svg { display: block; width: 100%; height: auto; max-height: 420px; background: #fff; }
figcaption { font-size: 12px; color: var(--muted); padding: 4px 8px; border-top: 1px solid var(--line); background: var(--paper); }
figure.empty { cursor: default; display: grid; place-items: center; min-height: 120px; color: var(--muted); font-size: 12px; }
.mat { fill: var(--mat); stroke: var(--ink); stroke-width: 1px; vector-effect: non-scaling-stroke; }
.ol-same { fill: none; stroke: #8a93a3; stroke-width: .75px; vector-effect: non-scaling-stroke; }
.ol-removed { fill: none; stroke: var(--removed); stroke-width: 2px; vector-effect: non-scaling-stroke; }
.ol-added { fill: none; stroke: var(--added); stroke-width: 2px; stroke-dasharray: 5 3; vector-effect: non-scaling-stroke; }
.mk-removed, .mk-added { fill: none; stroke-width: 1.25px; vector-effect: non-scaling-stroke; stroke-dasharray: 2 3; }
.mk-removed { stroke: var(--removed); }
.mk-added { stroke: var(--added); }
details.input { margin-top: 12px; }
details.input summary { cursor: pointer; color: var(--muted); font-size: 12px; }
details.input pre { background: var(--paper); border: 1px solid var(--line); border-radius: 6px; padding: 10px; overflow: auto; max-height: 360px; font-size: 12px; }
dialog { width: 96vw; max-width: 96vw; height: 94vh; max-height: 94vh; border: 0; border-radius: 10px; padding: 0; }
dialog::backdrop { background: rgba(20, 24, 33, .6); }
.dlg { display: grid; grid-template-rows: auto 1fr; height: 100%; }
.dlg-bar { display: flex; gap: 8px; align-items: center; padding: 10px 14px; border-bottom: 1px solid var(--line); }
.dlg-bar .title { font-weight: 600; margin-right: 12px; font-family: ui-monospace, Menlo, monospace; }
.dlg-bar button { font: inherit; padding: 4px 10px; border: 1px solid var(--line); border-radius: 5px; background: #fff; cursor: pointer; }
.dlg-bar button[aria-pressed="true"] { background: var(--ink); color: #fff; border-color: var(--ink); }
.dlg-bar .hint { margin-left: auto; color: var(--muted); font-size: 12px; }
.dlg-view { position: relative; overflow: hidden; background: #fff; cursor: grab; touch-action: none; }
.dlg-view.dragging { cursor: grabbing; }
.dlg-view image { image-rendering: pixelated; }
.dlg-view svg { display: block; width: 100%; height: 100%; }
.dlg-view > div { position: absolute; inset: 12px; display: none; }
.dlg-view > div.on { display: block; }
.dlg-label { position: absolute; top: 8px; left: 12px; z-index: 1; font-size: 12px; background: rgba(255,255,255,.85); padding: 2px 6px; border-radius: 4px; color: var(--muted); display: none; }
.dlg-label.on { display: block; }
.empty-state { padding: 40px; text-align: center; color: var(--muted); }
</style>
</head>
<body>
<header>
  <h1>KAD golden report</h1>
  <div class="summary">{{if .Update}}Updated golden files: {{else}}{{end}}<b>{{.Changed}}</b> of {{.Total}} cases changed{{if .ChangedLayers}} ({{.ChangedLayers}} plates){{end}} · {{.Generated}}</div>
  <div class="legend">
    <span><i style="background:var(--mat);border:1px solid #b8c0cf"></i>material in both</span>
    <span><i style="background:var(--removed)"></i>only in {{.ExpLabel}}</span>
    <span><i style="background:var(--added)"></i>only in {{.ActLabel}}</span>
  </div>
  <label class="toggle"><input type="checkbox" id="show-same"{{if not .Changed}} checked{{end}}> show unchanged cases</label>
</header>
<main>
{{if .Changed}}<nav class="jump">Changed: {{range .Cases}}{{if ne .Status "same"}}<a href="#{{.Name}}">{{.Name}}</a>{{end}}{{end}}</nav>
{{else}}<p class="empty-state">Every render matches its golden files.</p>{{end}}
{{range .Cases}}
<section class="case {{.Status}}" id="{{.Name}}">
  <h2>{{.Name}} <span class="badge {{.Status}}">{{.Status}}</span></h2>
  {{if .Description}}<p>{{.Description}}</p>{{end}}
  {{if .Issues}}<ul class="issues">{{range .Issues}}<li>{{.}}</li>{{end}}</ul>{{end}}
  {{if eq .Status "same"}}
  <div class="panels">
    {{range .Layers}}<figure data-name="{{$.ExpLabel}}" data-layer="{{.Layer}}">{{.Expected}}<figcaption>{{.Layer}}</figcaption></figure>{{end}}
  </div>
  {{else}}
  {{range .Layers}}
  <div class="layer">
    <h3>{{.Layer}} <span class="badge {{.Status}}">{{.Status}}</span></h3>
    {{if .Issues}}<ul class="issues">{{range .Issues}}<li>{{.}}</li>{{end}}</ul>{{end}}
    {{if eq .Status "same"}}
    <div class="panels"><figure>{{.Expected}}<figcaption>unchanged</figcaption></figure></div>
    {{else}}
    <div class="panels" data-layer="{{.Layer}}">
      {{if .Expected}}<figure data-view="exp">{{.Expected}}<figcaption>{{$.ExpLabel}}</figcaption></figure>{{else}}<figure class="empty">no golden file</figure>{{end}}
      {{if .Actual}}<figure data-view="act">{{.Actual}}<figcaption>{{$.ActLabel}}</figcaption></figure>{{else}}<figure class="empty">not rendered</figure>{{end}}
      {{if .Overlay}}<figure data-view="diff">{{.Overlay}}<figcaption>Difference</figcaption></figure>{{else}}<figure class="empty">no overlay</figure>{{end}}
    </div>
    {{end}}
  </div>
  {{end}}
  {{end}}
  <details class="input"><summary>Input</summary><pre>{{.Input}}</pre></details>
</section>
{{end}}
</main>
<dialog id="zoom"><div class="dlg">
  <div class="dlg-bar">
    <span class="title" id="zoom-title"></span>
    <button data-mode="exp">1 · {{.ExpLabel}}</button>
    <button data-mode="act">2 · {{.ActLabel}}</button>
    <button data-mode="diff">3 · Difference</button>
    <button data-mode="blink">B · Blink</button>
    <span class="hint">scroll to zoom · drag to pan · 0 resets · Esc closes</span>
  </div>
  <div class="dlg-view" id="zoom-view"></div>
</div></dialog>
<script>
(() => {
  const body = document.body, toggle = document.getElementById('show-same');
  const sync = () => body.classList.toggle('show-same', toggle.checked);
  toggle.addEventListener('change', sync); sync();

  const dlg = document.getElementById('zoom'), view = document.getElementById('zoom-view');
  const title = document.getElementById('zoom-title'), buttons = dlg.querySelectorAll('[data-mode]');
  let views = {}, blink = null, mode = null;
  const labels = { exp: {{.ExpLabel}}, act: {{.ActLabel}}, diff: 'Difference' };

  function show(m) {
    clearInterval(blink); blink = null;
    if (m === 'blink') {
      if (!views.exp || !views.act) return;
      let cur = 'exp';
      const flip = () => { set(cur); cur = cur === 'exp' ? 'act' : 'exp'; };
      flip(); blink = setInterval(flip, 650);
    } else if (views[m]) set(m);
    else return;
    mode = m;
    buttons.forEach(b => b.setAttribute('aria-pressed', String(b.dataset.mode === m)));
  }
  function set(m) {
    for (const [k, el] of Object.entries(views)) el.classList.toggle('on', k === m);
    const lab = view.querySelector('.dlg-label');
    lab.textContent = labels[m] || ''; lab.classList.toggle('on', !!labels[m]);
  }
  function open(fig) {
    const panels = fig.closest('.panels');
    const caseName = fig.closest('.case').id;
    view.innerHTML = '<span class="dlg-label"></span>'; views = {};
    const figs = panels.dataset.layer ? panels.querySelectorAll('figure[data-view]') : [fig];
    figs.forEach(f => {
      const svg = f.querySelector('svg'); if (!svg) return;
      const k = f.dataset.view || 'exp';
      const wrap = document.createElement('div'); wrap.appendChild(svg.cloneNode(true));
      view.appendChild(wrap); views[k] = wrap;
    });
    const layer = panels.dataset.layer || fig.dataset.layer || '';
    title.textContent = caseName + (layer ? ' / ' + layer : '');
    buttons.forEach(b => b.hidden = b.dataset.mode === 'blink' ? !(views.exp && views.act) : !views[b.dataset.mode]);
    show(fig.dataset.view || 'exp');
    base = null; vb = null;
    const first = view.querySelector('svg');
    if (first) { const b = first.viewBox.baseVal; base = { x: b.x, y: b.y, w: b.width, h: b.height }; vb = { ...base }; }
    dlg.showModal();
  }
  document.querySelectorAll('figure').forEach(f => {
    if (!f.querySelector('svg')) return;
    f.addEventListener('click', () => open(f));
  });
  buttons.forEach(b => b.addEventListener('click', () => show(b.dataset.mode)));
  // zoom and pan: every view shares one viewBox, so switching or blinking keeps the zoom
  let base = null, vb = null, drag = null;
  const applyVB = () => view.querySelectorAll('svg').forEach(s => s.setAttribute('viewBox', [vb.x, vb.y, vb.w, vb.h].join(' ')));
  const visibleSVG = () => view.querySelector('div.on svg');
  function toSVG(svg, cx, cy) {
    const p = svg.createSVGPoint(); p.x = cx; p.y = cy;
    return p.matrixTransform(svg.getScreenCTM().inverse());
  }
  view.addEventListener('wheel', e => {
    const svg = visibleSVG(); if (!svg || !vb) return;
    e.preventDefault();
    const f = Math.exp(e.deltaY * 0.0015), p = toSVG(svg, e.clientX, e.clientY);
    const w = Math.min(base.w * 4, Math.max(base.w / 2000, vb.w * f)), k = w / vb.w;
    vb = { x: p.x - (p.x - vb.x) * k, y: p.y - (p.y - vb.y) * k, w: w, h: vb.h * k };
    applyVB();
  }, { passive: false });
  view.addEventListener('pointerdown', e => {
    const svg = visibleSVG(); if (!svg || !vb) return;
    drag = { x: e.clientX, y: e.clientY, vb: { ...vb }, scale: svg.getScreenCTM().a };
    view.setPointerCapture(e.pointerId); view.classList.add('dragging');
  });
  view.addEventListener('pointermove', e => {
    if (!drag) return;
    vb = { ...drag.vb, x: drag.vb.x - (e.clientX - drag.x) / drag.scale, y: drag.vb.y - (e.clientY - drag.y) / drag.scale };
    applyVB();
  });
  const endDrag = () => { drag = null; view.classList.remove('dragging'); };
  view.addEventListener('pointerup', endDrag); view.addEventListener('pointercancel', endDrag);
  view.addEventListener('dblclick', () => { if (base) { vb = { ...base }; applyVB(); } });
  dlg.addEventListener('close', () => { clearInterval(blink); blink = null; view.innerHTML = ''; });
  dlg.addEventListener('click', e => { if (e.target === dlg) dlg.close(); });
  document.addEventListener('keydown', e => {
    if (!dlg.open) return;
    if (e.key === '0' && base) { vb = { ...base }; applyVB(); return; }
    const m = { '1': 'exp', '2': 'act', '3': 'diff', 'b': 'blink', 'B': 'blink' }[e.key];
    if (m) show(m);
  });
})();
</script>
</body>
</html>
`))
