package web

import (
	"fmt"
	"html/template"
	"math"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
)

// grade is the letter for an accuracy, with the lazer thresholds. An empty string if there is no accuracy.
func grade(acc float64) string {
	switch {
	case math.IsNaN(acc):
		return ""
	case acc >= 100:
		return "SS"
	case acc >= 95:
		return "S"
	case acc >= 90:
		return "A"
	case acc >= 80:
		return "B"
	case acc >= 70:
		return "C"
	}
	return "D"
}

// notePaths is notes and misses as separate outlines, so that a cover of a thousand notes weighs a couple of kilobytes.
type notePaths struct{ notes, lns, misses strings.Builder }

const ink = "#141414" // ink on coloured areas, the same in both themes

// coverSVG is a score's cover for the list: the whole map from left to right, misses in white.
func coverSVG(r *analysis.Result) string {
	const W, H = 220.0, 56.0
	if len(r.Hits) == 0 {
		return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g"/>`, W, H)
	}
	t0, t1 := r.Hits[0].T, r.Hits[len(r.Hits)-1].T
	lane := H / float64(r.Map.Keys)
	x := func(t float64) float64 { return (t - t0) / math.Max(1, t1-t0) * W }
	var p notePaths
	for _, h := range r.Hits {
		y := float64(h.Col) * lane
		if h.End > 0 {
			fmt.Fprintf(&p.lns, "M%.1f %.1fH%.1f", x(h.T), y+lane/2, x(h.End))
		}
		if h.J == analysis.JMiss {
			fmt.Fprintf(&p.misses, "M%.1f %.1fv%.1f", x(h.T), y, lane)
		} else if !h.Tail {
			fmt.Fprintf(&p.notes, "M%.1f %.1fv%.1f", x(h.T), y+1, lane-2)
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g" preserveAspectRatio="none" fill="none"><path stroke="%s" stroke-opacity=".4" stroke-width="2" d="%s"/><path stroke="%s" stroke-width="1" d="%s"/><path stroke="#fff" stroke-width="2.6" d="%s"/></svg>`,
		W, H, ink, p.lns.String(), ink, p.notes.String(), p.misses.String())
}

// sheetSVG is the whole map as a sheet, as in chart viewers: strips from left to right, time in each runs from bottom to top.
func sheetSVG(l lang.Lang, r *analysis.Result) template.HTML {
	if len(r.Hits) == 0 {
		return ""
	}
	const W, H, gap, foot = 760.0, 640.0, 16.0, 22.0
	keys := float64(r.Map.Keys)
	t0, t1 := r.Hits[0].T, r.Hits[len(r.Hits)-1].T
	n := math.Max(6, math.Min(12, math.Ceil((t1-t0)/9000)))
	span := (t1 - t0 + 1) / n
	sw := (W - gap*(n-1)) / n
	lw := sw / keys
	pos := func(t float64) (strip int, y float64) {
		s := math.Min(n-1, math.Floor((t-t0)/span))
		return int(s), (H - foot) * (1 - (t-t0-s*span)/span)
	}
	var b strings.Builder
	var p notePaths
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="sheet" role="img" aria-label="%s">`, W, H, l.T("The whole map: %d notes, %d missed", "Вся карта: %d нот, миссов %d", r.Map.Notes, r.All.Miss))
	for i := 0.0; i < n; i++ {
		x := i * (sw + gap)
		fmt.Fprintf(&b, `<rect x="%.1f" y="0" width="%.1f" height="%g" fill="%s" fill-opacity=".09"/><text x="%.1f" y="%g">%s</text>`, x, sw, H-foot, ink, x, H-4, analysis.FmtT(t0+i*span))
	}
	for _, h := range r.Hits {
		s, y := pos(h.T)
		x := float64(s)*(sw+gap) + float64(h.Col)*lw
		if h.End > 0 {
			for e, yy := s, y; ; e, yy = e+1, H-foot { // a hold note may continue into the next strip
				es, ey := pos(math.Min(h.End, t1))
				if e < es {
					ey = 0
				}
				fmt.Fprintf(&p.lns, "M%.1f %.1fV%.1f", float64(e)*(sw+gap)+(float64(h.Col)+.5)*lw, yy, ey)
				if e >= es {
					break
				}
			}
		}
		if h.J == analysis.JMiss {
			fmt.Fprintf(&p.misses, "M%.1f %.1fh%.1f", x, y, lw)
		} else if !h.Tail {
			fmt.Fprintf(&p.notes, "M%.1f %.1fh%.1f", x+.6, y, lw-1.2)
		}
	}
	fmt.Fprintf(&b, `<g fill="none"><path stroke="%s" stroke-opacity=".38" stroke-width="%.1f" d="%s"/><path stroke="%s" stroke-width="2.6" d="%s"/><path stroke="#fff" stroke-width="5.5" d="%s"/></g></svg>`,
		ink, lw*.5, p.lns.String(), ink, p.notes.String(), p.misses.String())
	return template.HTML(b.String())
}

// sleeveSVG is the cover of an unplayed map: its density by section, mirrored from the middle.
func sleeveSVG(l lang.Lang, m analysis.MapProfile) template.HTML {
	const W, H = 240.0, 150.0
	if len(m.Segs) == 0 || m.Peak == 0 {
		return ""
	}
	bw := W / float64(len(m.Segs))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" preserveAspectRatio="none" role="img" aria-label="%s"><path fill="currentColor" d="`, W, H, l.T("Density through the map, peaking at %s notes per second", "Плотность по ходу карты, в пике %s нот в секунду", l.Num(m.Peak)))
	for i, s := range m.Segs {
		h := math.Max(3, s.NPS/m.Peak*(H-20))
		fmt.Fprintf(&b, "M%.1f %.1fh%.1fv%.1fh-%.1fz", float64(i)*bw+1.5, (H-h)/2, bw-3, h, bw-3)
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String())
}
