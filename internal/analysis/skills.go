package analysis

import (
	"math"
	"sort"

	"github.com/Reno09r/maniawatch/internal/beatmap"
)

// The skills that ordinary 7K dans are split into. Hold notes have a dan ladder of their own.
const (
	SkJack = iota
	SkTech
	SkSpeed
	SkStamina
	nSkills
)

// LNShare is the share of hold notes from which a map counts as an LN map.
const LNShare = 0.375

// skillsOf is how pronounced each skill is. The numbers only mean something against maps of the same difficulty:
// jacks is the share of notes whose column was also in the neighbouring row; tech is the share of rows where the rhythm step changes;
// speed is rows per second in the fast parts; stamina is the seconds with density at least 70% of the peak.
func skillsOf(notes []beatmap.Note, p MapProfile) (out [nSkills]float64) {
	var at, gaps []float64
	var row, prev uint32
	jacks, odd := 0, 0
	for i, n := range notes {
		if i == 0 || n.T != notes[i-1].T {
			at = append(at, n.T)
			prev, row = row, 0
			if len(at) > 1 {
				gaps = append(gaps, n.T-at[len(at)-2])
			}
		}
		row |= 1 << n.Col
		if len(gaps) > 0 && gaps[len(gaps)-1] <= 250 && prev&(1<<n.Col) != 0 {
			jacks++
		}
	}
	for i := 1; i < len(gaps); i++ {
		if a, b := gaps[i-1], gaps[i]; max(a, b) < 500 && max(a, b) > 1.1*min(a, b) {
			odd++
		}
	}
	if len(gaps) < 5 {
		return out
	}
	out[SkJack] = float64(jacks) / float64(len(notes))
	out[SkTech] = float64(odd) / float64(len(gaps))
	sort.Float64s(gaps)
	out[SkSpeed] = 1000 / math.Max(20, gaps[len(gaps)/5])
	for _, s := range p.Segs {
		if s.NPS >= 0.7*p.Peak {
			out[SkStamina] += p.DurationMS / float64(len(p.Segs)) / 1000
		}
	}
	return out
}

// courseAcc is accuracy by dan course rules: MAX and 300 weigh the same, windows as at OD 8 and without tails,
// and on LN maps as at OD 5 and with tails.
func courseAcc(hits []HitRec, ln, oneLN bool) float64 {
	od := 8.0
	if ln {
		od = 5
	}
	w := windowsFor(od, play{rate: 1, starRate: 1, winRate: 1, diff: 1})
	sum, n := 0.0, 0.0
	for _, h := range hits {
		if h.Tail && !ln {
			continue
		}
		n++
		j := h.J
		if j != JMiss && !math.IsNaN(h.Err) && !(ln && h.End > 0 && oneLN) { // in stable the hold note judgement already includes the tail
			scale := 1.0
			if h.Tail {
				scale = 1.5
			}
			j = judge(h.Err, w, scale)
		}
		sum += [nJ]float64{300, 300, 200, 100, 50, 0}[j]
	}
	return sum / n / 3
}
