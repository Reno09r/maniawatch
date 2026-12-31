// Package prism rates 6K–8K plays with Prism, the calculator of Mania Tracker (github.com/aleju03/mania-tracker, MIT).
// Prism itself is prism.wasm, built from its Rust source by wasm/build.sh. The rules around it (the accuracy a play is
// rated at, which plays count, how they add up) are ported from algorithms/player/skill-ratings.ts of the same project.
package prism

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"sort"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

//go:embed prism.wasm
var module []byte

// The skills in the order of Values. Prism itself calls them Overall, Jumpstream, Handstream, Chordjack, Technical, Speed, LN.
const (
	Overall = iota
	Chordstream
	Bracket
	Jack
	Technical
	Delay
	LN
	nValues
)

type Values [nValues]float64

// Rating is what one play is worth. Goal is its ScoreV2 accuracy, which decides the best attempt on a map.
type Rating struct {
	Goal, Rate float64
	Values     Values
}

func Supports(keys int) bool { return keys >= 6 && keys <= 8 }

type instance struct {
	mod api.Module
	ctx context.Context
}

func (in *instance) call(name string, args ...uint64) (uint64, error) {
	r, err := in.mod.ExportedFunction(name).Call(in.ctx, args...)
	if err != nil {
		return 0, err
	}
	return r[0], nil
}

var compiled = sync.OnceValues(func() (func() (*instance, error), error) {
	ctx := context.Background()
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(1<<13)) // 512 MB
	m, err := r.CompileModule(ctx, module)
	if err != nil {
		return nil, err
	}
	return func() (*instance, error) {
		mod, err := r.InstantiateModule(ctx, m, wazero.NewModuleConfig().WithName(""))
		return &instance{mod, ctx}, err
	}, nil
})

// rate runs Prism in a fresh instance: it is cheap, and neither memory nor a crash is carried over to the next map.
func rate(text []byte, speed, od, goal float64) (v Values, ok bool, err error) {
	start, err := compiled()
	if err != nil {
		return v, false, err
	}
	in, err := start()
	if err != nil {
		return v, false, err
	}
	defer in.mod.Close(in.ctx)
	p, err := in.call("alloc", uint64(len(text)))
	if err != nil {
		return v, false, err
	}
	mem := in.mod.Memory()
	if !mem.Write(uint32(p), text) {
		return v, false, fmt.Errorf("prism: the map does not fit in memory")
	}
	out, err := in.call("rate", p, uint64(len(text)), math.Float64bits(speed), math.Float64bits(od), math.Float64bits(goal))
	if err != nil || out == 0 {
		return v, false, err
	}
	for i := range v {
		if v[i], ok = mem.ReadFloat64Le(uint32(out) + uint32(8*i)); !ok || math.IsNaN(v[i]) || math.IsInf(v[i], 0) {
			return v, false, fmt.Errorf("prism: bad result")
		}
	}
	return v, true, nil
}

// Rate rates a play on a map given as the text of its .osu file. nil means that Mania Tracker does not rate such a play:
// other key counts, ScoreV2 accuracy of 90% or less, a changing speed, mods that rewrite the notes or widen the windows.
func Rate(text []byte, m *beatmap.Map, rp *osr.Replay) (*Rating, error) {
	if !Supports(m.Keys) || len(m.Notes) == 0 {
		return nil, nil
	}
	lns := 0
	for _, n := range m.Notes {
		if n.LN {
			lns++
		}
	}
	holds := float64(lns) / float64(len(m.Notes))
	speed, od := 1.0, m.OD
	for _, x := range rp.Mods {
		switch x.Acronym {
		case "DT", "NC":
			speed *= x.Num("speed_change", 1.5)
		case "HT", "DC":
			speed *= x.Num("speed_change", 0.75)
		case "WU", "WD", "AS", "HO", "NR":
			return nil, nil
		case "IN": // shortcut: the site rates the inverted map, port invert.ts when somebody plays with Invert
			return nil, nil
		case "DA":
			if od = x.Num("overall_difficulty", m.OD); od < m.OD && od < 5.5 {
				return nil, nil
			}
		}
	}
	speed = math.Round(speed*100) / 100
	goal := goalOf(rp, holds)
	if goal <= 0.9 {
		return nil, nil
	}
	v, ok, err := rate(text, speed, min(max(od, 0), 10), goal)
	if !ok {
		return nil, err
	}
	return &Rating{goal, speed, v}, nil
}

