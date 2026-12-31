package web

import (
	"math"
	"sort"
	"testing"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

// A player with maps from level−2 to level stars, all exactly at the pass mark; jacks go gap stars worse.
func danPlayer(level, gap float64) []danPoint {
	var pts []danPoint
	for i := 0; i < 80; i++ {
		p := danPoint{stars: level - float64(i)*0.025, acc: 96}
		if p.skill[analysis.SkJack] = i%3 == 0; p.skill[analysis.SkJack] {
			p.stars -= gap
		}
		pts = append(pts, p)
	}
	return pts
}

func TestDan(t *testing.T) {
	for _, l := range danLadder {
		if len(l.Stars) != len(danNames) || !sort.Float64sAreSorted(l.Stars) {
			t.Errorf("%s: the ladder does not rise: %v", l.Name.EN, l.Stars)
		}
	}
	d := danFrom(lang.EN, danPlayer(5.5, 0))
	if d == nil || math.Abs(d.Rows[0].Level-5.45) > 0.01 || danNames[d.Rows[0].Dan] != "4" || d.Rows[0].Hard != 5.5 || d.Rows[analysis.SkJack+1].Differs != 0 {
		t.Fatalf("even player: %+v", d)
	}
	if d = danFrom(lang.EN, danPlayer(5.5, 1)); d.Rows[analysis.SkJack+1].Differs != -1 {
		t.Errorf("weak jacks are not noticed: %+v", d.Rows[1])
	}
	if d = danFrom(lang.EN, danPlayer(5.5, -1)); d.Rows[analysis.SkJack+1].Differs != 1 {
		t.Errorf("strong jacks are not noticed: %+v", d.Rows[1])
	}
	if d.Rows[5].Ready() || d.Rows[2].Ready() {
		t.Error("a skill without maps got an estimate")
	}
	if d = danFrom(lang.EN, danPlayer(1.8, 0)); d.Rows[0].Dan != -1 || d.Rows[0].Text(lang.EN) != "below 0th" {
		t.Errorf("beginner: %+v", d.Rows[0])
	}
	if danFrom(lang.EN, danPlayer(5, 0)[:4]) != nil {
		t.Error("an estimate from a handful of maps")
	}
}

// The pass mark gives the map's stars, below it the credit is smaller and ends 5 points lower.
func TestDanCredit(t *testing.T) {
	sk := danLadder[0]
	step := (9.78 - 4.02) / 14
	for _, c := range []struct{ acc, want float64 }{{96, 5}, {92, 5 - 1.25*step}, {93, 5 - 1.005*step}, {91, 5 - 1.5*step}, {100, 5 + 1.5*step}} {
		if got, ok := sk.credit(danPoint{stars: 5, acc: c.acc}); !ok || math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%v%%: %v, want %v", c.acc, got, c.want)
		}
	}
	if _, ok := sk.credit(danPoint{stars: 5, acc: 90.9}); ok {
		t.Error("90.9% is credited")
	}
}

// The best attempt on a map is taken; scores without a recount, with unranked mods or on 4K are left out.
func TestDanPoints(t *testing.T) {
	m := store.Map{MD5: "a", Keys: 7, Notes: 500}
	sc := func(acc float64) store.Score {
		return store.Score{BeatmapMD5: "a", Status: "ok", Keys: 7, Stars: 3, Course: acc}
	}
	nopp, four := sc(99), sc(99)
	nopp.NoPP, four.Keys = true, 4
	got := danPoints([]store.Score{sc(90), sc(94), sc(math.NaN()), nopp, four}, []store.Map{m})
	if len(got) != 1 || got[0].acc != 94 {
		t.Errorf("%+v", got)
	}
}
