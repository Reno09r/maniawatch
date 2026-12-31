package analysis

import (
	"math"
	"sort"
)

// ColumnRow is how good one column is and what its losses are made of.
type ColumnRow struct {
	Col int
	Group
	Rest   Group   // all other columns together
	Fair   float64 // accuracy of the others on the same notes: same pattern, same speed
	Own    Est     // accuracy minus the accuracy of the others in the same score, points
	Bias   float64 // how many points would come back without the average shift
	Causes [nCauses]int

	Extra, RestExtra float64 // stray presses per 1000 notes

	Tail, RestTail       Group   // hold note releases
	TailErr, RestTailErr float64 // average release error, ms

	Pattern Versus // the pattern where the column falls furthest behind the others
	Move    Versus // the column (ID from zero) after which this one is hardest to hit; Other is the column on average
}

// Gap is the difference from the others on the same notes; it decides the column's place.
func (c ColumnRow) Gap() float64 { return c.Acc - c.Fair }

// HitLoss is how many points inaccurate presses cost, not counting misses.
func HitLoss(g Group) float64 { return 100 - g.Acc - 100*g.MissRate }

// Versus is accuracy here and there, for comparison. N = 0 if there are too few notes.
type Versus struct {
	ID, N      int
	Acc, Other float64
}

const versusMin = 100 // with fewer notes than this a comparison is chance

func plus(a, b Counts, sign int) Counts {
	for j := range a {
		a[j] += sign * b[j]
	}
	return a
}

// ByColumns analyses the columns over the scores, best first.
func ByColumns(rs []*Result, keys int) []ColumnRow {
	type kind struct{ pattern, speed int } // tails are kept separately, under PNone
	recs, tails := make([][]HitRec, keys), make([][]HitRec, keys)
	kinds, moves := make([]map[kind]Counts, keys), make([][]Counts, keys) // moves[to][from]
	pats := make([][nPatterns]Counts, keys)
	own := make([][]float64, keys)
	extra := make([]int, keys)
	allKinds, allPats, allExtra := map[kind]Counts{}, [nPatterns]Counts{}, 0
	for k := range keys {
		kinds[k], moves[k] = map[kind]Counts{}, make([]Counts, keys)
	}
	put := func(col, pattern, speed, j int) {
		var one Counts
		one[j] = 1
		id := kind{pattern, speed}
		kinds[col][id], allKinds[id] = plus(kinds[col][id], one, 1), plus(allKinds[id], one, 1)
		pats[col][pattern][j]++
		allPats[pattern][j]++
	}
	for _, r := range rs {
		cs, all := make([]Counts, keys), Counts{}
		for _, h := range r.Hits {
			recs[h.Col] = append(recs[h.Col], h)
			cs[h.Col][h.J]++
			all[h.J]++
			if h.Tail {
				tails[h.Col] = append(tails[h.Col], h)
				put(h.Col, PNone, 0, h.J)
			}
		}
		for _, p := range presses(r) {
			put(p.Col, p.Pattern, sort.SearchFloat64s(SpeedBins, p.gap), p.J)
			if p.gap <= 250 {
				for _, f := range p.from {
					moves[p.Col][f][p.J]++
				}
			}
		}
		for k := range keys {
			if rest := plus(all, cs[k], -1); cs[k].Total() >= shiftMin && rest.Total() >= shiftMin {
				own[k] = append(own[k], AccV2(cs[k])-AccV2(rest))
			}
		}
		for k, n := range r.Extra {
			extra[k] += n
			allExtra += n
		}
	}

	tailErr := func(ts []HitRec) float64 {
		var e []float64
		for _, h := range ts {
			if !math.IsNaN(h.Err) {
				e = append(e, h.Err)
			}
		}
		return mean(e)
	}
	var out []ColumnRow
	for k := range keys {
		if len(recs[k]) == 0 {
			continue
		}
		var rest, restTails []HitRec
		for x := range keys {
			if x != k {
				rest, restTails = append(rest, recs[x]...), append(restTails, tails[x]...)
			}
		}
		c := ColumnRow{Col: k + 1, Group: Sum(recs[k]), Rest: Sum(rest), Own: Estimate(own[k]),
			Tail: Sum(tails[k]), RestTail: Sum(restTails), TailErr: tailErr(tails[k]), RestTailErr: tailErr(restTails)}
		c.Extra = 1000 * float64(extra[k]) / float64(c.N)
		c.RestExtra = 1000 * float64(allExtra-extra[k]) / float64(c.Rest.N)
		for _, x := range ByCause(recs[k]) {
			c.Causes[x.ID] = x.N
		}

		s, n := 0.0, 0.0
		for id, mine := range kinds[k] {
			o := plus(allKinds[id], mine, -1)
			if o.Total() < versusMin { // the others rarely play this speed, so compare over the whole pattern
				o = plus(allPats[id.pattern], pats[k][id.pattern], -1)
			}
			if o.Total() > 0 {
				s, n = s+AccV2(o)*float64(mine.Total()), n+float64(mine.Total())
			}
		}
		c.Fair = s / n

		for _, p := range PatternOrder {
			o := plus(allPats[p], pats[k][p], -1)
			v := Versus{p, pats[k][p].Total(), AccV2(pats[k][p]), AccV2(o)}
			if v.N >= versusMin && o.Total() >= versusMin && (c.Pattern.N == 0 || v.Acc-v.Other < c.Pattern.Acc-c.Pattern.Other) {
				c.Pattern = v
			}
		}
		for f, m := range moves[k] {
			if v := (Versus{f, m.Total(), AccV2(m), c.Acc}); v.N >= versusMin && (c.Move.N == 0 || v.Acc < c.Move.Acc) {
				c.Move = v
			}
		}

		var even Counts
		for _, r := range rs {
			for _, h := range r.Hits {
				if h.Col != k {
					continue
				}
				if !h.Tail && !math.IsNaN(h.Err) {
					h.J = judge(h.Err-c.Mean, r.Windows, 1)
				}
				even[h.J]++
			}
		}
		c.Bias = AccV2(even) - c.Acc
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return lessNaN(-out[i].Gap(), -out[j].Gap()) })
	return out
}
