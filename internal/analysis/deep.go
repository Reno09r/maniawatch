package analysis

import (
	"math"
	"slices"
	"sort"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/prism"
)

// HitRec is one hit in a saved analysis. Err = NaN if there was no press
// (a pointer will not do: gob loses a pointer to zero).
type HitRec struct {
	T, End, Err float64 // End is the end of the hold note, set on the head only
	Col, J      int
	Tail        bool
	Pattern     int // PNone for tails
	Cause       int // CNone unless it is a miss
}

// Pattern types, exactly one per note.
const (
	PNone = iota
	PTrill
	PJack
	PUnderLN
	PChordStream
	PStream
	PCalm
	PChordTrill // the numbers are stored in the database, so new types go only at the end
	PBracket
	nPatterns
)

// PatternOrder is the order in which the types are checked and shown.
var PatternOrder = []int{PTrill, PBracket, PChordTrill, PJack, PUnderLN, PChordStream, PStream, PCalm}

var PatternNames = [nPatterns]lang.Text{{}, {EN: "trills", RU: "трели"}, {EN: "jacks", RU: "джеки"}, {EN: "notes under a hold", RU: "ноты под лонг-нотой"}, {EN: "chordstream", RU: "аккорды в потоке"}, {EN: "streams", RU: "стримы"},
	{EN: "calm sections", RU: "спокойные места"}, {EN: "chordtrills", RU: "аккордовые трели"}, {EN: "brackets", RU: "брекеты"}}
var PatternHints = [nPatterns]lang.Text{{},
	{EN: "two columns in turn, notes closer than 160 ms", RU: "две колонки по очереди, ноты ближе 160 мс"},
	{EN: "the same column again within 200 ms", RU: "та же колонка подряд, до 200 мс"},
	{EN: "the same hand is holding a note", RU: "та же рука держит лонг-ноту"},
	{EN: "two or more presses at once, neighbours closer than 160 ms", RU: "два и больше нажатий сразу, соседние ближе 160 мс"},
	{EN: "single notes closer than 160 ms", RU: "одиночные ноты ближе 160 мс"},
	{EN: "everything else", RU: "всё остальное"},
	{EN: "the same two chords in turn, rows closer than 160 ms", RU: "два одних и тех же аккорда по очереди, ряды ближе 160 мс"},
	{EN: "two or more trills at once in a flow of chords, rows closer than 160 ms", RU: "две трели и больше сразу в потоке аккордов, ряды ближе 160 мс"}}

// Causes of misses.
const (
	CNone = iota
	CNoPress
	CEarly
	CLate
	CWrongCol
	CTailEarly
	CTailLate
	CTailLost
	nCauses
)

var CauseNames = [nCauses]lang.Text{{}, {EN: "no press", RU: "не нажал"}, {EN: "pressed too early", RU: "нажал слишком рано"}, {EN: "pressed too late", RU: "нажал слишком поздно"},
	{EN: "probably hit the neighbouring column", RU: "похоже, нажал соседнюю колонку"}, {EN: "released the hold too early", RU: "рано отпустил лонг-ноту"}, {EN: "held for too long", RU: "передержал лонг-ноту"}, {EN: "did not hold the note", RU: "не держал лонг-ноту"}}

const (
	jackGap   = 200.0 // ms of real time
	streamGap = 160.0
	strayMax  = 350.0 // a stray press further away than this is not linked to a miss
)

// handOf: -1 left, 1 right, 0 the middle column.
func handOf(col, keys int) int {
	switch half := keys / 2; {
	case col < half:
		return -1
	case col >= keys-half:
		return 1
	}
	return 0
}

