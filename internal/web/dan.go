package web

import (
	"fmt"
	"html/template"
	"math"
	"math/rand"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

// 7K dan estimate. The idea comes from Mania Tracker (a level for the map, credit for the pass by accuracy, separate
// estimates for skills), the calculation is our own. The ladder is the stars of the songs in Jinjin's dan courses, by the same lazer formula.

var danNames = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "Gamma", "Azimuth", "Zenith", "Stellium"}

type danSkill struct {
	Name  lang.Text
	Bar   float64 // the accuracy at which a course counts as passed
	Stars []float64
}

// The first and last rows are whole courses, the others one song per skill. No number was found for the speed
// song of 5th dan, 4.87 is halfway between its neighbours.
var danLadder = []danSkill{
	{lang.Text{EN: "Overall", RU: "Общая"}, 96, []float64{4.02, 4.41, 4.73, 5.32, 5.31, 5.67, 5.98, 6.43, 6.97, 7.36, 7.56, 8.19, 8.74, 9.38, 9.78}},
	{lang.Text{EN: "Jacks", RU: "Джеки"}, 96, []float64{3.86, 3.74, 4.34, 4.79, 5.00, 5.21, 5.78, 6.19, 5.71, 6.39, 7.04, 7.82, 7.96, 9.24, 9.27}},
	{lang.Text{EN: "Tech", RU: "Техника"}, 96, []float64{3.31, 4.06, 3.93, 5.17, 5.11, 5.53, 5.54, 5.45, 6.23, 6.19, 6.23, 7.25, 7.65, 8.22, 9.64}},
	{lang.Text{EN: "Speed", RU: "Скорость"}, 96, []float64{3.41, 4.31, 4.77, 5.04, 4.75, 4.87, 4.98, 5.47, 6.41, 6.36, 6.57, 7.30, 8.09, 7.90, 8.74}},
	{lang.Text{EN: "Stamina", RU: "Выносливость"}, 96, []float64{3.91, 3.94, 4.47, 5.18, 5.22, 5.43, 5.79, 6.40, 6.94, 7.36, 7.53, 8.00, 8.38, 8.80, 9.73}},
	{lang.Text{EN: "Hold notes", RU: "Лонг-ноты"}, 95, []float64{2.83, 2.90, 3.90, 4.47, 4.90, 5.24, 6.19, 6.82, 7.30, 8.24, 8.42, 9.23, 9.95, 10.46, 12.07}},
}

func init() {
	for i := range danLadder {
		danLadder[i].Stars = rising(danLadder[i].Stars)
	}
}

// rising averages neighbours that are out of order: one song per dan is noisy, and a ladder must rise.
func rising(x []float64) []float64 {
	type block struct {
		sum float64
		n   int
	}
	var b []block
	for _, v := range x {
		b = append(b, block{v, 1})
		for k := len(b) - 1; k > 0 && b[k-1].sum/float64(b[k-1].n) >= b[k].sum/float64(b[k].n); k-- {
			b[k-1] = block{b[k-1].sum + b[k].sum, b[k-1].n + b[k].n}
			b = b[:k]
		}
	}
	var out []float64
	for _, k := range b {
		for i := 0; i < k.n; i++ {
			out = append(out, k.sum/float64(k.n))
		}
	}
	return out
}

// danAt is the highest dan whose stars the level reaches; −1 is below 0th.
func danAt(ladder []float64, level float64) int {
	d := -1
	for i, s := range ladder {
		if level >= s {
			d = i
		}
	}
	return d
}

// danName is the dan with its ordinal ending: 1st, 2nd; the Russian ending depends on the sentence.
func danName(l lang.Lang, d int, ru string) string {
	switch {
	case d > 10:
		return danNames[d]
	case bool(l):
		return danNames[d] + ru
	case d >= 1 && d <= 3:
		return danNames[d] + []string{"st", "nd", "rd"}[d-1]
	}
	return danNames[d] + "th"
}

func danText(l lang.Lang, d int) string {
	if d < 0 {
		return l.T("below 0th", "ниже 0-го")
	}
	return danName(l, d, "-й")
}

