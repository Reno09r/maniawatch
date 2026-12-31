package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
)

// pt is a point of a line chart. Y = NaN is skipped.
type pt struct {
	Label, Tip string
	Y          float64
}

// lineSVG is one value on one scale. ref draws a dashed guide, NaN means none.
func lineSVG(l lang.Lang, name, unit string, pts []pt, W, height, ref float64, refName string) template.HTML {
	return lineSVGOn(l, name, unit, pts, W, height, ref, refName, pts)
}

// lineSVGOn is lineSVG on the scale that fits all the points of scale, so that several charts can be compared.
func lineSVGOn(l lang.Lang, name, unit string, pts []pt, W, height, ref float64, refName string, scale []pt) template.HTML {
	const padL, padR, padT, padB = 52.0, 16.0, 14.0, 26.0
	lo, hi, n := math.Inf(1), math.Inf(-1), 0
	for _, p := range pts {
		if !math.IsNaN(p.Y) {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	for _, p := range scale {
		if !math.IsNaN(p.Y) {
			lo, hi = math.Min(lo, p.Y), math.Max(hi, p.Y)
		}
	}
	step := niceStep((hi - lo) / 3)
	lo, hi = math.Floor(lo/step)*step, math.Ceil(hi/step)*step
	if hi == lo {
		hi += step
	}
	ph := height - padT - padB
	x := func(i int) float64 { return padL + 10 + float64(i)/float64(len(pts)-1)*(W-padL-padR-20) }
	y := func(v float64) float64 { return padT + (hi-v)/(hi-lo)*ph }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="chart" role="img" aria-label="%s">`, W, height, template.HTMLEscapeString(name))
	for v := lo; v <= hi+step/2; v += step {
		fmt.Fprintf(&b, `<line class="grid" x1="%g" x2="%g" y1="%.1f" y2="%.1f"/><text class="ax" x="%g" y="%.1f" text-anchor="end">%s%s</text>`,
			padL, W-padR, y(v), y(v), padL-8, y(v)+4, l.Num(v), unit)
	}
	if !math.IsNaN(ref) && ref > lo && ref < hi {
		fmt.Fprintf(&b, `<line class="ref" x1="%g" x2="%g" y1="%.1f" y2="%.1f"/><text class="ax" x="%g" y="%.1f" text-anchor="end">%s</text>`,
			padL, W-padR, y(ref), y(ref), W-padR, y(ref)-6, template.HTMLEscapeString(refName))
	}
	var line []string
	for i, p := range pts {
		if !math.IsNaN(p.Y) {
			line = append(line, fmt.Sprintf("%.1f,%.1f", x(i), y(p.Y)))
		}
	}
	fmt.Fprintf(&b, `<polyline class="line" points="%s"/>`, strings.Join(line, " "))
	fit := int(W / 80) // how many dates fit under the chart
	every := (len(pts) + fit - 1) / fit
	slot := (W - padL - padR) / float64(len(pts))
	for i, p := range pts {
		if (len(pts)-1-i)%every == 0 {
			fmt.Fprintf(&b, `<text class="ax" x="%.1f" y="%g" text-anchor="middle">%s</text>`, x(i), height-6, template.HTMLEscapeString(p.Label))
		}
		if math.IsNaN(p.Y) {
			continue
		}
		fmt.Fprintf(&b, `<g data-tip="%s"><rect class="hit" x="%.1f" y="0" width="%.1f" height="%g"/><circle class="dot" cx="%.1f" cy="%.1f" r="4.5"/></g>`,
			template.HTMLEscapeString(p.Tip), x(i)-slot/2, slot, height-padB, x(i), y(p.Y))
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// niceStep rounds the axis step to 1, 2 or 5 times a power of ten.
func niceStep(v float64) float64 {
	if v <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 5} {
		if v <= m*p {
			return m * p
		}
	}
	return 10 * p
}

func errText(l lang.Lang, e float64) string {
	if math.IsNaN(e) {
		return l.T("no press", "нажатия не было")
	}
	return ms(e) + l.T(" ms", " мс")
}

func hitTip(l lang.Lang, h analysis.HitRec) string {
	s := l.T("%s, column %d: %s, %s", "%s, колонка %d: %s, %s", analysis.FmtT(h.T), h.Col+1, analysis.JudgeNames[h.J], errText(l, h.Err))
	if h.Tail {
		s += l.T(" (tail)", " (хвост)")
	}
	if h.Cause != analysis.CNone {
		s += "; " + l.Of(analysis.CauseNames[h.Cause])
	}
	return s
}

// timelineSVG is four tracks on a common time axis: accuracy, density, the error of every
// press, and the map itself by column.
func timelineSVG(l lang.Lang, r *analysis.Result, on []OnsetView) template.HTML {
	if len(r.Segments) == 0 || len(r.Hits) == 0 {
		return ""
	}
	const W, padL, padR, title = 1000.0, 52.0, 12.0, 24.0
	const hAcc, hNPS, hErr, lane, gap = 90.0, 56.0, 120.0, 15.0, 14.0
	keys := r.Map.Keys
	yAcc := title
	yNPS := yAcc + hAcc + gap + title
	yErr := yNPS + hNPS + gap + title
	yMap := yErr + hErr + gap + title
	H := yMap + lane*float64(keys) + 24
	T0, T1 := r.Segments[0].A, r.Segments[len(r.Segments)-1].B
	x := func(t float64) float64 { return padL + (t-T0)/(T1-T0)*(W-padL-padR) }

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="chart" role="img" aria-label="%s">`, W, H, l.T("Accuracy, density, hit error and misses through the map", "Точность, плотность, ошибка нажатий и миссы по ходу карты"))
	head := func(y float64, s string) {
		fmt.Fprintf(&b, `<text class="cap" x="%g" y="%.1f">%s</text>`, padL, y-9, s)
	}
	tick := func(y float64, s string) {
		fmt.Fprintf(&b, `<line class="grid" x1="%g" x2="%g" y1="%.1f" y2="%.1f"/><text class="ax" x="%g" y="%.1f" text-anchor="end">%s</text>`, padL, W-padR, y, y, padL-8, y+4, s)
	}

	// accuracy
	lo, maxNPS := 95.0, 1.0
	for _, s := range r.Segments {
		if s.N > 0 {
			lo = math.Min(lo, s.Acc)
		}
		maxNPS = math.Max(maxNPS, s.NPS)
	}
	lo = math.Floor(lo/5) * 5
	ya := func(v float64) float64 { return yAcc + (100-v)/(100-lo)*hAcc }
	head(yAcc, l.T("Section accuracy", "Точность куска"))
	tick(ya(100), "100%")
	tick(ya(lo), fmt.Sprintf("%g%%", lo))
	var pts []string
	for _, s := range r.Segments {
		if s.N > 0 {
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", x((s.A+s.B)/2), ya(s.Acc)))
		}
	}
	fmt.Fprintf(&b, `<polyline class="line" points="%s"/>`, strings.Join(pts, " "))

	// density
	yn := func(v float64) float64 { return yNPS + (1-v/maxNPS)*hNPS }
	head(yNPS, l.T("Notes per second", "Нот в секунду"))
	tick(yNPS, l.Num(maxNPS))
	tick(yNPS+hNPS, "0")
	fmt.Fprintf(&b, `<path class="area" d="M%.1f %.1f`, x(T0), yNPS+hNPS)
	for _, s := range r.Segments {
		fmt.Fprintf(&b, `V%.1fH%.1f`, yn(s.NPS), x(s.B))
	}
	fmt.Fprintf(&b, `V%.1fZ"/>`, yNPS+hNPS)

	// hit error
	lim := r.Windows[analysis.J50]
	ye := func(e float64) float64 { return yErr + hErr/2 + math.Max(-lim, math.Min(lim, e))/lim*hErr/2 }
	head(yErr, l.T("Error of each press, ms: early above zero, late below", "Ошибка каждого нажатия, мс: выше нуля рано, ниже поздно"))
	tick(yErr, fmt.Sprintf("−%.0f", lim))
	tick(yErr+hErr/2, "0")
	tick(yErr+hErr, fmt.Sprintf("+%.0f", lim))
	for _, h := range r.Hits {
		if !h.Tail && !math.IsNaN(h.Err) {
			fmt.Fprintf(&b, `<circle class="j%d" cx="%.1f" cy="%.1f" r="1.9"/>`, h.J, x(h.T), ye(h.Err))
		}
	}
	pts = pts[:0]
	for _, s := range r.Segments {
		if !math.IsNaN(s.Mean) {
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", x((s.A+s.B)/2), ye(s.Mean)))
		}
	}
	fmt.Fprintf(&b, `<polyline class="line ink" points="%s"/>`, strings.Join(pts, " "))

	// the map by column: misses take the full track height, the rest is shorter
	head(yMap, l.T("Map by column, the note colour is the judgement", "Карта по колонкам, цвет ноты — оценка"))
	for k := 0; k < keys; k++ {
		y := yMap + float64(k)*lane
		fmt.Fprintf(&b, `<rect class="lane%s" x="%g" y="%.1f" width="%g" height="%g"/><text class="ax" x="%g" y="%.1f" text-anchor="end">%d</text>`,
			map[bool]string{true: " mid"}[keys%2 == 1 && k == keys/2], padL, y, W-padL-padR, lane-1, padL-8, y+11, k+1)
	}
	for pass := 0; pass < 2; pass++ { // misses on top of the rest
		for _, h := range r.Hits {
			miss := h.J == analysis.JMiss
			if miss != (pass == 1) {
				continue
			}
			y := yMap + float64(h.Col)*lane
			if h.End > 0 {
				fmt.Fprintf(&b, `<rect class="j%d ln" x="%.1f" y="%.1f" width="%.1f" height="%g"/>`, h.J, x(h.T), y+5, math.Max(1, x(h.End)-x(h.T)), lane-11)
			}
			if miss {
				fmt.Fprintf(&b, `<rect class="j5" x="%.1f" y="%.1f" width="3" height="%g"/>`, x(h.T)-1.5, y, lane-1)
			} else if !h.Tail {
				fmt.Fprintf(&b, `<rect class="j%d" x="%.1f" y="%.1f" width="2" height="%g"/>`, h.J, x(h.T)-1, y+3, lane-7)
			}
		}
	}
	for i := 0; i <= 6; i++ {
		t := T0 + (T1-T0)*float64(i)/6
		anchor := "middle"
		if i == 6 {
			anchor = "end"
		}
		fmt.Fprintf(&b, `<text class="ax" x="%.1f" y="%.1f" text-anchor="%s">%s</text>`, x(t), H-6, anchor, analysis.FmtT(t))
	}
	for i, o := range on { // starts of miss streaks, numbered as further down the page
		fmt.Fprintf(&b, `<line class="mark" x1="%.1f" x2="%.1f" y1="%g" y2="%.1f"/><text class="marked" x="%.1f" y="%.1f" text-anchor="middle">%d</text>`, x(o.A), x(o.A), title, yMap+lane*float64(keys), x(o.A), title-6, i+1)
	}
	for _, s := range r.Segments {
		tip := l.T("%s–%s: accuracy %s%%, %s notes/s, %s, error %s, spread %s ms", "%s–%s: точность %s%%, %s нот/с, %s, ошибка %s, разброс %s мс", analysis.FmtT(s.A), analysis.FmtT(s.B), l.Num(s.Acc), l.Num(s.NPS),
			l.Misses(s.Miss), errText(l, s.Mean), intn(s.SD))
		fmt.Fprintf(&b, `<rect class="hit band" x="%.1f" y="%g" width="%.1f" height="%.1f" data-tip="%s"/>`, x(s.A), title, x(s.B)-x(s.A), H-title-22, tip)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// Closeup is one of the hardest stretches of the map, enlarged.
type Closeup struct {
	A, B       float64
	Notes, Bad int
	Acc        float64
	SVG        template.HTML
}

// closeups finds up to three non-overlapping 4-second windows where the most accuracy was lost.
func closeups(l lang.Lang, r *analysis.Result) []Closeup {
	hs := r.Hits
	span := 4000 * r.Rate
	weight := [...]float64{305, 300, 200, 100, 50, 0}
	type win struct {
		i, j int
		loss float64
	}
	var wins []win
	j, loss := 0, 0.0
	for i := range hs {
		for j < len(hs) && hs[j].T < hs[i].T+span {
			loss += 305 - weight[hs[j].J]
			j++
		}
		wins = append(wins, win{i, j, loss})
		loss -= 305 - weight[hs[i].J]
	}
	sort.SliceStable(wins, func(a, b int) bool { return wins[a].loss > wins[b].loss })
	var picked []win
	for _, w := range wins {
		free := w.loss >= 305 // less than one miss is not worth showing
		for _, p := range picked {
			if math.Abs(hs[p.i].T-hs[w.i].T) < span {
				free = false
			}
		}
		if free {
			picked = append(picked, w)
		}
		if len(picked) == 3 {
			break
		}
	}
	sort.Slice(picked, func(a, b int) bool { return picked[a].i < picked[b].i })
	var out []Closeup
	for _, w := range picked {
		in := hs[w.i:w.j]
		g := analysis.Sum(in)
		a := hs[w.i].T
		out = append(out, Closeup{A: a, B: a + span, Notes: g.N, Bad: g.Miss, Acc: g.Acc, SVG: fieldSVG(l, in, a, span, r.Map.Keys)})
	}
	return out
}

// fieldSVG draws a stretch as in the game: time runs from bottom to top. mark is the moments to mark with a line.
func fieldSVG(l lang.Lang, hs []analysis.HitRec, a, span float64, keys int, mark ...float64) template.HTML {
	const lw, H, pad = 34.0, 400.0, 10.0
	W := lw*float64(keys) + 34
	y := func(t float64) float64 { return H - pad - (t-a)/span*(H-2*pad) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="field" role="img" aria-label="%s">`, W, H+20, l.T("Notes from %s by column", "Ноты с %s по колонкам", analysis.FmtT(a)))
	for k := 0; k < keys; k++ {
		x := 34 + float64(k)*lw
		fmt.Fprintf(&b, `<rect class="lane%s" x="%.1f" y="0" width="%g" height="%g"/><text class="ax" x="%.1f" y="%g" text-anchor="middle">%d</text>`,
			map[bool]string{true: " mid"}[keys%2 == 1 && k == keys/2], x, lw-2, H, x+lw/2-1, H+15, k+1)
	}
	for i := 0; i <= 4; i++ {
		t := a + span*float64(i)/4
		fmt.Fprintf(&b, `<text class="ax" x="28" y="%.1f" text-anchor="end">%s</text>`, y(t)+4, analysis.FmtT(t))
	}
	for _, t := range mark {
		fmt.Fprintf(&b, `<line class="mark" x1="34" x2="%g" y1="%.1f" y2="%.1f"/>`, W, y(t)+12, y(t)+12)
	}
	for _, h := range hs {
		if h.End > 0 {
			top := math.Max(0, y(h.End))
			fmt.Fprintf(&b, `<rect class="j%d ln" x="%.1f" y="%.1f" width="%g" height="%.1f"/>`, h.J, 34+float64(h.Col)*lw+8, top, lw-18, y(h.T)-top)
		}
	}
	for _, h := range hs {
		x, yy := 34+float64(h.Col)*lw, y(h.T)
		fmt.Fprintf(&b, `<g data-tip="%s">`, hitTip(l, h))
		if h.J == analysis.JMiss {
			fmt.Fprintf(&b, `<rect class="hit" x="%.1f" y="%.1f" width="%g" height="14"/><path class="cross" d="M%.1f %.1fl10 10m0 -10l-10 10"/>`, x, yy-7, lw-2, x+lw/2-6, yy-5)
		} else if h.Tail {
			fmt.Fprintf(&b, `<rect class="j%d" x="%.1f" y="%.1f" width="%g" height="4" rx="2"/>`, h.J, x+6, yy-2, lw-14)
		} else {
			fmt.Fprintf(&b, `<rect class="j%d" x="%.1f" y="%.1f" width="%g" height="8" rx="3"/>`, h.J, x+3, yy-4, lw-8)
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// errHistSVG is the distribution of the hit error.
func errHistSVG(l lang.Lang, r *analysis.Result) template.HTML {
	if len(r.ErrHist) == 0 {
		return ""
	}
	const W, H, pad, base = 520.0, 190.0, 10.0, 164.0
	mx := 1
	for _, e := range r.ErrHist {
		mx = max(mx, e.N)
	}
	bw := (W - 2*pad) / float64(len(r.ErrHist))
	x := func(e float64) float64 { return pad + (e-r.ErrHist[0].E)/8*bw }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="chart small" role="img" aria-label="%s">`, W, H, l.T("Distribution of the hit error", "Распределение ошибки нажатий"))
	mw := r.Windows[analysis.JMax]
	fmt.Fprintf(&b, `<rect class="zone" x="%.1f" y="18" width="%.1f" height="%g"/><text class="ax" x="%.1f" y="12" text-anchor="middle">%s</text>`, x(-mw), x(mw)-x(-mw), base-18, x(0), l.T("MAX window", "окно MAX"))
	for _, e := range r.ErrHist {
		h := float64(e.N) / float64(mx) * (base - 24)
		fmt.Fprintf(&b, `<g data-tip="%s"><rect class="hit" x="%.1f" y="18" width="%.1f" height="%g"/><rect class="bar" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2"/></g>`,
			l.T("%+g…%+g ms: %s", "%+g…%+g мс: %s", e.E, e.E+8, l.Count(e.N, "press", "presses", "нажатие", "нажатия", "нажатий")), x(e.E), bw, base-18, x(e.E)+1, base-h, bw-2, h)
	}
	fmt.Fprintf(&b, `<line class="axis" x1="%g" x2="%g" y1="%g" y2="%g"/>`, pad, W-pad, base, base)
	for _, t := range []struct {
		v    float64
		s, a string
	}{{-160, l.T("−160 early", "−160 рано"), "start"}, {-80, "−80", "middle"}, {0, "0", "middle"}, {80, "+80", "middle"}, {160, l.T("late +160", "поздно +160"), "end"}} {
		fmt.Fprintf(&b, `<text class="ax" x="%.1f" y="%g" text-anchor="%s">%s</text>`, x(t.v), H-8, t.a, t.s)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// trendSVG is accuracy and UR by session as separate charts, oldest on the left.
func trendSVG(l lang.Lang, ss []Session) (acc, ur template.HTML) {
	var a, u []pt
	for i := min(len(ss), 30) - 1; i >= 0; i-- {
		s := ss[i]
		if s.Analyzed == 0 {
			continue
		}
		tip := l.T("%s: accuracy %s%%, UR %s, %s", "%s: точность %s%%, UR %s, %s", l.Date(s.Start), l.Num(s.Acc), intn(s.UR),
			l.Count(s.Analyzed, "score", "scores", "скор", "скора", "скоров"))
		a, u = append(a, pt{l.Short(s.Start), tip, s.Acc}), append(u, pt{l.Short(s.Start), tip, s.UR})
	}
	return lineSVG(l, l.T("Accuracy by session", "Точность по сессиям"), "%", a, 720, 210, math.NaN(), ""), lineSVG(l, l.T("UR by session", "UR по сессиям"), "", u, 720, 170, math.NaN(), "")
}

// curveSVG is accuracy by map density.
func curveSVG(l lang.Lang, c []CurvePt) template.HTML {
	var p []pt
	for _, x := range c {
		p = append(p, pt{fmt.Sprintf("%d–%d", x.NPS, x.NPS+1), l.T("%d–%d notes/s: accuracy %s%%, misses %s%%, notes %d", "%d–%d нот/с: точность %s%%, миссов %s%%, нот %d", x.NPS, x.NPS+1, l.Num(x.Acc), l.Num(x.MissRate*100), x.N), x.Acc})
	}
	return lineSVG(l, l.T("Accuracy by density", "Точность в зависимости от плотности"), "%", p, 720, 330, 90, l.T("90%% mark", "ориентир 90%%"))
}

// attemptsSVG is accuracy by attempt on one map, oldest on the left.
func attemptsSVG(l lang.Lang, a Attempts) template.HTML {
	var p []pt
	for i := min(a.N, 30) - 1; i >= 0; i-- {
		s := a.All[i]
		p = append(p, pt{l.Short(s.Played), l.T("%s: %s%%, misses %d, UR %s", "%s: %s%%, миссов %d, UR %s", l.Date(s.Played), l.Num(s.Acc), s.Miss, intn(s.UR)), s.Acc})
	}
	return lineSVG(l, l.T("Accuracy by attempt", "Точность по попыткам"), "%", p, 560, 210, math.NaN(), "")
}