// chordTrills finds chords alternating for at least four rows (A-B-A-B): a column repeats every other row
// and is absent from the row in between. Definitions from the osu! wiki: a chordtrill is exactly two chords in turn;
// brackets are two or more trills at once in a flow of chords while the other columns change. A finger alternating
// with its two neighbours (2 against 1 and 3) is always a bracket.
func chordTrills(notes []beatmap.Note, rows [][2]int, keys int, gap func(int) float64) []int {
	const loose, exact, shape = 1, 2, 3 // which one wins if a note belongs to several groups of four rows
	rank := make([]int, len(notes))
	size := func(row int) int { return rows[row][1] - rows[row][0] }
	find := func(row, col int) int {
		for n := rows[row][0]; n < rows[row][1]; n++ {
			if notes[n].Col == col {
				return n
			}
		}
		return -1
	}
	for i := 0; i+3 < len(rows); i++ {
		if gap(i+1) > streamGap || gap(i+2) > streamGap || gap(i+3) > streamGap {
			continue
		}
		side := make([]int, keys) // 1 is a column of the first chord, 2 of the second
		var full, cols [2]int     // notes in the larger of the two rows, and how many of them alternate
		var marked []int
		for s := 0; s < 2; s++ {
			for n := rows[i+s][0]; n < rows[i+s][1]; n++ {
				c := notes[n].Col
				again := find(i+s+2, c)
				if again < 0 || find(i+s+1, c) >= 0 || notes[n].LN && notes[n].End > notes[rows[i+s+1][0]].T {
					continue
				}
				side[c] = s + 1
				marked = append(marked, n, again)
				cols[s]++
			}
			full[s] = max(size(i+s), size(i+s+2))
		}
		if min(cols[0], cols[1]) < 1 || cols[0]+cols[1] < 3 {
			continue
		}
		kind := 0
		if cols == full {
			kind = exact
		} else if min(cols[0], cols[1]) >= 2 {
			kind = loose
		}
		for a := 0; a+2 < keys; a++ {
			for c := a + 2; c < keys; c++ {
				if side[a] > 0 && side[a] == side[c] && handOf(a, keys) != 0 && handOf(a, keys) == handOf(c, keys) && slices.Contains(side[a+1:c], 3-side[a]) {
					kind = shape
				}
			}
		}
		for _, n := range marked {
			rank[n] = max(rank[n], kind)
		}
	}
	for n, r := range rank {
		rank[n] = [...]int{PNone, PBracket, PChordTrill, PBracket}[r]
	}
	return rank
}

// Patterns gives the pattern type of every note of the map (notes are sorted by time).
func Patterns(notes []beatmap.Note, keys int, rate float64) []int {
	var rows [][2]int // the first note of the row and the one after its last
	for i := range notes {
		if i > 0 && notes[i].T == notes[i-1].T {
			rows[len(rows)-1][1] = i + 1
			continue
		}
		rows = append(rows, [2]int{i, i + 1})
	}
	out := make([]int, len(notes))
	lastSame := make([]float64, keys)
	held := make([]float64, keys) // until when the column is taken by a hold note
	for k := range lastSame {
		lastSame[k], held[k] = math.Inf(-1), math.Inf(-1)
	}
	gap := func(i int) float64 { // between rows i-1 and i
		if i <= 0 || i >= len(rows) {
			return math.Inf(1)
		}
		return (notes[rows[i][0]].T - notes[rows[i-1][0]].T) / rate
	}
	single := func(i int) int { // the column of a single note, or -1
		if i < 0 || i >= len(rows) || rows[i][1]-rows[i][0] != 1 {
			return -1
		}
		return notes[rows[i][0]].Col
	}
	chords := chordTrills(notes, rows, keys, gap)
	lastRow := make([]int, keys) // row number of the previous note in the column, from one
	for i, r := range rows {
		near := math.Min(gap(i), gap(i+1)) <= streamGap
		c := single(i)
		alt := func(j, k int) bool { return c >= 0 && single(j) >= 0 && single(j) != c && single(k) == c }
		trill := alt(i-1, i-2) && gap(i) <= streamGap && gap(i-1) <= streamGap ||
			alt(i+1, i+2) && gap(i+1) <= streamGap && gap(i+2) <= streamGap
		for n := r[0]; n < r[1]; n++ {
			nt := notes[n]
			jack := (nt.T-lastSame[nt.Col])/rate <= jackGap
			under := false
			for k, end := range held {
				if k != nt.Col && end > nt.T && handOf(k, keys) == handOf(nt.Col, keys) {
					under = true
				}
			}
			switch {
			case trill:
				out[n] = PTrill
			case chords[n] != PNone && !(jack && lastRow[nt.Col] == i): // a repeat from the neighbouring row is a jack after all
				out[n] = chords[n]
			case jack:
				out[n] = PJack
			case under:
				out[n] = PUnderLN
			case r[1]-r[0] > 1 && near:
				out[n] = PChordStream
			case near:
				out[n] = PStream
			default:
				out[n] = PCalm
			}
		}
		for n := r[0]; n < r[1]; n++ {
			lastRow[notes[n].Col] = i + 1
			lastSame[notes[n].Col] = math.Max(notes[n].T, notes[n].End)
			if notes[n].LN {
				held[notes[n].Col] = notes[n].End
			}
		}
	}
	return out
}

