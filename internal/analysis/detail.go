package analysis

import "math"

// Detailed breakdowns. They are computed on the fly from saved hits and are not stored.

// SpeedBins are the limits of the gap to the previous note, ms of real time.
var SpeedBins = []float64{0, 80, 100, 120, 140, 160, 200}

// SpeedRow is the accuracy of one pattern at different speeds, one cell per interval of SpeedBins.
type SpeedRow struct {
	ID    int
	Cells []Group
}

// press is a note (not a tail) and what came before it.
type press struct {
	HitRec
	gap  float64 // to the previous row, ms of real time
	same float64 // to the previous note in the same column
	from []int   // columns of the previous row
}

func presses(r *Result) []press {
	last := make([]float64, r.Map.Keys)
	for k := range last {
		last[k] = math.Inf(-1)
	}
	var out []press
	var row, before []int
	rowT, beforeT := math.Inf(-1), math.Inf(-1)
	for _, h := range r.Hits {
		if h.Tail {
			continue
		}
		if h.T != rowT {
			before, beforeT = row, rowT
			row, rowT = nil, h.T
		}
		row = append(row, h.Col)
		out = append(out, press{h, (h.T - beforeT) / r.Rate, (h.T - last[h.Col]) / r.Rate, before})
		last[h.Col] = math.Max(h.T, h.End)
	}
	return out
}

// BySpeed is patterns against speed. Rows that never reach minN notes are skipped,
// cells with fewer notes have NaN accuracy.
func BySpeed(rs []*Result, minN int) []SpeedRow {
	by := map[int][][]HitRec{}
	for _, r := range rs {
		for _, p := range presses(r) {
			gap := p.gap
			switch p.Pattern {
			case PJack:
				gap = p.same
			case PTrill, PChordTrill, PBracket, PStream, PChordStream:
			default:
				continue
			}
			for b := 0; b+1 < len(SpeedBins); b++ {
				if gap > SpeedBins[b] && gap <= SpeedBins[b+1] {
					if by[p.Pattern] == nil {
						by[p.Pattern] = make([][]HitRec, len(SpeedBins)-1)
					}
					by[p.Pattern][b] = append(by[p.Pattern][b], p.HitRec)
				}
			}
		}
	}
	var out []SpeedRow
	for _, id := range PatternOrder {
		row, any := SpeedRow{ID: id}, false
		for _, c := range by[id] {
			g := Sum(c)
			if g.N < minN {
				g.Acc = math.NaN()
			} else {
				any = true
			}
			row.Cells = append(row.Cells, g)
		}
		if any {
			out = append(out, row)
		}
	}
	return out
}

// ByMove is where the hand goes: the row is the previous note's column, the cell is the current one, gap up to 250 ms.
func ByMove(rs []*Result, keys, minN int) [][]Group {
	by := make([][][]HitRec, keys)
	for k := range by {
		by[k] = make([][]HitRec, keys)
	}
	for _, r := range rs {
		for _, p := range presses(r) {
			if p.gap <= 250 {
				for _, f := range p.from {
					by[f][p.Col] = append(by[f][p.Col], p.HitRec)
				}
			}
		}
	}
	out := make([][]Group, keys)
	for f := range by {
		for _, c := range by[f] {
			g := Sum(c)
			if g.N < minN {
				g.Acc = math.NaN()
			}
			out[f] = append(out[f], g)
		}
	}
	return out
}

// Hand is -1 for the left hand, 0 for the middle column, 1 for the right.
type Hand struct {
	ID int
	Group
}

func ByHand(rs []HitRec, keys int) []Hand {
	by := map[int][]HitRec{}
	for _, h := range rs {
		id := handOf(h.Col, keys)
		by[id] = append(by[id], h)
	}
	var out []Hand
	for id := -1; id <= 1; id++ {
		if len(by[id]) > 0 {
			out = append(out, Hand{id, Sum(by[id])})
		}
	}
	return out
}