// DanRow is the estimate of one skill.
type DanRow struct {
	danSkill
	N       int     // maps with credit
	Level   float64 // average credit of the best passes, ★
	SE      float64
	Dan     int
	Lo, Hi  int // with the margin of error
	Next    float64
	Hard    float64 // the hardest map passed, at any accuracy
	HardAcc float64
	Differs int // −1: weaker than the other skills beyond chance, 1: stronger
}

func (d DanRow) Ready() bool { return d.N >= danMinMaps }

func (d DanRow) Text(l lang.Lang) string {
	if d.Lo != d.Hi {
		return l.T("from ", "от ") + danText(l, d.Lo) + l.T(" to ", " до ") + danText(l, d.Hi)
	}
	return danText(l, d.Dan)
}

type Dan struct {
	Rows []DanRow
	SVG  template.HTML
}

const danMinMaps = 5 // this many best passes are averaged; with fewer the skill is not rated

type danPoint struct {
	stars, acc float64
	ln         bool
	skill      [4]bool
}

// danPoints is the best attempt on each map played and the skills that are more pronounced in it than
// in 70% of library maps of the same difficulty.
func danPoints(scores []store.Score, lib []store.Map) []danPoint {
	by := map[string]store.Map{}
	var rice []store.Map
	isLN := func(m store.Map) bool {
		return float64(m.Profile.LNs) >= analysis.LNShare*float64(m.Notes)
	}
	for _, m := range lib {
		by[m.MD5] = m
		if m.Notes >= 100 && !isLN(m) {
			rice = append(rice, m)
		}
	}
	best := map[string]store.Score{}
	for _, sc := range scores {
		m, ok := by[sc.BeatmapMD5]
		if !ok || sc.Status != "ok" || sc.Keys != 7 || sc.NoPP || m.Notes < 100 || math.IsNaN(sc.Course) || math.IsNaN(sc.Stars) {
			continue
		}
		k := sc.BeatmapMD5 + fmt.Sprintf(" %.2f", sc.Stars) // DT is a different difficulty
		if b, ok := best[k]; !ok || sc.Course > b.Course {
			best[k] = sc
		}
	}
	var out []danPoint
	for _, sc := range best {
		m := by[sc.BeatmapMD5]
		p := danPoint{stars: sc.Stars, acc: sc.Course, ln: isLN(m)}
		if !p.ln {
			near := append([]store.Map(nil), rice...)
			sort.Slice(near, func(i, j int) bool {
				return math.Abs(near[i].Profile.Stars-m.Profile.Stars) < math.Abs(near[j].Profile.Stars-m.Profile.Stars)
			})
			near = near[:min(80, len(near))]
			for k := range p.skill {
				below := 0
				for _, o := range near {
					if o.Profile.Skill[k] < m.Profile.Skill[k] {
						below++
					}
				}
				p.skill[k] = len(near) >= 20 && 10*below >= 7*len(near)
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].stars < out[j].stars || out[i].stars == out[j].stars && out[i].acc < out[j].acc
	})
	return out
}

// danCredits is the credit for a pass in dans by its distance from the course pass mark, the 7K table of Mania Tracker.
// Below −5 points a pass gets no credit.
var danCredits = [][2]float64{{-5, -1.5}, {-4, -1.25}, {-2, -0.76}, {-1, -0.51}, {-0.5, -0.25}, {0, 0}, {1, 0.1}, {1.5, 0.15}, {2, 0.37}, {2.7, 0.95}, {3, 1.1}, {3.5, 1.37}, {4, 1.5}}

// credit is how many stars a pass is worth; one dan is the average step of this skill's ladder.
func (sk danSkill) credit(p danPoint) (float64, bool) {
	x, last := p.acc-sk.Bar, len(danCredits)-1
	if x < danCredits[0][0] {
		return 0, false
	}
	c := danCredits[last][1]
	for i := 1; i <= last; i++ {
		if a, b := danCredits[i-1], danCredits[i]; x < b[0] {
			c = a[1] + (b[1]-a[1])*(x-a[0])/(b[0]-a[0])
			break
		}
	}
	return p.stars + c*(sk.Stars[len(sk.Stars)-1]-sk.Stars[0])/float64(len(sk.Stars)-1), true
}

