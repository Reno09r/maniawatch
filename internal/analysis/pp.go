package analysis

import (
	"math"
	"sort"

	"github.com/Reno09r/maniawatch/internal/beatmap"
)

// Stars and PP: a port of ManiaDifficultyCalculator and ManiaPerformanceCalculator from osu!lazer
// (github.com/ppy/osu, MIT, © ppy Pty Ltd). The game changes these formulas now and then: when it does,
// edit this file and raise Version.

// Stars is the difficulty of the map at speed rate, as lazer shows it.
func Stars(m *beatmap.Map, rate float64) float64 {
	ns := append([]beatmap.Note(nil), m.Notes...)
	sort.Slice(ns, func(i, j int) bool { // the game's order: by time, ties as in the file
		if ns[i].T != ns[j].T {
			return ns[i].T < ns[j].T
		}
		return ns[i].Idx < ns[j].Idx
	})
	legacySort(ns, 0, len(ns)-1, 32)

	type held struct {
		start, end float64
		ok         bool
	}
	prev := make([]held, m.Keys) // the last note of each column
	column := make([]float64, m.Keys)
	highest, overall := 0.0, 1.0
	decay := func(v, dt, base float64) float64 { return v * math.Pow(base, dt/1000) }
	var peaks []float64
	peak, sectionEnd := 0.0, 0.0
	for i := 1; i < len(ns); i++ { // the game leaves the first note out of the calculation
		n := ns[i]
		start, end := n.T/rate, math.Max(n.T, n.End)/rate
		before := ns[i-1].T / rate
		if i == 1 {
			sectionEnd = math.Ceil(start/400) * 400
		}
		for start > sectionEnd {
			peaks = append(peaks, peak)
			peak = decay(highest, sectionEnd-before, 0.125) + decay(overall, sectionEnd-before, 0.30)
			sectionEnd += 400
		}

		overlap, hold, closest := false, 1.0, end-start
		for _, p := range prev {
			if !p.ok {
				continue
			}
			earlier := start-1 > p.start
			overlap = overlap || p.end-1 > start && end-1 > p.end && earlier
			if p.end-1 > end && earlier {
				hold = 1.25
			}
			closest = math.Min(closest, math.Abs(end-p.end))
		}
		release := 0.0
		if overlap {
			release = 1 / (1 + math.Exp(0.27*(30-closest)))
		}

		c := n.Col
		if prev[c].ok {
			column[c] = decay(column[c], start-prev[c].start, 0.125)
		}
		column[c] += 2 * hold
		if start-before <= 1 {
			highest = math.Max(highest, column[c])
		} else {
			highest = column[c]
		}
		overall = decay(overall, start-before, 0.30) + (1+release)*hold
		peak = math.Max(peak, highest+overall)
		prev[c] = held{start, end, true}
	}
	peaks = append(peaks, peak)
	sort.Sort(sort.Reverse(sort.Float64Slice(peaks)))
	sum, w := 0.0, 1.0
	for _, p := range peaks {
		sum += p * w
		w *= 0.9
	}
	return sum * 0.018
}

// legacySort is the quicksort of .NET Framework. It reorders simultaneous notes, and the stars
// depend slightly on that order, so the game kept it and we repeat it.
func legacySort(a []beatmap.Note, left, right, depth int) {
	cmp := func(x, y beatmap.Note) float64 { return math.RoundToEven(x.T) - math.RoundToEven(y.T) }
	order := func(i, j int) {
		if cmp(a[i], a[j]) > 0 {
			a[i], a[j] = a[j], a[i]
		}
	}
	for left < right {
		if depth == 0 { // shortcut: the game falls back to heapsort here; notes in a file are in order, so it never gets this far
			sort.SliceStable(a[left:right+1], func(i, j int) bool { return cmp(a[left+i], a[left+j]) < 0 })
			return
		}
		i, j := left, right
		mid := i + (j-i)>>1
		order(i, mid)
		order(i, j)
		order(mid, j)
		x := a[mid]
		for i <= j {
			for cmp(a[i], x) < 0 {
				i++
			}
			for cmp(x, a[j]) < 0 {
				j--
			}
			if i > j {
				break
			}
			a[i], a[j] = a[j], a[i]
			i++
			j--
		}
		depth--
		if j-left <= right-i {
			legacySort(a, left, j, depth)
			left = i
		} else {
			legacySort(a, i, right, depth)
			right = j
		}
	}
}

var ppWeight = [nJ]float64{320, 300, 200, 100, 50, 0}

// PPAcc is the accuracy used for PP: MAX is worth 320, not 305, so the share of MAX matters more than usual.
func PPAcc(c Counts) float64 {
	n, s := c.Total(), 0.0
	if n == 0 {
		return 0
	}
	for j, k := range c {
		s += ppWeight[j] * float64(k)
	}
	return s / (320 * float64(n))
}

// PP for a result: stars, accuracy for PP (0…1), number of judgements and the mod multiplier.
func PP(stars, acc float64, notes int, mult float64) float64 {
	return mult * 8 * math.Pow(math.Max(stars-0.15, 0.05), 2.2) * math.Max(0, 5*acc-4) * (1 + 0.1*math.Min(1, float64(notes)/1500))
}

// PPLoss is how much PP one judgement cost against the maximum.
type PPLoss struct {
	J, N int
	PP   float64
}

// ppLosses splits the loss against the maximum by judgement. Above 80% PP is linear in accuracy,
// so the parts add up exactly to the difference; below that the split makes no sense.
func ppLosses(c Counts, max float64) []PPLoss {
	if PPAcc(c) <= 0.8 {
		return nil
	}
	var out []PPLoss
	for j := nJ - 1; j > JMax; j-- {
		if c[j] > 0 {
			out = append(out, PPLoss{j, c[j], max * 5 * (320 - ppWeight[j]) * float64(c[j]) / (320 * float64(c.Total()))})
		}
	}
	return out
}