// Thirds is the start, middle and end of the map: equal shares of time.
func Thirds(r *Result) []Segment {
	if len(r.Hits) == 0 || len(r.Segments) == 0 {
		return nil
	}
	a, b := r.Segments[0].A, r.Segments[len(r.Segments)-1].B
	step := (b - a) / 3
	by := make([][]HitRec, 3)
	heads := [3]int{}
	for _, h := range r.Hits {
		i := max(0, min(2, int((h.T-a)/step)))
		by[i] = append(by[i], h)
		if !h.Tail {
			heads[i]++
		}
	}
	var out []Segment
	for i, hs := range by {
		out = append(out, Segment{A: a + float64(i)*step, B: a + float64(i+1)*step, NPS: float64(heads[i]) / (step / r.Rate / 1000), Group: Sum(hs)})
	}
	return out
}

// AroundMiss is the notes in the second before a miss and in the second after; the misses themselves are not counted.
// It is the same part of the map, so the difference shows whether a miss throws the player off.
type AroundMiss struct{ Before, After Group }

// Diff is the change in accuracy after a miss, Sure is whether it exceeds 2.5 standard errors.
func (a AroundMiss) Diff() float64 { return a.After.Acc - a.Before.Acc }

func (a AroundMiss) Sure() bool {
	se2 := func(g Group) float64 { // squared standard error of the accuracy
		s := 0.0
		for j, n := range g.C {
			w := [nJ]float64{305, 300, 200, 100, 50, 0}[j]/3.05 - g.Acc
			s += w * w * float64(n)
		}
		return s / float64(g.N) / float64(g.N)
	}
	return a.Before.N > 0 && a.After.N > 0 && math.Abs(a.Diff()) > 2.5*math.Sqrt(se2(a.Before)+se2(a.After))
}

func ByAroundMiss(rs []*Result) AroundMiss {
	var before, after []HitRec
	for _, r := range rs {
		near := func(i, step int) bool { // is there a miss within a second in the direction of step
			for j := i + step; j >= 0 && j < len(r.Hits); j += step {
				d := math.Abs(r.Hits[j].T-r.Hits[i].T) / r.Rate
				if d > 1000 {
					return false
				}
				if d > 0 && r.Hits[j].J == JMiss {
					return true
				}
			}
			return false
		}
		for i, h := range r.Hits {
			if near(i, 1) {
				before = append(before, h)
			}
			if near(i, -1) {
				after = append(after, h)
			}
		}
	}
	return AroundMiss{Sum(before), Sum(after)}
}

// LNBins are the limits of hold note length, ms of real time.
var LNBins = []float64{0, 150, 300, 600, math.Inf(1)}

// LNRow is hold notes of one length: heads and tails separately.
type LNRow struct {
	From, To   float64
	Head, Tail Group
	TailErr    float64 // average release error, ms
}

func ByLength(rs []*Result) []LNRow {
	n := len(LNBins) - 1
	heads, tails := make([][]HitRec, n), make([][]HitRec, n)
	for _, r := range rs {
		open := make([]int, r.Map.Keys) // the length of the hold note now in the column
		for _, h := range r.Hits {
			if h.Tail {
				tails[open[h.Col]] = append(tails[open[h.Col]], h)
				continue
			}
			if h.End <= 0 {
				continue
			}
			b := 0
			for b < n-1 && (h.End-h.T)/r.Rate >= LNBins[b+1] {
				b++
			}
			open[h.Col] = b
			heads[b] = append(heads[b], h)
		}
	}
	var out []LNRow
	for b := range heads {
		if len(heads[b]) < 10 {
			continue
		}
		var e []float64
		for _, h := range tails[b] {
			if !math.IsNaN(h.Err) {
				e = append(e, h.Err)
			}
		}
		out = append(out, LNRow{LNBins[b], LNBins[b+1], Sum(heads[b]), Sum(tails[b]), mean(e)})
	}
	return out
}
