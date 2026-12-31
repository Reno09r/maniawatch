package analysis

import (
	"math"
	"sort"
)

// Onset is where a miss streak began or the longest combo broke, and what came right before it.
type Onset struct {
	Collapse
	First   HitRec // the first miss
	Combo   int    // how many notes in a row had no miss
	Best    bool   // this is the longest combo of the map
	Cols    []int  // columns of the streak's misses, most frequent first, from one
	Before  Group  // two seconds before the first miss
	Usual   Group  // the whole map
	Pattern int    // what these two seconds had most of
	Same    int    // how many of the notes were of that type
	Speed   float64
	Was     float64 // notes per second around the start and during the four seconds before it
	Held    bool    // a hold note was held in this second
}

// Drift is how many ms the presses before the break moved from the usual; 0 if it looks like chance.
func (o Onset) Drift() float64 {
	d := o.Before.Mean - o.Usual.Mean
	if n := float64(o.Before.N - o.Before.Miss); n < 6 || math.Abs(d) < 8 || math.Abs(d) < 2*o.Usual.SD/math.Sqrt(n) {
		return 0
	}
	return d
}

// Onsets is the starts of all miss streaks and the break of the longest combo, in map order.
func Onsets(r *Result) []Onset {
	const sec = 1000.0
	hs := r.Hits
	series := r.Collapses
	at, best, bestAt, run := map[float64]int{}, 0, -1, 0 // time of the first miss → combo before it
	for i, h := range hs {
		if h.J != JMiss {
			run++
			continue
		}
		if _, ok := at[h.T]; !ok {
			at[h.T] = run
		}
		if run > best {
			best, bestAt = run, i
		}
		run = 0
	}
	if bestAt >= 0 && best >= 20 {
		t, in := hs[bestAt].T, false
		for _, c := range series {
			in = in || t >= c.A && t <= c.B
		}
		if !in {
			series = append(append([]Collapse{}, series...), Collapse{t, t, 1})
			sort.Slice(series, func(i, j int) bool { return series[i].A < series[j].A })
		}
	}
	var out []Onset
	for _, c := range series {
		o := Onset{Collapse: c, Combo: at[c.A], Usual: r.All}
		o.Best = o.Combo == best && best >= 20
		cols, pats := map[int]int{}, map[int]int{}
		var before []HitRec
		first := true
		near, far := 0, 0
		for _, h := range hs {
			dt := (h.T - c.A) / r.Rate
			if h.J == JMiss && h.T >= c.A && h.T <= c.B {
				if first {
					o.First, first = h, false
				}
				cols[h.Col+1]++
			}
			if dt >= -2*sec && dt < 0 {
				before = append(before, h)
				if !h.Tail {
					pats[h.Pattern]++
				}
			}
			if h.Tail {
				continue
			}
			if dt >= -sec && dt < sec {
				near++
			} else if dt >= -5*sec && dt < -sec {
				far++
			}
			if h.End > c.A && h.T < c.A {
				o.Held = true
			}
		}
		o.Before = Sum(before)
		for _, id := range PatternOrder {
			if pats[id] > o.Same {
				o.Pattern, o.Same = id, pats[id]
			}
		}
		for k := range cols {
			o.Cols = append(o.Cols, k)
		}
		sort.Slice(o.Cols, func(i, j int) bool {
			a, b := o.Cols[i], o.Cols[j]
			return cols[a] > cols[b] || cols[a] == cols[b] && a < b
		})
		o.Speed, o.Was = float64(near)/2, float64(far)/4
		out = append(out, o)
	}
	return out
}
