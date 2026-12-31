package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

// TopPP is the best result on a map and its part in the profile total.
type TopPP struct {
	store.Score
	Weight, Part float64
}

// topPP is the best score on every ranked map, summed with osu! weights: each next one counts for 95% of the previous.
func topPP(scores []store.Score) (top []TopPP, total float64) {
	best := map[string]store.Score{}
	for _, sc := range scores {
		if countsPP(sc) && sc.PP > best[sc.BeatmapMD5].PP {
			best[sc.BeatmapMD5] = sc
		}
	}
	for _, sc := range best {
		top = append(top, TopPP{Score: sc})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].PP != top[j].PP {
			return top[i].PP > top[j].PP
		}
		return top[i].ID < top[j].ID
	})
	w := 1.0
	for i := range top {
		top[i].Weight, top[i].Part = w*100, w*top[i].PP
		total += top[i].Part
		w *= 0.95
	}
	return top, total
}

// StarBand is how maps of one difficulty go.
type StarBand struct {
	From, To     float64
	N            int
	Acc, Best    float64
	Miss, BestPP float64 // misses in percent
}

// byStars is scores in bands of half a star.
func byStars(scores []store.Score, keys int) []StarBand {
	by := map[int]*StarBand{}
	for _, sc := range scores {
		if sc.Status != "ok" || sc.Keys != keys || math.IsNaN(sc.Stars) || sc.Notes == 0 {
			continue
		}
		k := int(sc.Stars * 2)
		if by[k] == nil {
			by[k] = &StarBand{From: float64(k) / 2, To: float64(k+1) / 2}
		}
		b := by[k]
		b.N++
		b.Acc += sc.Acc
		b.Miss += 100 * float64(sc.Miss) / float64(sc.Notes)
		b.Best, b.BestPP = math.Max(b.Best, sc.Acc), math.Max(b.BestPP, sc.PP)
	}
	var out []StarBand
	for _, b := range by {
		b.Acc /= float64(b.N)
		b.Miss /= float64(b.N)
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out
}

// Move is a move between columns, for the list of the hardest.
type Move struct {
	From, To int
	analysis.Group
}

func worstMoves(m [][]analysis.Group) []Move {
	var out []Move
	for f, row := range m {
		for t, g := range row {
			if !math.IsNaN(g.Acc) {
				out = append(out, Move{f + 1, t + 1, g})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Acc < out[j].Acc })
	return out[:min(3, len(out))]
}

// speedLimit is the speed up to which a pattern stays at 90% or higher, going from slow to fast.
func speedLimit(l lang.Lang, r analysis.SpeedRow) string {
	if i, _ := speedEdge(r); i >= 0 {
		return speedName(l, i)
	}
	return l.T("none", "нет")
}

// speedEdge is the fastest cell that still holds 90%, going from slow to fast, and the first one that does not. -1 is none.
func speedEdge(r analysis.SpeedRow) (holds, fails int) {
	holds = -1
	for i := len(r.Cells) - 1; i >= 0; i-- {
		if a := r.Cells[i].Acc; a < 90 {
			return holds, i
		} else if !math.IsNaN(a) {
			holds = i
		}
	}
	return holds, -1
}

func speedName(l lang.Lang, i int) string {
	a, b := analysis.SpeedBins[i], analysis.SpeedBins[i+1]
	if a == 0 {
		return l.T("up to %.0f ms", "до %.0f мс", b)
	}
	return l.T("%.0f–%.0f ms", "%.0f–%.0f мс", a, b)
}

// speedBPM is the same gap in BPM, taking the notes as quarters of a beat.
func speedBPM(l lang.Lang, i int) string {
	a, b := analysis.SpeedBins[i], analysis.SpeedBins[i+1]
	if a == 0 {
		return l.T("from %.0f BPM", "от %.0f BPM", 15000/b)
	}
	return fmt.Sprintf("%.0f–%.0f BPM", 15000/b, 15000/a)
}

func lnName(l lang.Lang, r analysis.LNRow) string {
	switch {
	case r.From == 0:
		return l.T("under %.0f ms", "короче %.0f мс", r.To)
	case math.IsInf(r.To, 1):
		return l.T("%.0f ms and up", "от %.0f мс", r.From)
	}
	return l.T("%.0f–%.0f ms", "%.0f–%.0f мс", r.From, r.To)
}

// Compare is this score against the previous attempt on the same map.
type Compare struct {
	Old         store.Score
	Acc, PP     float64
	Miss        int
	Gain, Drop  analysis.Segment // the sections with the biggest gain and the biggest loss
	GainD, Lost float64
	SVG         template.HTML
}

func compare(l lang.Lang, cur, old *analysis.Result, oldScore store.Score) *Compare {
	if len(cur.Segments) == 0 || len(cur.Segments) != len(old.Segments) || cur.Rate != old.Rate {
		return nil
	}
	c := &Compare{Old: oldScore, Acc: cur.All.Acc - old.All.Acc, PP: cur.PP - old.PP, Miss: cur.All.Miss - old.All.Miss}
	d := make([]float64, len(cur.Segments))
	mx := 1.0
	for i, s := range cur.Segments {
		if s.N == 0 || old.Segments[i].N == 0 {
			continue
		}
		d[i] = s.Acc - old.Segments[i].Acc
		mx = math.Max(mx, math.Abs(d[i]))
		if d[i] > c.GainD {
			c.Gain, c.GainD = s, d[i]
		}
		if d[i] < c.Lost {
			c.Drop, c.Lost = s, d[i]
		}
	}
	const W, H, pad = 1000.0, 190.0, 52.0
	mid := (H - 24) / 2
	bw := (W - pad) / float64(len(d))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="chart" role="img" aria-label="%s">`, W, H, l.T("Difference in accuracy from the previous attempt by map section", "Разница точности с прошлой попыткой по кускам карты"))
	for i, v := range d {
		s, h := cur.Segments[i], math.Abs(v)/mx*(mid-10)
		y, cl := mid-h, "gain"
		if v < 0 {
			y, cl = mid, "drop"
		}
		tip := l.T("%s–%s: %s%% against %s%%, misses %d against %d", "%s–%s: %s%% против %s%%, миссов %d против %d", analysis.FmtT(s.A), analysis.FmtT(s.B), l.Num(s.Acc), l.Num(old.Segments[i].Acc), s.Miss, old.Segments[i].Miss)
		fmt.Fprintf(&b, `<g data-tip="%s"><rect class="hit" x="%.1f" y="0" width="%.1f" height="%g"/><rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f"/></g>`,
			tip, pad+float64(i)*bw, bw, H-24, cl, pad+float64(i)*bw+2, y, bw-4, h)
		if every := (len(d) + 7) / 8; i%every == 0 {
			fmt.Fprintf(&b, `<text class="ax" x="%.1f" y="%g">%s</text>`, pad+float64(i)*bw+2, H-6, analysis.FmtT(s.A))
		}
	}
	fmt.Fprintf(&b, `<line class="axis" x1="%g" x2="%g" y1="%g" y2="%g"/><text class="ax" x="%g" y="16" text-anchor="end">+%s</text><text class="ax" x="%g" y="%g" text-anchor="end">−%s</text></svg>`,
		pad, W, mid, mid, pad-8, l.Num(mx), pad-8, 2*mid-4, l.Num(mx))
	c.SVG = template.HTML(b.String())
	return c
}

// ppText is PP as a whole number, as on the osu! site.
func ppText(x float64) string {
	if math.IsNaN(x) {
		return "—"
	}
	return fmt.Sprintf("%.0f", x)
}

// starText is stars with two decimals, as in the game.
func starText(l lang.Lang, x float64) string { return l.Fixed(math.Floor(x*100)/100, 2) }

// heat is how strong a cell's colour is: the further accuracy is below average, the brighter, in percent.
func heat(acc, avg float64) int {
	if math.IsNaN(acc) {
		return 0
	}
	return int(math.Max(0, math.Min(50, (avg-acc)*6)))
}
