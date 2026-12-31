package analysis

import (
	"math"
	"sort"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

// Version changes when the analysis itself changes: old scores are then recounted.
const Version = 13

type Counts [nJ]int

func (c Counts) Total() int {
	s := 0
	for _, v := range c {
		s += v
	}
	return s
}

// Group is a summary of a set of notes.
type Group struct {
	N        int     `json:"n"`
	C        Counts  `json:"c"`
	Miss     int     `json:"miss"`
	Acc      float64 `json:"acc"`
	Mean     float64 `json:"mean"`
	SD       float64 `json:"sd"`
	UR       float64 `json:"ur"`
	MissRate float64 `json:"missRate"`
}

type Segment struct {
	A, B float64
	NPS  float64
	Group
}

type Column struct {
	Col       int
	LateShare float64
	Group
}

type Chord struct {
	Size int
	Group
}

type Types struct {
	Tap, LNHead, LNTail Group
}

type HoldBin struct {
	From, To float64
	N        int
}

type HoldStats struct {
	N                int
	Median, P10, P90 float64
	Hist             []HoldBin
}

type ErrBin struct {
	E float64
	N int
}

type Density struct {
	MedNPS       float64
	Dense, Light Group
}

type MissMark struct {
	T    float64
	Col  int
	Tail bool
}

// Result is the full analysis of one score. It is stored in the database as gob.
type Result struct {
	Version      int
	Map          MapInfo
	ReplayCounts Counts
	SimCounts    Counts
	Windows      Windows
	Rate         float64
	OddWindows   bool // a mod made the windows wider or narrower than usual, so accuracy cannot be compared with the rest
	All          Group
	MaxTo300     float64
	Segments     []Segment
	Misses       []MissMark
	Columns      []Column
	Chords       []Chord
	Types        Types
	Hold         HoldStats
	ErrHist      []ErrBin
	Density      Density
	DurationMS   float64
	Hits         []HitRec
	Presses      [][][2]float64 // by column: when the key went down and up, map time; nil if the replay was gone before version 12
	Patterns     []Named
	Causes       []CauseCount
	Collapses    []Collapse
	Course       float64 // accuracy by dan course rules
	CenteredAcc  float64 // accuracy without the average shift
	Stray        int     // stray presses
	Extra        []int   // those of them, by column, that no miss nearby explains
	Stars        float64 // with DT and HT taken into account
	PP, MaxPP    float64 // for this result and for all MAX
	NoMissPP     float64 // if every miss had been a 300
	PPLosses     []PPLoss
}

type MapInfo struct {
	Title, Artist, Version, Creator string
	Keys                            int
	OD                              float64
	BeatmapID, SetID                int
	Notes, LNs                      int
}

func mean(a []float64) float64 {
	if len(a) == 0 {
		return math.NaN()
	}
	s := 0.0
	for _, x := range a {
		s += x
	}
	return s / float64(len(a))
}

func sd(a []float64) float64 {
	if len(a) < 2 {
		return math.NaN()
	}
	m := mean(a)
	s := 0.0
	for _, x := range a {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(a)))
}

func countsOf(rs []Hit) Counts {
	var c Counts
	for _, r := range rs {
		c[r.J]++
	}
	return c
}

// AccV2 is accuracy as in lazer (MAX is worth 305).
func AccV2(c Counts) float64 {
	n := c.Total()
	if n == 0 {
		return math.NaN()
	}
	return float64(305*c[JMax]+300*c[J300]+200*c[J200]+100*c[J100]+50*c[J50]) / float64(305*n) * 100
}

func errs(rs []Hit, tails bool) []float64 {
	var e []float64
	for _, r := range rs {
		if r.Tail == tails && r.Err != nil {
			e = append(e, *r.Err)
		}
	}
	return e
}

func group(rs []Hit) Group {
	e := errs(rs, false)
	c := countsOf(rs)
	g := Group{N: len(rs), C: c, Miss: c[JMiss], Acc: AccV2(c), Mean: mean(e), SD: sd(e)}
	g.UR = g.SD * 10
	if len(rs) > 0 {
		g.MissRate = float64(c[JMiss]) / float64(len(rs))
	} else {
		g.MissRate = math.NaN()
	}
	return g
}

func filter(rs []Hit, f func(Hit) bool) []Hit {
	var out []Hit
	for _, r := range rs {
		if f(r) {
			out = append(out, r)
		}
	}
	return out
}

