package analysis

import (
	"math"
	"testing"

	"github.com/Reno09r/maniawatch/internal/beatmap"
)

func TestSkillsOf(t *testing.T) {
	build := func(col func(i int) int, gap func(i int) float64) [nSkills]float64 {
		var ns []beatmap.Note
		at := 0.0
		for i := 0; i < 200; i++ {
			ns = append(ns, beatmap.Note{T: at, Col: col(i)})
			at += gap(i)
		}
		return ProfileMap(&beatmap.Map{Mode: 3, Keys: 7, Notes: ns}).Skill
	}
	even := func(int) float64 { return 120 }
	stream := build(func(i int) int { return i % 7 }, even)
	jack := build(func(i int) int { return i / 4 % 7 }, even)
	tech := build(func(i int) int { return i % 7 }, func(i int) float64 { return []float64{120, 180, 90}[i%3] })
	if stream[SkJack] != 0 || jack[SkJack] < 0.7 || stream[SkTech] != 0 || tech[SkTech] < 0.9 || tech[SkSpeed] <= stream[SkSpeed] || stream[SkStamina] < 20 {
		t.Errorf("stream %v, jack %v, technique %v", stream, jack, tech)
	}
}

func TestCourseAcc(t *testing.T) {
	hs := []HitRec{{Err: 5}, {Err: 39, J: J300}, {Err: 45, J: J300}, {Err: math.NaN(), J: JMiss}, {Err: math.NaN(), J: JMiss, Tail: true}}
	if got := courseAcc(hs, false, false); math.Abs(got-(300+300+200)/12.0) > 1e-9 { // 45 ms at OD 8 is already a 200, the tail does not count
		t.Errorf("regular map: %v", got)
	}
	if got := courseAcc(hs, true, false); math.Abs(got-60) > 1e-9 { // at OD 5 the same 45 ms is still a 300
		t.Errorf("hold note map: %v", got)
	}
}

func TestOnsets(t *testing.T) {
	r := &Result{Rate: 1}
	for i := 0; i < 100; i++ { // a stream; by note 60 the presses drift late, then four misses
		h := HitRec{T: float64(i * 125), Col: i % 7, Pattern: PStream, Err: float64(i%5 - 2)}
		if i >= 46 && i < 60 {
			h.Err += 25
		}
		if i >= 60 && i < 64 {
			h.J, h.Err = JMiss, math.NaN()
		}
		if i == 10 {
			h.J, h.Err = JMiss, math.NaN()
		}
		r.Hits = append(r.Hits, h)
	}
	r.All, r.Collapses = Sum(r.Hits), collapses(r.Hits, 1)
	on := Onsets(r)
	if len(on) != 1 {
		t.Fatalf("%+v", on)
	}
	if o := on[0]; o.N != 4 || o.Combo != 49 || !o.Best || o.First.Col != 60%7 || o.Pattern != PStream || o.Drift() < 15 {
		t.Errorf("%+v, drift %v", o, o.Drift())
	}
	// without a streak the break of the longest combo is marked
	r.Hits = r.Hits[:62]
	r.Collapses = collapses(r.Hits, 1)
	if on = Onsets(r); len(on) != 1 || on[0].N != 1 || on[0].Combo != 49 {
		t.Errorf("%+v", on)
	}
}
