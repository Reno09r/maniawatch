package web

import (
	"github.com/Reno09r/maniawatch/internal/prism"
	"math"
	"sort"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/store"
)

const (
	profileScores = 60  // how many latest scores the profile is built from
	bucketMin     = 300 // notes in a density bar, with fewer the accuracy is chance
)

type CurvePt struct {
	NPS, N   int
	Acc      float64
	MissRate float64
}

// Profile is how the player plays on average, over the latest scores on one number of keys.
type Profile struct {
	Scores, Keys int
	All          analysis.Group
	Curve        []CurvePt
	Line         prismLine // see lineOf
	Columns      []analysis.Column
	Patterns     []analysis.Named
	Causes       []analysis.CauseCount
	Comfort      int // the highest density where accuracy is still 90% or more; 0 means none
}

// curveOf is accuracy by density, over map sections.
func curveOf(rs []*analysis.Result) []CurvePt {
	type sum struct{ acc, n, miss float64 }
	by := map[int]*sum{}
	for _, r := range rs {
		if r.OddWindows { // with EZ or HR the same density gives a different accuracy
			continue
		}
		for _, g := range r.Segments {
			if g.N == 0 {
				continue
			}
			k := int(g.NPS)
			if by[k] == nil {
				by[k] = &sum{}
			}
			by[k].acc += g.Acc * float64(g.N)
			by[k].n += float64(g.N)
			by[k].miss += float64(g.Miss)
		}
	}
	var out []CurvePt
	for k, v := range by {
		if v.n >= bucketMin {
			out = append(out, CurvePt{k, int(v.n), v.acc / v.n, v.miss / v.n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NPS < out[j].NPS })
	return out
}

func BuildProfile(rs []*analysis.Result, keys int) Profile {
	p := Profile{Scores: len(rs), Keys: keys, Curve: curveOf(rs)}
	var recs []analysis.HitRec
	for _, r := range rs {
		recs = append(recs, r.Hits...)
	}
	p.All = analysis.Sum(recs)
	p.Columns = analysis.ByColumn(recs, keys)
	p.Patterns = analysis.ByPattern(recs)
	p.Causes = analysis.ByCause(recs)
	for _, c := range p.Curve {
		if c.Acc >= 90 {
			p.Comfort = c.NPS + 1
		}
	}
	return p
}

// weakest is the pattern with the lowest accuracy, 0 if there is too little data.
func (p Profile) weakest() analysis.Named {
	var w analysis.Named
	for _, x := range p.Patterns {
		if x.N >= bucketMin && x.ID != analysis.PCalm && (w.N == 0 || x.Acc < w.Acc) {
			w = x
		}
	}
	return w
}

// predict is the expected accuracy on a map from the density curve. ok=false if more than
// a tenth of the map is denser or sparser than anything the player has played.
func predict(curve []CurvePt, m analysis.MapProfile) (acc float64, ok bool) {
	by := map[int]float64{}
	for _, c := range curve {
		by[c.NPS] = c.Acc
	}
	n, out := 0.0, 0.0
	for _, s := range m.Segs {
		a, has := by[int(s.NPS)]
		if !has {
			out += float64(s.N)
			continue
		}
		acc += a * float64(s.N)
		n += float64(s.N)
	}
	if n == 0 || out > 0.1*(n+out) {
		return 0, false
	}
	return acc / n, true
}

// prismLine is accuracy against how hard maps are by Prism: a straight line through the latest scores.
type prismLine struct {
	At0, Slope float64
	N          int     // maps it is drawn through, 0 if there are too few for a line
	Hardest    float64 // the hardest map among them; what lies beyond is unknown. 0 if Prism rates none of the maps
}

const lineMin = 10 // maps

// lineOf takes the latest score on each map, without mods, because the library is rated without them.
func lineOf(scores []store.Score, lib map[string]analysis.MapProfile) prismLine {
	var ln prismLine
	var x, y []float64
	seen := map[string]bool{}
	for _, sc := range scores {
		if v := lib[sc.BeatmapMD5].Prism[prism.Overall]; v > 0 && sc.Mods == "" && !seen[sc.BeatmapMD5] {
			seen[sc.BeatmapMD5] = true
			x, y = append(x, v), append(y, sc.Acc)
			ln.Hardest = max(ln.Hardest, v)
		}
	}
	if len(x) < lineMin {
		return ln
	}
	mx, my := analysis.Estimate(x).Mean, analysis.Estimate(y).Mean
	xy, xx := 0.0, 0.0
	for i := range x {
		xy += (x[i] - mx) * (y[i] - my)
		xx += (x[i] - mx) * (x[i] - mx)
	}
	if xy < 0 { // otherwise harder maps go no worse, and the line says nothing about difficulty
		ln.Slope, ln.N = xy/xx, len(x)
		ln.At0 = my - ln.Slope*mx
	}
	return ln
}

// expect is the accuracy to expect on a map: by Prism where it rates the map and there are enough scores, otherwise by density.
// ok=false if the map is beyond what the player has played.
func (p Profile) expect(m analysis.MapProfile) (acc float64, ok bool) {
	x := m.Prism[prism.Overall]
	if x > 0 && p.Line.Hardest > 0 && x > p.Line.Hardest {
		return 0, false
	}
	if x > 0 && p.Line.N > 0 {
		return math.Min(100, p.Line.At0+p.Line.Slope*x), true
	}
	return predict(p.Curve, m)
}

// latest is the scores that Results gives the analyses of, in the same order.
func latest(scores []store.Score, keys, n int) (out []store.Score) {
	for _, sc := range scores {
		if sc.Status == "ok" && sc.Keys == keys && len(out) < n {
			out = append(out, sc)
		}
	}
	return out
}

// since is how many of the analysed scores were played after a moment. keys=0 means any.
func since(scores []store.Score, keys int, at time.Time) (n int) {
	for _, sc := range scores {
		if sc.Status == "ok" && (keys == 0 || sc.Keys == keys) && sc.Played.After(at) {
			n++
		}
	}
	return n
}

func profiles(lib []store.Map) map[string]analysis.MapProfile {
	out := map[string]analysis.MapProfile{}
	for _, m := range lib {
		out[m.MD5] = m.Profile
	}
	return out
}

type Pick struct {
	store.Map
	Pred  float64
	Share float64 // how much of what is to be trained the map has
	PP    float64 // if played at the accuracy Pred
}

// Funnel is how many maps each step of the selection dropped, for the explanation on the page.
type Funnel struct {
	Lib, Played, Unknown, Easy, Hard, Fit int
	From, To                              float64 // suitable predicted accuracy
	Usual                                 float64 // average share of the weak pattern in the maps that fit
	EasyStar, HardStar                    float64 // stars of the maps that fit, without the outer tenths
}

// patternShare is the share of a pattern in the notes of a map.
func patternShare(id int) func(store.Map) float64 {
	return func(m store.Map) float64 { return float64(m.Profile.Types[id]) / math.Max(1, float64(m.Notes)) }
}

// picks chooses unplayed maps slightly harder than usual, those with the largest share first.
func picks(p Profile, lib []store.Map, played map[string]bool, share func(store.Map) float64) ([]Pick, Funnel) {
	f := Funnel{Lib: len(lib), From: p.All.Acc - 4, To: p.All.Acc - 0.5}
	// PP has its own accuracy where MAX is worth more. Take the player's usual ratio of the two accuracies.
	ratio := analysis.PPAcc(p.All.C) / p.All.Acc
	var all []Pick
	for _, m := range lib {
		pred, ok := p.expect(m.Profile)
		switch {
		case played[m.MD5]:
			f.Played++
		case !ok:
			f.Unknown++
		case pred > f.To:
			f.Easy++
		case pred < f.From:
			f.Hard++
		default:
			f.Fit++
			x := share(m)
			f.Usual += x
			pp := analysis.PP(m.Profile.Stars, math.Min(1, pred*ratio), m.Notes+m.Profile.LNs, 1)
			all = append(all, Pick{m, pred, x, pp})
		}
	}
	f.Usual /= math.Max(1, float64(f.Fit))
	if len(all) > 0 {
		sort.Slice(all, func(i, j int) bool { return all[i].Profile.Stars < all[j].Profile.Stars })
		f.EasyStar, f.HardStar = all[len(all)/10].Profile.Stars, all[len(all)*9/10].Profile.Stars
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Share > all[j].Share })
	seen := map[string]bool{}
	var out []Pick
	for _, x := range all {
		if k := x.Artist + "\x00" + x.Title; !seen[k] && len(out) < 12 {
			seen[k] = true
			out = append(out, x)
		}
	}
	return out, f
}

// predictError is the prediction error on played maps that covers 80% of them, only for maps without mods.
// Each map is predicted from the scores on the others. NaN with fewer than ten maps. scores go with rs, see latest.
func predictError(rs []*analysis.Result, scores []store.Score, lib []store.Map) float64 {
	prof := profiles(lib)
	seen := map[string]bool{}
	var errs []float64
	for i, r := range rs {
		id := scores[i].BeatmapMD5
		if _, ok := prof[id]; !ok || seen[id] || scores[i].Mods != "" {
			continue
		}
		seen[id] = true
		var rest []*analysis.Result
		var others []store.Score
		for j := range rs {
			if scores[j].BeatmapMD5 != id {
				rest, others = append(rest, rs[j]), append(others, scores[j])
			}
		}
		if pred, ok := (Profile{Curve: curveOf(rest), Line: lineOf(others, prof)}).expect(prof[id]); ok {
			errs = append(errs, math.Abs(pred-r.All.Acc))
		}
	}
	if len(errs) < 10 {
		return math.NaN()
	}
	sort.Float64s(errs)
	return errs[len(errs)*8/10]
}

// Attempts is a map played and all attempts on it, newest first.
type Attempts struct {
	Last, Best store.Score
	PP         float64 // the best result by PP, not always the most accurate one
	N          int
	Delta      float64 // the latest attempt against the first, NaN if there is only one
	All        []store.Score
}

// byMap groups analysed scores (newest first) by map, different mods are kept apart.
func byMap(scores []store.Score) []Attempts {
	type key struct {
		md5  string
		mods string
	}
	idx := map[key]int{}
	var out []Attempts
	for _, sc := range scores {
		if sc.Status != "ok" || math.IsNaN(sc.Acc) {
			continue
		}
		k := key{sc.BeatmapMD5, sc.Mods}
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, Attempts{Last: sc, Best: sc})
		}
		a := &out[i]
		a.N++
		a.All = append(a.All, sc)
		a.PP = math.Max(a.PP, sc.PP)
		if sc.Acc > a.Best.Acc {
			a.Best = sc
		}
	}
	for i := range out {
		a := &out[i]
		a.Delta = math.NaN()
		if a.N > 1 {
			a.Delta = a.Last.Acc - a.All[a.N-1].Acc
		}
	}
	return out
}

// Mark is how a score differs from past attempts on the same map.
type Mark struct {
	Delta float64 // against the previous attempt, NaN if there was none
	Best  bool    // the best of several attempts
}

func marks(maps []Attempts) map[string]Mark {
	out := map[string]Mark{}
	for _, a := range maps {
		for i, sc := range a.All {
			m := Mark{Delta: math.NaN(), Best: a.N > 1 && sc.ID == a.Best.ID}
			if i+1 < a.N {
				m.Delta = sc.Acc - a.All[i+1].Acc
			}
			out[sc.ID] = m
		}
	}
	return out
}
