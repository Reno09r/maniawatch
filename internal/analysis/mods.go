package analysis

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

// play is how mods change the game apart from the notes themselves.
type play struct {
	rate      float64 // music speed
	starRate  float64 // the speed the game uses for stars
	winRate   float64 // how many times the windows are stretched in map time
	diff      float64 // HR 1,4, EZ 1/1,4
	classic   bool    // windows as in stable
	stable    bool    // a replay from osu!stable: there are no late 50s there
	oneLN     bool    // stable without ScoreV2: one judgement per hold note
	noRelease bool
	odd       bool // the windows differ from those without mods
}

// applyMods returns the map as the player saw it: columns, notes and OD with mods applied.
// The order of steps is that of WorkingBeatmap.GetPlayableBeatmap.
func applyMods(src *beatmap.Map, rp *osr.Replay) (*beatmap.Map, play) {
	p := play{rate: 1, starRate: 1, winRate: 1, diff: 1, classic: rp.Stable, stable: rp.Stable}
	c := *src
	m := &c
	m.Notes = slices.Clone(src.Notes)
	scoreV2 := false
	for _, x := range rp.Mods {
		switch x.Acronym {
		case "DT", "NC":
			p.rate = x.Num("speed_change", 1.5)
			p.starRate, p.winRate = p.rate, p.rate
		case "HT", "DC":
			p.rate = x.Num("speed_change", 0.75)
			p.starRate, p.winRate = p.rate, p.rate
		case "WU", "WD":
			end := 1.5
			if x.Acronym == "WD" {
				end = 0.75
			}
			p.starRate = x.Num("initial_rate", 1)
			// speed grows over the first 3/4 of the map, then stays constant; density and ms use the average
			p.rate = 0.375*p.starRate + 0.625*x.Num("final_rate", end)
		case "AS":
			p.rate = x.Num("initial_rate", 1)
			p.starRate = p.rate
		case "HR":
			p.diff = 1.4
		case "EZ":
			p.diff = 1 / 1.4
		case "DA":
			p.odd = x.Num("overall_difficulty", m.OD) != m.OD
			m.OD = x.Num("overall_difficulty", m.OD)
		case "CL":
			p.classic = true
		case "SV2":
			scoreV2 = true
		case "NR":
			p.noRelease = true
		case "HO":
			for i := range m.Notes {
				if n := &m.Notes[i]; n.LN {
					n.LN, n.End = false, 0
					n.Idx += len(m.Notes) // the game puts former hold notes after ordinary ones
				}
			}
		case "IN":
			m.Notes = invert(m)
		}
	}
	p.classic = p.classic && !scoreV2
	p.oneLN = p.stable && !scoreV2
	p.odd = p.odd || p.classic || p.diff != 1
	for _, x := range rp.Mods { // the game shuffles columns last
		var to []int
		switch x.Acronym {
		case "MR":
			for k := range m.Keys {
				to = append(to, m.Keys-1-k)
			}
		case "RD":
			seed := x.Num("seed", math.NaN())
			if math.IsNaN(seed) {
				continue // stable does not save the seed
			}
			to = shuffled(m.Keys, int32(seed))
		default:
			continue
		}
		for i := range m.Notes {
			m.Notes[i].Col = to[m.Notes[i].Col]
		}
	}
	sort.SliceStable(m.Notes, func(i, j int) bool {
		if m.Notes[i].T != m.Notes[j].T {
			return m.Notes[i].T < m.Notes[j].T
		}
		return m.Notes[i].Col < m.Notes[j].Col
	})
	return m, p
}

