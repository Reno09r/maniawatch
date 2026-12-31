package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/lang"
)

// FmtT is a map time as m:ss.
func FmtT(ms float64) string {
	s := int(math.Max(0, math.Floor(ms/1000+0.5)))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func round(x float64) int { return int(math.Floor(x + 0.5)) }

// less with NaN at the end
func lessNaN(a, b float64) bool {
	if math.IsNaN(a) {
		return false
	}
	if math.IsNaN(b) {
		return true
	}
	return a < b
}

// Summary is the findings in words. It is written when shown, so the database does not depend on the language.
func (r *Result) Summary(l lang.Lang) []string {
	if len(r.Segments) == 0 {
		return []string{l.T("The replay has no presses on the notes of the map.", "В реплее нет нажатий по нотам карты.")}
	}
	return append(writeSummary(r, l), deepSummary(r, l)...)
}

func writeSummary(r *Result, l lang.Lang) []string {
	var out []string
	keys := r.Map.Keys
	all, segs, cols, d, light := r.All, r.Segments, r.Columns, r.Density.Dense, r.Density.Light

	var big []Segment
	for _, s := range segs {
		if s.N >= 10 {
			big = append(big, s)
		}
	}
	sort.SliceStable(big, func(i, j int) bool { return lessNaN(big[i].Acc, big[j].Acc) })
	if len(big) > 2 {
		big = big[:2]
	}
	sort.SliceStable(big, func(i, j int) bool { return big[i].A < big[j].A })

	n3 := int(math.Max(1, math.Floor(float64(len(segs))/3+0.5)))
	first := segs[:n3]
	mid := []Segment{}
	if len(segs)-n3 > n3 {
		mid = segs[n3 : len(segs)-n3]
	}
	last := segs[len(segs)-n3:]
	type part struct {
		nm   string
		acc  float64
		miss int
	}
	mk := func(nm string, a []Segment) part {
		n, s, m := 0, 0.0, 0
		for _, x := range a {
			n += x.N
			if x.N > 0 {
				s += x.Acc * float64(x.N)
			}
			m += x.Miss
		}
		acc := math.NaN()
		if n > 0 {
			acc = s / float64(n)
		}
		return part{nm, acc, m}
	}
	parts := []part{mk(l.T("start", "начало"), first), mk(l.T("middle", "середина"), mid), mk(l.T("end", "конец"), last)}

	densityHurts := d.N > 0 && light.N > 0 && light.Acc-d.Acc > 3
	if densityHurts {
		out = append(out, l.T("Accuracy holds on the light parts (%s%%) and drops on the dense ones, above %s notes per second (%s%%). That is where the misses pile up: %d of %d.", "Точность держится на лёгких местах (%s%%) и проседает на плотных, где больше %s нот в секунду (%s%%). Миссы копятся именно там: %d из %d.",
			l.Num(light.Acc), l.Num(r.Density.MedNPS), l.Num(d.Acc), d.Miss, all.Miss))
	} else {
		ps := append([]part(nil), parts...)
		sort.SliceStable(ps, func(i, j int) bool { return lessNaN(ps[i].acc, ps[j].acc) })
		out = append(out, l.T("Note density barely affects your accuracy. The weakest part is the %s of the map: %s%% and %s.", "Плотность нот почти не влияет на точность. Слабее всего %s карты: %s%% и %s.", ps[0].nm, l.Num(ps[0].acc), l.Misses(ps[0].miss)))
	}
	if parts[2].acc < parts[0].acc-3 && !densityHurts {
		out = append(out, l.T("Accuracy drops towards the end, which looks like fatigue: try longer maps one step easier.", "К концу точность падает, похоже на усталость: попробуй карты подлиннее на ступень легче."))
	}
	if len(big) > 0 {
		var items []string
		for _, s := range big {
			items = append(items, l.T("%s–%s (%s%%, %s, %s notes/s)", "%s–%s (%s%%, %s, %s нот/⁠с)", FmtT(s.A), FmtT(s.B), l.Num(s.Acc), l.Misses(s.Miss), l.Num(s.NPS)))
		}
		out = append(out, l.T("Weakest sections: ", "Самые слабые куски: ")+strings.Join(items, l.T(" and ", " и "))+l.T(". They are worth practising on their own.", ". Их стоит погонять отдельно в практике."))
	}
	if math.Abs(all.Mean) >= 4 {
		if all.Mean > 0 {
			out = append(out, l.T("You press late on average, by %d ms. On dense parts this usually means you cannot read fast enough.", "В среднем жмёшь поздно, на %d мс. На плотных местах это обычно значит, что не успеваешь читать.", round(math.Abs(all.Mean))))
		} else {
			out = append(out, l.T("You press early on average, by %d ms. You could shift the offset or relax your hand a little.", "В среднем жмёшь рано, на %d мс. Можно сдвинуть оффсет или чуть расслабить руку.", round(math.Abs(all.Mean))))
		}
	}
	if math.Abs(d.Mean-light.Mean) >= 5 {
		dir := l.T("earlier", "раньше")
		if d.Mean > light.Mean {
			dir = l.T("later", "позже")
		}
		out = append(out, l.T("On dense sections the timing drifts %s: %d ms against %d ms on light ones.", "На плотных кусках тайминг уезжает %s: %d мс против %d мс на лёгких.", dir, round(d.Mean), round(light.Mean)))
	}

	// columns and hands
	totalMiss := all.Miss
	if totalMiss == 0 {
		totalMiss = 1
	}
	half := keys / 2
	leftMiss, rightMiss := 0, 0
	for i := 0; i < half; i++ {
		leftMiss += cols[i].Miss
	}
	for i := keys - half; i < keys; i++ {
		rightMiss += cols[i].Miss
	}
	byMiss := append([]Column(nil), cols...)
	sort.SliceStable(byMiss, func(i, j int) bool { return byMiss[i].Miss > byMiss[j].Miss })
	wc := byMiss[0]
	bySD := append([]Column(nil), cols...)
	sort.SliceStable(bySD, func(i, j int) bool { return lessNaN(-bySD[i].SD, -bySD[j].SD) })
	wsd := bySD[0]
	mx, mn := leftMiss, rightMiss
	if mn > mx {
		mx, mn = mn, mx
	}
	if all.Miss >= 6 && float64(mx) >= 1.6*math.Max(1, float64(mn)) {
		side := l.T("Right", "Правая")
		if leftMiss > rightMiss {
			side = l.T("Left", "Левая")
		}
		out = append(out, l.T("%s hand is weaker: %s against %d.", "%s рука слабее: %s против %d.", side, l.Misses(mx), mn))
	}
	if float64(wc.Miss) >= math.Max(3, float64(totalMiss)*0.25) {
		out = append(out, l.T("Most misses are in column %d: %d.", "Больше всего миссов в колонке %d: %d.", wc.Col, wc.Miss))
	}
	if wsd.Col != wc.Col {
		out = append(out, l.T("The least even timing is in column %d (spread %d ms).", "Самый неровный тайминг в колонке %d (разброс %d мс).", wsd.Col, round(wsd.SD)))
	}

	// chords
	s1 := r.Chords[0]
	var multi []Chord
	for _, c := range r.Chords[1:] {
		if c.N >= 20 {
			multi = append(multi, c)
		}
	}
	if s1.N >= 20 && len(multi) > 0 {
		var items []string
		for _, x := range multi {
			if x.MissRate > s1.MissRate*1.5 && x.Miss >= 3 {
				nm := l.T("doubles", "двойные")
				if x.Size == 3 {
					nm = l.T("triples and larger", "тройные и больше")
				}
				items = append(items, fmt.Sprintf("%s %s%%", nm, l.Num(x.MissRate*100)))
			}
		}
		if len(items) > 0 {
			out = append(out, l.T("You drop chords more often than single notes: %s against %s%% for singles.", "Аккорды теряешь чаще одиночных: %s миссов против %s%% у одиночных.", strings.Join(items, ", "), l.Num(s1.MissRate*100)))
		}
	}

	// hold notes
	t := r.Types
	if t.LNHead.N >= 10 {
		lnAll := t.LNHead.N + t.LNTail.N
		lnMR := float64(t.LNHead.Miss+t.LNTail.Miss) / float64(lnAll)
		if lnMR > t.Tap.MissRate*1.5 && t.LNTail.Miss+t.LNHead.Miss >= 3 {
			extra := ""
			if t.LNTail.Mean < -15 {
				extra = l.T(" You release the tails early.", " Отпускаешь хвосты рано.")
			} else if t.LNTail.Mean > 25 {
				extra = l.T(" You release the tails late.", " Хвосты отпускаешь поздно.")
			}
			out = append(out, l.T("Hold notes go worse than ordinary ones: %s%% misses against %s%%.%s", "Лонг-ноты даются хуже обычных: %s%% миссов против %s%%.%s", l.Num(lnMR*100), l.Num(t.Tap.MissRate*100), extra))
		} else {
			out = append(out, l.T("Hold notes are fine (%d of them).", "С лонг-нотами всё в порядке (%d шт.).", t.LNHead.N))
		}
	}
	return out
}