// OfMap is what a map is worth in each skill at 95% accuracy, zeros if Prism does not rate it.
func OfMap(text []byte, m *beatmap.Map) (Values, error) {
	if !Supports(m.Keys) || len(m.Notes) == 0 {
		return Values{}, nil
	}
	v, _, err := rate(text, 1, min(max(m.OD, 0), 10), 0.95)
	return v, err
}

// goalOf is ScoreV2 accuracy, where MAX is worth 305. Lazer judges releases more leniently than stable, so on maps with
// hold notes its plays are marked down a little.
func goalOf(rp *osr.Replay, holds float64) float64 {
	n := rp.CMax + rp.C300 + rp.C200 + rp.C100 + rp.C50 + rp.CMiss
	if n == 0 {
		return 0
	}
	lost := 1 - float64(305*rp.CMax+300*rp.C300+200*rp.C200+100*rp.C100+50*rp.C50)/float64(305*n)
	if !rp.Stable {
		lost *= 1 + 0.41*max(0, holds-0.06)
	}
	return math.Round(min(0.9975, 1-lost)*1e4) / 1e4
}

// Play is a rated score; ID and Map tell plays and maps apart.
type Play struct {
	ID, Map string
	*Rating
}

// Skill is the player's rating in one skill and the play that is worth the most in it.
type Skill struct {
	ID     int
	Rating float64
	Best   Play
}

type Player struct {
	Overall float64
	Plays   int     // the best one on every map and speed
	Skills  []Skill // best first
}

// Skills adds up a player's plays on one key count. nil means there is nothing to rate.
func Skills(plays []Play) *Player {
	type slot struct {
		m    string
		rate float64
	}
	best := map[slot]Play{}
	for _, p := range plays {
		if p.Rating == nil {
			continue
		}
		if b, ok := best[slot{p.Map, p.Rate}]; !ok || p.Goal > b.Goal {
			best[slot{p.Map, p.Rate}] = p
		}
	}
	var pool []Play
	for _, p := range best {
		pool = append(pool, p)
	}
	sort.Slice(pool, func(i, j int) bool {
		if a, b := pool[i].Values[Overall], pool[j].Values[Overall]; a != b {
			return a > b
		}
		return pool[i].ID < pool[j].ID
	})
	out := &Player{Plays: len(pool)}
	perMap := map[string]int{}
	k := 0
	for _, p := range pool { // at most two speeds of one map
		if perMap[p.Map]++; perMap[p.Map] <= 2 {
			pool[k] = p
			k++
		}
	}
	pool = pool[:k]
	for id := Chordstream; id < nValues; id++ {
		var vs []float64
		s := Skill{ID: id}
		for _, p := range pool {
			if v := p.Values[id]; v > 0 {
				vs = append(vs, v)
				if s.Best.Rating == nil || v > s.Best.Values[id] {
					s.Best = p
				}
			}
		}
		if s.Rating = aggregate(vs); s.Rating >= 1 && (id != LN || len(vs) >= 3) {
			out.Skills = append(out.Skills, s)
		}
	}
	if len(out.Skills) == 0 {
		return nil
	}
	sort.SliceStable(out.Skills, func(i, j int) bool { return out.Skills[i].Rating > out.Skills[j].Rating })
	top := out.Skills[:min(4, len(out.Skills))] // the weakest of the five is left out, and LN can only help
	for _, s := range top {
		out.Overall += s.Rating / float64(len(top))
	}
	out.Overall = math.Round(out.Overall*100) / 100
	return out
}

// aggregate is Etterna's sum of plays: the level at which the plays above it together weigh as much as the level allows.
func aggregate(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	x, step := 0.0, 10.24
	for i := 0; ; i++ {
		for {
			x += step
			sum := 0.0
			for _, v := range vs {
				sum += max(0, 2/math.Erfc(0.1*(v-x))-2)
			}
			if math.Pow(2, x*0.1) >= sum {
				break
			}
		}
		if i == 10 {
			return math.Round(x*1.04*100) / 100
		}
		x -= step
		step /= 2
	}
}