// records turns the recount into its saved form: patterns and causes of misses.
// extra is presses by column that neither a note nor a miss nearby explains.
func records(m *beatmap.Map, sim SimResult) (out []HitRec, extra []int) {
	pat := Patterns(m.Notes, m.Keys, sim.Rate)
	stray := make([][]float64, len(sim.Stray))
	for k := range stray {
		stray[k] = append([]float64(nil), sim.Stray[k]...)
	}
	// take claims the stray press nearest to t within [t-before, t+after]
	take := func(col int, t, before, after float64) (float64, bool) {
		best, bd := -1, math.Inf(1)
		for i, p := range stray[col] {
			if d := p - t; d >= -before && d <= after && math.Abs(d) < bd {
				best, bd = i, math.Abs(d)
			}
		}
		if best < 0 {
			return 0, false
		}
		d := stray[col][best] - t
		stray[col] = append(stray[col][:best], stray[col][best+1:]...)
		return d, true
	}
	out = make([]HitRec, 0, len(sim.Hits))
	ni := 0
	for _, h := range sim.Hits {
		r := HitRec{T: h.T, Err: math.NaN(), Col: h.Col, J: h.J, Tail: h.Tail}
		if h.Err != nil {
			r.Err = *h.Err
		}
		if !h.Tail {
			if m.Notes[ni].LN {
				r.End = m.Notes[ni].End
			}
			r.Pattern = pat[ni]
			ni++
		}
		if h.J == JMiss {
			switch {
			case h.Tail && h.Err == nil:
				r.Cause = CTailLost
			case h.Tail && r.Err < 0:
				r.Cause = CTailEarly
			case h.Tail:
				r.Cause = CTailLate
			case h.LN && h.Err != nil && sim.mods.oneLN:
				r.Cause = CTailLost // pressed in time but did not hold to the end
			case h.Err != nil:
				r.Cause = CEarly
			default:
				far := strayMax * sim.Rate
				r.Cause = CNoPress
				if d, ok := take(h.Col, h.T, far, far); ok {
					r.Cause = CLate
					if d < 0 {
						r.Cause = CEarly
					}
					break
				}
				near := sim.W[J50] * sim.Rate
				for _, k := range []int{h.Col - 1, h.Col + 1} {
					if k < 0 || k >= m.Keys {
						continue
					}
					if _, ok := take(k, h.T, near, near); ok {
						r.Cause = CWrongCol
						break
					}
				}
			}
		}
		out = append(out, r)
	}
	for _, s := range stray {
		extra = append(extra, len(s))
	}
	return out, extra
}

// Sum is a summary of saved hits; the error is taken from heads.
func Sum(rs []HitRec) Group {
	var c Counts
	var e []float64
	for _, r := range rs {
		c[r.J]++
		if !r.Tail && !math.IsNaN(r.Err) {
			e = append(e, r.Err)
		}
	}
	g := Group{N: len(rs), C: c, Miss: c[JMiss], Acc: AccV2(c), Mean: mean(e), SD: sd(e), MissRate: math.NaN()}
	g.UR = g.SD * 10
	if len(rs) > 0 {
		g.MissRate = float64(g.Miss) / float64(len(rs))
	}
	return g
}

// Named is a summary with the number of a pattern or a hand.
type Named struct {
	ID int
	Group
}

type CauseCount struct{ ID, N int }

// ByPattern is a summary by pattern, empty ones are skipped.
func ByPattern(rs []HitRec) []Named {
	by := make([][]HitRec, nPatterns)
	for _, r := range rs {
		by[r.Pattern] = append(by[r.Pattern], r)
	}
	var out []Named
	for _, p := range PatternOrder {
		if len(by[p]) > 0 {
			out = append(out, Named{p, Sum(by[p])})
		}
	}
	return out
}

// ByColumn is a summary by column.
func ByColumn(rs []HitRec, keys int) []Column {
	by := make([][]HitRec, keys)
	for _, r := range rs {
		by[r.Col] = append(by[r.Col], r)
	}
	out := make([]Column, keys)
	for k := range by {
		late, n := 0, 0
		for _, r := range by[k] {
			if !r.Tail && !math.IsNaN(r.Err) {
				n++
				if r.Err > 0 {
					late++
				}
			}
		}
		ls := math.NaN()
		if n > 0 {
			ls = float64(late) / float64(n)
		}
		out[k] = Column{Col: k + 1, LateShare: ls, Group: Sum(by[k])}
	}
	return out
}

