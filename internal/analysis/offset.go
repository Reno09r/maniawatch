package analysis

import "math"

// Est is an average over scores (one number per score) and its margin of error.
type Est struct {
	N, Same  int // how many scores, and in how many the sign matches that of the average
	Mean, SE float64
}

func Estimate(x []float64) Est {
	e := Est{N: len(x), Mean: mean(x), SE: math.NaN()}
	if len(x) > 1 {
		s := 0.0
		for _, v := range x {
			s += (v - e.Mean) * (v - e.Mean)
		}
		e.SE = math.Sqrt(s / float64(len(x)-1) / float64(len(x)))
	}
	for _, v := range x {
		if v*e.Mean > 0 {
			e.Same++
		}
	}
	return e
}

// Sure means the average does not look like chance: 10 scores and 2.5 standard errors.
func (e Est) Sure() bool { return e.N >= 10 && math.Abs(e.Mean) > 2.5*e.SE }

// Shift is how early (minus) or late (plus) one column is pressed, ms.
type Shift struct {
	Col              int
	All, Calm, Dense Est
	Rel              Est // against the other columns of the same score
}

// Off means the shift is systematic: it is there both by itself and against the other columns.
func (s Shift) Off() bool {
	return s.All.Sure() && s.Rel.Sure() && math.Abs(s.All.Mean) >= 4 && math.Abs(s.Rel.Mean) >= 3 && s.All.Mean*s.Rel.Mean > 0
}

// Habit means the finger is off even where there is no need to hurry.
func (s Shift) Habit() bool { return s.Calm.Sure() && s.Calm.Mean*s.All.Mean > 0 }

type Offsets struct {
	Columns []Shift
	Calm    Est     // all columns on calm sections of the last offsetScores scores: the offset is judged by these
	Gap     Est     // dense sections minus calm ones
	Hands   Est     // left hand minus right
	Gain    float64 // how much accuracy evening out the columns with Off would give
}

const (
	offsetScores = 20 // the offset may have been changed where the program does not see it, so only recent scores
	shiftMin     = 10 // notes one score needs for its average to mean anything
)

// NeedOffset means everything is shifted at once on calm sections, which the offset cures.
func (o Offsets) NeedOffset() bool { return o.Calm.Sure() && math.Abs(o.Calm.Mean) >= 4 }

type errSum struct{ s, n float64 }

func (a *errSum) add(e float64) { a.s += e; a.n++ }
func (a errSum) mean() float64  { return a.s / a.n }

// ByOffset is the systematic shifts over the scores, newest first. Misses and releases are left out:
// a missed note has no press time. The offset itself is judged only by the first fresh scores, those played since it was changed.
func ByOffset(rs []*Result, keys, fresh int) Offsets {
	type lists struct{ all, calm, dense, rel []float64 }
	by := make([]lists, keys)
	var calm, gap, hands []float64
	put := func(to *[]float64, a errSum) {
		if a.n >= shiftMin {
			*to = append(*to, a.mean())
		}
	}
	for i, r := range rs {
		cols := make([][2]errSum, keys) // calm, dense
		var part [2]errSum
		var hand [3]errSum
		for _, h := range r.Hits {
			if h.Tail || math.IsNaN(h.Err) || h.Col >= keys {
				continue
			}
			k := 1
			if h.Pattern == PCalm {
				k = 0
			}
			cols[h.Col][k].add(h.Err)
			part[k].add(h.Err)
			hand[handOf(h.Col, keys)+1].add(h.Err)
		}
		total := errSum{part[0].s + part[1].s, part[0].n + part[1].n}
		for c, x := range cols {
			all := errSum{x[0].s + x[1].s, x[0].n + x[1].n}
			put(&by[c].all, all)
			put(&by[c].calm, x[0])
			put(&by[c].dense, x[1])
			if rest := (errSum{total.s - all.s, total.n - all.n}); all.n >= shiftMin && rest.n >= shiftMin {
				by[c].rel = append(by[c].rel, all.mean()-rest.mean())
			}
		}
		if i < min(offsetScores, fresh) {
			put(&calm, part[0])
		}
		if part[0].n >= shiftMin && part[1].n >= shiftMin {
			gap = append(gap, part[1].mean()-part[0].mean())
		}
		if hand[0].n >= shiftMin && hand[2].n >= shiftMin {
			hands = append(hands, hand[0].mean()-hand[2].mean())
		}
	}
	o := Offsets{Calm: Estimate(calm), Gap: Estimate(gap), Hands: Estimate(hands)}
	fix := make([]float64, keys)
	for c, l := range by {
		s := Shift{c + 1, Estimate(l.all), Estimate(l.calm), Estimate(l.dense), Estimate(l.rel)}
		if s.Off() {
			fix[c] = s.All.Mean
		}
		o.Columns = append(o.Columns, s)
	}
	var was, now Counts
	for _, r := range rs {
		for _, h := range r.Hits {
			was[h.J]++
			if !h.Tail && !math.IsNaN(h.Err) && h.Col < keys && fix[h.Col] != 0 {
				h.J = judge(h.Err-fix[h.Col], r.Windows, 1)
			}
			now[h.J]++
		}
	}
	o.Gain = AccV2(now) - AccV2(was)
	return o
}