// invert is the Invert mod: hold notes in place of the gaps between a column's notes.
func invert(m *beatmap.Map) []beatmap.Note {
	ns := slices.Clone(m.Notes)
	sort.Slice(ns, func(i, j int) bool { return ns[i].T < ns[j].T || ns[i].T == ns[j].T && ns[i].Idx < ns[j].Idx })
	var order []int // columns in order of first appearance
	by := make([][]float64, m.Keys)
	for _, n := range ns {
		if by[n.Col] == nil {
			order = append(order, n.Col)
		}
		by[n.Col] = append(by[n.Col], n.T)
	}
	var out []beatmap.Note
	for _, c := range order {
		for i := 0; i+1 < len(by[c]); i++ {
			d := by[c][i+1] - by[c][i]
			d = math.Max(d/2, d-m.BeatLength(by[c][i+1])/4)
			out = append(out, beatmap.Note{T: by[c][i], End: by[c][i] + d, LN: true, Col: c, Idx: len(out)})
		}
	}
	return out
}

// shuffled is where the Random mod moves each column. It repeats new Random(seed) from .NET:
// only this gives the same layout from the replay's seed.
func shuffled(keys int, seed int32) []int {
	const big = math.MaxInt32
	if seed == math.MinInt32 {
		seed = big
	} else if seed < 0 {
		seed = -seed
	}
	var a [56]int32
	mj, mk := 161803398-seed, int32(1)
	a[55] = mj
	for i, ii := 1, 0; i < 55; i++ {
		if ii += 21; ii >= 55 {
			ii -= 55
		}
		a[ii] = mk
		if mk = mj - mk; mk < 0 {
			mk += big
		}
		mj = a[ii]
	}
	for range 4 {
		for i := 1; i < 56; i++ {
			n := i + 30
			if n >= 55 {
				n -= 55
			}
			if a[i] -= a[1+n]; a[i] < 0 {
				a[i] += big
			}
		}
	}
	keysOf := make([]int32, keys)
	order := make([]int, keys)
	for i := range keys { // at most 20 draws, so the array never goes round a second time
		v := a[i+1] - a[i+22]
		if v == big {
			v--
		}
		if v < 0 {
			v += big
		}
		a[i+1], keysOf[i], order[i] = v, v, i
	}
	sort.SliceStable(order, func(i, j int) bool { return keysOf[order[i]] < keysOf[order[j]] })
	return order
}

// ModText is the mods for display and for comparing attempts: "DT 1.2x MR".
func ModText(mods []osr.Mod) string {
	var out []string
	for _, x := range mods {
		s := x.Acronym
		switch s {
		case "DT", "NC", "HT", "DC":
			if v := x.Num("speed_change", 0); v != 0 {
				s += " " + speedText(v)
			}
		case "WU", "WD", "AS":
			a, b := x.Num("initial_rate", 0), x.Num("final_rate", 0)
			if a != 0 {
				s += " " + speedText(a) + "→"
			}
			if b != 0 {
				s += map[bool]string{true: " →"}[a == 0] + speedText(b)
			}
		case "DA":
			if v := x.Num("overall_difficulty", math.NaN()); !math.IsNaN(v) {
				s += " OD " + number(v)
			}
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func speedText(v float64) string {
	return number(v) + "x"
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// ModsRanked is whether PP with these mods counts towards the profile. The list is taken from Mod.Ranked of the installed
// game (2026.1223.1): a non-default speed for DT and HT is no longer ranked.
func ModsRanked(mods []osr.Mod) bool {
	for _, x := range mods {
		switch x.Acronym {
		case "NR", "HR", "RD", "DS", "DA", "CL", "IN", "CS", "HO", "AT", "CN", "WU", "WD", "AS", "SV2", "1K", "2K", "3K", "10K":
			return false
		case "DT", "NC", "HT", "DC":
			if x.Num("speed_change", 0) != 0 {
				return false
			}
		}
	}
	return true
}

// ppMult is the PP multiplier for mods.
func ppMult(mods []osr.Mod) float64 {
	k := 1.0
	for _, x := range mods {
		switch x.Acronym {
		case "NF":
			k *= 0.75
		case "EZ":
			k *= 0.5
		}
	}
	return k
}