// level is the average of the five best credits and the number of maps with credit.
func (sk danSkill) level(pts []danPoint) (float64, int) {
	var c []float64
	for _, p := range pts {
		if v, ok := sk.credit(p); ok {
			c = append(c, v)
		}
	}
	if len(c) < danMinMaps {
		return math.NaN(), len(c)
	}
	sort.Float64s(c)
	return analysis.Estimate(c[len(c)-danMinMaps:]).Mean, len(c)
}

// danFrom computes the levels. nil if too few maps have credit.
func danFrom(l lang.Lang, pts []danPoint) *Dan {
	var rice []danPoint
	for _, p := range pts {
		if !p.ln {
			rice = append(rice, p)
		}
	}
	rnd := rand.New(rand.NewSource(1)) // the same scores give the same margin of error
	d := &Dan{}
	for i, sk := range danLadder {
		var in []danPoint
		for _, p := range pts {
			if i == 0 && !p.ln || i == 5 && p.ln || i > 0 && i < 5 && !p.ln && p.skill[i-1] {
				in = append(in, p)
			}
		}
		row := DanRow{danSkill: sk}
		for _, p := range in {
			if p.stars >= row.Hard {
				row.Hard, row.HardAcc = p.stars, p.acc
			}
		}
		if row.Level, row.N = sk.level(in); row.Ready() {
			// The margin of error is the same calculation over random resamples of the skill's maps.
			var lv []float64
			for b := 0; b < 300; b++ {
				re := make([]danPoint, len(in))
				for k := range re {
					re[k] = in[rnd.Intn(len(in))]
				}
				if v, n := sk.level(re); n >= danMinMaps {
					lv = append(lv, v)
				}
			}
			e := analysis.Estimate(lv)
			row.SE = e.SE * math.Sqrt(float64(e.N))
			row.Dan, row.Lo, row.Hi = danAt(sk.Stars, row.Level), danAt(sk.Stars, row.Level-2*row.SE), danAt(sk.Stars, row.Level+2*row.SE)
			if row.Dan+1 < len(sk.Stars) {
				row.Next = sk.Stars[row.Dan+1]
			}
			if i > 0 && i < 5 {
				row.Differs = sk.unlike(rice, len(in), row.Level, rnd)
			}
		}
		d.Rows = append(d.Rows, row)
	}
	if !d.Rows[0].Ready() {
		return nil
	}
	d.SVG = danSVG(l, d)
	return d
}

// unlike checks whether n random maps of the player would reach this level: the more maps, the higher the best five,
// so skills are not compared directly. The threshold is 1% on each side because there are four skills.
func (sk danSkill) unlike(rice []danPoint, n int, level float64, rnd *rand.Rand) int {
	less, more, total := 0, 0, 1000
	for b := 0; b < total; b++ {
		var re []danPoint
		for _, k := range rnd.Perm(len(rice))[:n] {
			re = append(re, rice[k])
		}
		v, _ := sk.level(re) // NaN when there was not enough credit: that is worse too
		if v >= level {
			more++
		}
		if !(v > level) {
			less++
		}
	}
	switch {
	case 100*more < total:
		return 1
	case 100*less < total:
		return -1
	}
	return 0
}

// Says is the finding in words.
func (d *Dan) Says(l lang.Lang) []string {
	all := d.Rows[0]
	out := []string{l.T("Your best passes are credited at %s★ on average. The hardest map passed is %s★ at %s%% accuracy.", "Твои лучшие проходы засчитаны в среднем на %s★. Самая трудная пройденная карта — %s★ с точностью %s%%.", stars(l, all.Level), stars(l, all.Hard), l.Num(all.HardAcc))}
	if all.Dan+1 < len(danNames) {
		t := l.T("The %s dan course is %s★.", "Курс %s дана — %s★.", danName(l, all.Dan+1, "-го"), stars(l, all.Next))
		if all.Hard < all.Next {
			t += l.T(" There are no maps that hard among your passes.", " Карт такой сложности среди пройденных нет.")
		}
		out = append(out, t)
	}
	var diff, few []string
	for _, r := range d.Rows[1:] {
		switch {
		case !r.Ready():
			few = append(few, strings.ToLower(l.Of(r.Name)))
		case r.Differs > 0:
			diff = append(diff, strings.ToLower(l.Of(r.Name))+l.T(" stronger than the rest", " сильнее остального"))
		case r.Differs < 0:
			diff = append(diff, strings.ToLower(l.Of(r.Name))+l.T(" weaker than the rest", " слабее остального"))
		}
	}
	if len(diff) > 0 {
		out = append(out, l.T("Different beyond chance: ", "Не случайно отличаются: ")+strings.Join(diff, ", ")+".")
	} else {
		out = append(out, l.T("The skills do not stand apart yet: random sets of your maps differ as much.", "Навыки пока не различаются: такая разница бывает и у случайных наборов твоих карт."))
	}
	if len(few) > 0 {
		out = append(out, l.T("Too few maps to judge: %s. At least %d with credit are needed.", "Мало карт, чтобы судить: %s. Нужно хотя бы %d с зачётом.", strings.Join(few, ", "), danMinMaps))
	}
	return out
}