// Analyze does the recount and all the statistics.
func Analyze(m *beatmap.Map, rp *osr.Replay) *Result {
	sim := Simulate(m, rp)
	m = sim.Map
	res := sim.Hits
	heads := filter(res, func(h Hit) bool { return !h.Tail })
	out := &Result{Version: Version, Windows: sim.W, Rate: sim.Rate, OddWindows: sim.mods.odd}
	lns := 0
	for _, n := range m.Notes {
		if n.LN {
			lns++
		}
	}
	out.Map = MapInfo{Title: m.Title, Artist: m.Artist, Version: m.Version, Creator: m.Creator, Keys: m.Keys, OD: m.OD,
		BeatmapID: m.BeatmapID, SetID: m.SetID, Notes: len(m.Notes), LNs: lns}
	c := Counts{rp.CMax, rp.C300, rp.C200, rp.C100, rp.C50, rp.CMiss}
	out.ReplayCounts = c
	out.Stars = Stars(m, sim.mods.starRate)
	mult := ppMult(rp.Mods)
	out.PP = PP(out.Stars, PPAcc(c), c.Total(), mult)
	out.MaxPP = PP(out.Stars, 1, c.Total(), mult)
	out.PPLosses = ppLosses(c, out.MaxPP)
	c[J300], c[JMiss] = c[J300]+c[JMiss], 0
	out.NoMissPP = PP(out.Stars, PPAcc(c), c.Total(), mult)
	out.SimCounts = countsOf(res)
	out.All = group(res)
	if c := out.All.C; c[J300] > 0 {
		out.MaxTo300 = float64(c[JMax]) / float64(c[J300])
	}
	if len(heads) == 0 {
		return out
	}

	// sections of ~10 s
	T0 := heads[0].T
	T1 := math.Inf(-1)
	for _, r := range res {
		T1 = math.Max(T1, r.T)
	}
	dur := math.Max(1, T1-T0)
	out.DurationMS = dur / sim.Rate
	nSeg := segCount(dur)
	segLen := dur / float64(nSeg)
	for s := 0; s < nSeg; s++ {
		a := T0 + float64(s)*segLen
		b := a + segLen
		last := s == nSeg-1
		rs := filter(res, func(r Hit) bool { return r.T >= a && (last && r.T <= b || !last && r.T < b) })
		hs := filter(rs, func(r Hit) bool { return !r.Tail })
		out.Segments = append(out.Segments, Segment{A: a, B: b, NPS: float64(len(hs)) / (segLen / 1000) * sim.Rate, Group: group(rs)})
	}
	for _, r := range res {
		if r.J == JMiss {
			out.Misses = append(out.Misses, MissMark{r.T, r.Col, r.Tail})
		}
	}

	// columns
	for k := 0; k < m.Keys; k++ {
		rs := filter(res, func(r Hit) bool { return r.Col == k })
		hs := filter(rs, func(r Hit) bool { return !r.Tail && r.Err != nil })
		late := 0
		for _, h := range hs {
			if *h.Err > 0 {
				late++
			}
		}
		ls := math.NaN()
		if len(hs) > 0 {
			ls = float64(late) / float64(len(hs))
		}
		out.Columns = append(out.Columns, Column{Col: k + 1, LateShare: ls, Group: group(rs)})
	}

	// chords
	byT := map[float64][]Hit{}
	var order []float64
	for _, h := range heads {
		if _, ok := byT[h.T]; !ok {
			order = append(order, h.T)
		}
		byT[h.T] = append(byT[h.T], h)
	}
	chords := map[int][]Hit{}
	for _, t := range order {
		v := byT[t]
		sz := len(v)
		if sz > 3 {
			sz = 3
		}
		chords[sz] = append(chords[sz], v...)
	}
	for sz := 1; sz <= 3; sz++ {
		out.Chords = append(out.Chords, Chord{Size: sz, Group: group(chords[sz])})
	}

	// taps and hold notes
	taps := filter(heads, func(h Hit) bool { return !h.LN })
	lnHeads := filter(heads, func(h Hit) bool { return h.LN })
	lnTails := filter(res, func(h Hit) bool { return h.Tail })
	out.Types = Types{Tap: group(taps), LNHead: group(lnHeads), LNTail: group(lnTails)}
	te := errs(lnTails, true)
	out.Types.LNTail.Mean, out.Types.LNTail.SD = mean(te), sd(te)
	out.Types.LNTail.UR = out.Types.LNTail.SD * 10

	// how long ordinary notes are held
	var hd []float64
	for _, h := range taps {
		if h.Hold != nil && *h.Hold < 2000 {
			hd = append(hd, *h.Hold)
		}
	}
	sort.Float64s(hd)
	q := func(p float64) float64 {
		if len(hd) == 0 {
			return math.NaN()
		}
		i := int(math.Floor(p * float64(len(hd))))
		if i > len(hd)-1 {
			i = len(hd) - 1
		}
		return hd[i]
	}
	out.Hold = HoldStats{N: len(hd), Median: q(0.5), P10: q(0.1), P90: q(0.9)}
	bins := []float64{0, 30, 50, 70, 90, 110, 140, 180, 250, math.Inf(1)}
	for b := 0; b < len(bins)-1; b++ {
		n := 0
		for _, x := range hd {
			if x >= bins[b] && x < bins[b+1] {
				n++
			}
		}
		out.Hold.Hist = append(out.Hold.Hist, HoldBin{bins[b], bins[b+1], n})
	}

	// distribution of the error
	he := errs(heads, false)
	for e := -160.0; e < 160; e += 8 {
		n := 0
		for _, x := range he {
			if x >= e && x < e+8 {
				n++
			}
		}
		out.ErrHist = append(out.ErrHist, ErrBin{e, n})
	}

	// dense and light sections
	np := make([]float64, len(out.Segments))
	for i, s := range out.Segments {
		np[i] = s.NPS
	}
	sort.Float64s(np)
	med := np[len(np)/2]
	segOf := func(t float64) *Segment {
		for i := range out.Segments {
			if t >= out.Segments[i].A && t <= out.Segments[i].B {
				return &out.Segments[i]
			}
		}
		return nil
	}
	dense := filter(res, func(r Hit) bool { s := segOf(r.T); return s != nil && s.NPS > med })
	light := filter(res, func(r Hit) bool { s := segOf(r.T); return s != nil && s.NPS <= med })
	out.Density = Density{MedNPS: med, Dense: group(dense), Light: group(light)}

	out.Hits, out.Extra = records(m, sim)
	out.Presses = sim.Holds
	out.Patterns = ByPattern(out.Hits)
	out.Causes = ByCause(out.Hits)
	out.Course = courseAcc(out.Hits, float64(out.Map.LNs) >= LNShare*float64(out.Map.Notes), sim.mods.oneLN)
	out.Collapses = collapses(out.Hits, sim.Rate)
	out.CenteredAcc = centeredAcc(out.Hits, sim.W, out.All.Mean)
	for _, s := range sim.Stray {
		out.Stray += len(s)
	}

	return out
}
