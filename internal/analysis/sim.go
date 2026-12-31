// Package analysis recounts the hits from a replay and a map the way the game does
// and gathers the statistics for the breakdown.
package analysis

import (
	"math"
	"sort"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

// Judgements in order: MAX, 300, 200, 100, 50, miss.
const (
	JMax = iota
	J300
	J200
	J100
	J50
	JMiss
	nJ
)

var JudgeNames = [nJ]string{"MAX", "300", "200", "100", "50", "miss"}

// lazer windows: values for OD 0, 5, 10
var ranges = [nJ][3]float64{
	{22.4, 19.4, 13.9}, {64, 49, 34}, {97, 82, 67},
	{127, 112, 97}, {151, 136, 121}, {188, 173, 158},
}

func diffRange(od float64, r [3]float64) float64 {
	a, b, c := r[0], r[1], r[2]
	switch {
	case od > 5:
		return b + (c-b)*(od-5)/5
	case od < 5:
		return b - (b-a)*(5-od)/5
	}
	return b
}

// Windows is the half-width of the window for each judgement, ms.
type Windows [nJ]float64

// windowsFor is the windows in map time: with DT the music is faster, so they are 1.5 times wider.
func windowsFor(od float64, p play) Windows {
	od = float64(float32(od)) // the game stores OD this way, and rounding sometimes depends on it
	mult := p.winRate / p.diff
	var w Windows
	for k := range ranges {
		x := diffRange(od, ranges[k])
		if p.classic {
			x = [nJ]float64{16, 34, 67, 97, 121, 158}[k]
			if k != JMax {
				x += 3 * math.Max(0, math.Min(10, 10-od))
			}
		}
		w[k] = math.Floor(x*mult) + 0.5
	}
	return w
}

func judge(err float64, w Windows, scale float64) int {
	a := math.Abs(err) / scale
	for k := JMax; k <= J50; k++ {
		if a <= w[k] {
			return k
		}
	}
	return JMiss
}

// Hit is the result of one note (a head) or of a hold note's tail.
type Hit struct {
	T     float64  `json:"t"`
	Col   int      `json:"col"`
	Err   *float64 `json:"err,omitempty"` // ms, + means late
	J     int      `json:"j"`
	LN    bool     `json:"ln,omitempty"`
	Tail  bool     `json:"tail,omitempty"`
	Hold  *float64 `json:"hold,omitempty"` // how long an ordinary note was held, ms
	press *[2]float64
}

func fp(v float64) *float64 { return &v }

// judgeStableLN is a hold note judgement in stable: a single one, by the press and the sum of press and release errors.
func judgeStableLN(press, release float64, w Windows) int {
	press, sum := math.Abs(press), math.Abs(press)+math.Abs(release)
	for j, k := range [...]float64{JMax: 1.2, J300: 1.1, J200: 1, J100: 1} {
		if x := math.Floor(w[j]) * k; press <= x && sum <= 2*x {
			return j
		}
	}
	return J50
}

type SimResult struct {
	Map   *beatmap.Map // the map with mods
	Hits  []Hit
	W     Windows // real milliseconds
	Rate  float64
	mods  play
	Stray [][]float64    // by column: presses that no note claimed
	Holds [][][2]float64 // by column: when the key went down and up, map time
}

func Simulate(m *beatmap.Map, rp *osr.Replay) SimResult {
	m, p := applyMods(m, rp)
	K, rate, Wm := m.Keys, p.rate, windowsFor(m.OD, p)

	holds := make([][][2]float64, K)
	open := make([]float64, K)
	isOpen := make([]bool, K)
	prev := 0
	for _, f := range rp.Frames {
		t := float64(f.T)
		for k := 0; k < K; k++ {
			bit := 1 << k
			if f.Keys&bit != 0 && prev&bit == 0 {
				open[k], isOpen[k] = t, true
			}
			if f.Keys&bit == 0 && prev&bit != 0 && isOpen[k] {
				holds[k] = append(holds[k], [2]float64{open[k], t})
				isOpen[k] = false
			}
		}
		prev = f.Keys
	}
	lastT := 0.0
	if n := len(rp.Frames); n > 0 {
		lastT = float64(rp.Frames[n-1].T)
	}
	for k := 0; k < K; k++ {
		if isOpen[k] {
			holds[k] = append(holds[k], [2]float64{open[k], lastT + 1e6})
		}
		sort.SliceStable(holds[k], func(i, j int) bool { return holds[k][i][0] < holds[k][j][0] })
	}

	var W Windows
	for k := range W {
		W[k] = Wm[k] / rate
	}
	const TL = 1.5
	late := J50 // the last window after a note in which it still counts
	if p.stable {
		late = J100
	}
	var res []Hit
	stray := make([][]float64, K)
	for k := 0; k < K; k++ {
		ps := holds[k]
		used := make([]bool, len(ps))
		pi := 0
		for _, n := range m.Notes {
			if n.Col != k {
				continue
			}
			for pi < len(ps) {
				early := n.T - ps[pi][0]
				// In stable a press between the 100 and 50 windows does not count at all, and one between 50 and miss is a miss.
				// For a hold note, early means no hit. The wiki does not say this, it was worked out from replays (TestStableRules).
				if early <= Wm[JMiss] && !(p.oneLN && early > Wm[J100] && (n.LN || early <= Wm[J50])) {
					break
				}
				pi++
			}
			if p.oneLN && n.LN {
				head := Hit{T: n.T, Col: k, J: JMiss, LN: true}
				for first := true; pi < len(ps) && ps[pi][0] <= n.End+Wm[J100]; first = false {
					pr := ps[pi]
					used[pi] = true
					pi++
					if first {
						head.Err, head.Hold = fp((pr[0]-n.T)/rate), fp((pr[1]-pr[0])/rate)
					}
					off := pr[1] - n.End
					if off < -Wm[JMiss] {
						continue // released early: pressing again is allowed, but gives 50 at most
					}
					if off <= Wm[J100] {
						head.J = J50
						if first {
							head.J = judgeStableLN(pr[0]-n.T, off, Wm)
						}
					}
					break
				}
				res = append(res, head)
				continue
			}
			var head Hit
			if pi < len(ps) && ps[pi][0] <= n.T+Wm[late] {
				pr := ps[pi]
				used[pi] = true
				pi++
				e := pr[0] - n.T
				head = Hit{T: n.T, Col: k, Err: fp(e / rate), J: judge(e, Wm, 1), LN: n.LN, Hold: fp((pr[1] - pr[0]) / rate), press: &pr}
			} else {
				head = Hit{T: n.T, Col: k, J: JMiss, LN: n.LN}
			}
			res = append(res, head)
			if !n.LN {
				continue
			}
			broke := head.J == JMiss
			type rel struct {
				off float64
				j   int
			}
			var tail *rel
			qi := pi
			tryRelease := func(h [2]float64) *rel {
				off := h[1] - n.End
				if off < -Wm[JMiss]*TL {
					return nil // released early
				}
				// before the 50 window but inside the miss window: lazer gives a miss at once, no pressing again
				if p.noRelease {
					off = math.Min(off, 0) // held to the end: there is no need to release in time
				}
				j := judge(off, Wm, TL)
				if broke && j < J50 {
					j = J50
				}
				return &rel{off, j}
			}
			if head.press != nil {
				if r := tryRelease(*head.press); r != nil {
					tail = r
				} else {
					broke = true
				}
			}
			for tail == nil && qi < len(ps) && ps[qi][0] < n.End+Wm[late]*TL {
				next := ps[qi]
				if next[0] > n.T {
					broke = true
					used[qi] = true
					r := tryRelease(next)
					qi++
					if r != nil {
						tail = r
						pi = qi
					}
				} else {
					qi++
				}
			}
			th := Hit{T: n.End, Col: k, J: JMiss, LN: true, Tail: true}
			if tail != nil {
				th.J = tail.j
				th.Err = fp(tail.off / rate)
			}
			res = append(res, th)
		}
		for i, u := range used {
			if !u {
				stray[k] = append(stray[k], ps[i][0])
			}
		}
	}
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].T != res[j].T {
			return res[i].T < res[j].T
		}
		return res[i].Col < res[j].Col
	})
	return SimResult{Map: m, Hits: res, W: W, Rate: rate, mods: p, Stray: stray, Holds: holds}
}