// ByCause is the causes of misses, most frequent first.
func ByCause(rs []HitRec) []CauseCount {
	var n [nCauses]int
	for _, r := range rs {
		n[r.Cause]++
	}
	var out []CauseCount
	for c := CNone + 1; c < nCauses; c++ {
		if n[c] > 0 {
			out = append(out, CauseCount{c, n[c]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].N > out[j].N })
	return out
}

// Collapse is three or more misses in a row with gaps of up to a second.
type Collapse struct {
	A, B float64
	N    int
}

func collapses(rs []HitRec, rate float64) []Collapse {
	var out []Collapse
	var cur Collapse
	flush := func() {
		if cur.N >= 3 {
			out = append(out, cur)
		}
	}
	for _, r := range rs {
		if r.J != JMiss {
			continue
		}
		if cur.N > 0 && (r.T-cur.B)/rate <= 1000 {
			cur.B = r.T
			cur.N++
			continue
		}
		flush()
		cur = Collapse{r.T, r.T, 1}
	}
	flush()
	return out
}

// centeredAcc is the accuracy if the average hit error were zero. Tails are left alone.
func centeredAcc(rs []HitRec, w Windows, shift float64) float64 {
	var c Counts
	for _, r := range rs {
		if r.Tail || math.IsNaN(r.Err) {
			c[r.J]++
			continue
		}
		c[judge(r.Err-shift, w, 1)]++
	}
	return AccV2(c)
}

// MapProfile is what a map is made of: density by section and patterns.
type MapProfile struct {
	Segs       []MapSeg
	Peak, Avg  float64
	DurationMS float64
	Types      [nPatterns]int // notes of each type. When the number of types changes, rename the field: gob cannot read an array of another length
	LNs        int
	Stars      float64
	Skill      [nSkills]float64 // see skillsOf
	Prism      prism.Values     // see prism.OfMap; the scanner fills it in, it needs the text of the map
}

type MapSeg struct {
	NPS float64
	N   int
}

// segCount is how many sections of ~10 seconds a map of length dur is cut into.
func segCount(dur float64) int {
	return int(math.Max(6, math.Min(40, math.Floor(dur/10000+0.5))))
}

// ProfileMap builds the profile of a map without a replay; the sections are the same as in a score analysis.
func ProfileMap(m *beatmap.Map) MapProfile {
	var p MapProfile
	if len(m.Notes) == 0 || m.Keys < 1 {
		return p
	}
	t0, t1 := m.Notes[0].T, m.Notes[0].T
	for _, n := range m.Notes {
		t1 = math.Max(t1, math.Max(n.T, n.End))
		if n.LN {
			p.LNs++
		}
	}
	dur := math.Max(1, t1-t0)
	p.DurationMS = dur
	p.Stars = Stars(m, 1)
	p.Segs = make([]MapSeg, segCount(dur))
	segLen := dur / float64(len(p.Segs))
	for _, n := range m.Notes {
		p.Segs[min(int((n.T-t0)/segLen), len(p.Segs)-1)].N++
	}
	for i := range p.Segs {
		p.Segs[i].NPS = float64(p.Segs[i].N) / (segLen / 1000)
		p.Peak = math.Max(p.Peak, p.Segs[i].NPS)
	}
	p.Avg = float64(len(m.Notes)) / (dur / 1000)
	for _, x := range Patterns(m.Notes, m.Keys, 1) {
		p.Types[x]++
	}
	p.Skill = skillsOf(m.Notes, p)
	return p
}

// deepSummary is the findings on patterns, causes of misses and collapses.
func deepSummary(r *Result, l lang.Lang) []string {
	var out []string
	worst := Named{}
	for _, p := range r.Patterns {
		if p.N >= 30 && r.All.Acc-p.Acc >= 2 && (worst.N == 0 || p.Acc < worst.Acc) {
			worst = p
		}
	}
	if worst.N > 0 {
		out = append(out, l.T("Hardest for you: %s, %s%% over %d notes against %s%% overall.", "Труднее всего даются %s: %s%% на %d нотах при общей точности %s%%.", l.Of(PatternNames[worst.ID]), l.Num(worst.Acc), worst.N, l.Num(r.All.Acc)))
	}
	if len(r.Causes) > 0 && r.All.Miss >= 5 {
		if c := r.Causes[0]; float64(c.N) >= 0.4*float64(r.All.Miss) {
			out = append(out, l.T("Main cause of misses: %s (%d of %d).", "Главная причина миссов: %s (%d из %d).", l.Of(CauseNames[c.ID]), c.N, r.All.Miss))
		}
	}
	if len(r.Collapses) > 0 {
		n, worst := 0, r.Collapses[0]
		for _, c := range r.Collapses {
			n += c.N
			if c.N > worst.N {
				worst = c
			}
		}
		if float64(n) >= 0.4*float64(r.All.Miss) {
			out = append(out, l.T("Misses come in bunches: %d of %d fell in collapses, the biggest at %s (%s).", "Миссы идут пачками: %d из %d пришлись на обвалы, самый большой на %s (%s).", n, r.All.Miss, FmtT(worst.A), l.Misses(worst.N)))
		}
	}
	if gain := r.CenteredAcc - r.All.Acc; math.Abs(r.All.Mean) >= 4 && gain >= 0.3 {
		out = append(out, l.T("Without the average shift of %+d ms the same presses would give about %s%%.", "Если убрать средний сдвиг %+d мс, с теми же нажатиями вышло бы около %s%%.", round(r.All.Mean), l.Num(r.CenteredAcc)))
	}
	return out
}