func stars(l lang.Lang, x float64) string { return l.Fixed(x, 1) }

// danSVG is the level of each skill on a star axis next to the dan marks.
func danSVG(l lang.Lang, d *Dan) template.HTML {
	const W, left, right, rowH, top = 1000.0, 150.0, 30.0, 50.0, 14.0
	hi := 0.0
	for _, r := range d.Rows {
		k := 3 // without an estimate show the start of the ladder
		if r.Ready() {
			k = max(3, min(len(r.Stars)-1, r.Dan+4))
			hi = math.Max(hi, r.Level+2*r.SE)
		}
		hi = math.Max(hi, r.Stars[k])
	}
	hi = math.Ceil(hi + 0.2)
	H := top + rowH*float64(len(d.Rows)) + 26
	x := func(s float64) float64 { return left + math.Max(0, s)/hi*(W-left-right) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" class="chart dan" role="img" aria-label="%s">`, W, H, l.T("Level by skill and the stars of the dan courses", "Уровень по навыкам и звёзды дан-курсов"))
	for s := 0.0; s <= hi; s++ {
		fmt.Fprintf(&b, `<line class="grid" x1="%.1f" x2="%.1f" y1="%g" y2="%g"/><text class="ax" x="%.1f" y="%g" text-anchor="middle">%g★</text>`, x(s), x(s), top, H-24, x(s), H-6, s)
	}
	for i, r := range d.Rows {
		y := top + rowH*(float64(i)+0.5)
		fmt.Fprintf(&b, `<text class="cap" x="0" y="%.1f">%s</text>`, y+5, l.Of(r.Name))
		last := -100.0
		for k, s := range r.Stars {
			if s > hi {
				break
			}
			fmt.Fprintf(&b, `<g data-tip="%s, %s: %s★"><rect class="hit" x="%.1f" y="%.1f" width="12" height="36"/><rect class="tick" x="%.1f" y="%.1f" width="2" height="16"/>`,
				l.Of(r.Name), l.T("%s dan", "%s дан", danName(l, k, "-й")), stars(l, s), x(s)-6, y-22, x(s)-1, y-8)
			if x(s)-last >= 24 { // labels must not run together
				last = x(s)
				fmt.Fprintf(&b, `<text class="ax" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, x(s), y-12, danNames[k])
			}
			b.WriteString(`</g>`)
		}
		if r.Ready() {
			lo, up := x(r.Level-2*r.SE), x(r.Level+2*r.SE)
			fmt.Fprintf(&b, `<g data-tip="%s"><rect class="hit" x="%.1f" y="%.1f" width="%.1f" height="30"/><rect class="range" x="%.1f" y="%.1f" width="%.1f" height="6"/><rect class="me" x="%.1f" y="%.1f" width="8" height="20"/></g>`,
				l.T("%s: %s★, with the margin of error %s to %s, maps %d", "%s: %s★, с погрешностью от %s до %s, карт %d", l.Of(r.Name), stars(l, r.Level), stars(l, math.Max(0, r.Level-2*r.SE)), stars(l, r.Level+2*r.SE), r.N), lo-6, y-15, up-lo+12, lo, y-3, up-lo, x(r.Level)-4, y-10)
		} else {
			fmt.Fprintf(&b, `<text class="ax" x="%g" y="%.1f">%s</text>`, left+6, y+5, l.T("too few maps: %d", "мало карт: %d", r.N))
		}
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}
