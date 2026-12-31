package prism

import (
	"math"
	"os"
	"testing"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

// The numbers are from a native build of the same Rust code.
func TestModule(t *testing.T) {
	mb, err := os.ReadFile("../../testdata/ao-infinity-hyper.osu")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		speed, od, goal float64
		want            Values
	}{
		{1, 8, 0.95, Values{7.686891674783512, 6.971959813571709, 4.632050130245556, 4.996707592841063, 7.686891674783512, 5.813712531889106, 0}},
		{1.5, 6, 0.93, Values{11.103716387456084, 9.413517795279526, 6.308595558372269, 7.250950763288873, 11.103716387456084, 7.4694839329273535, 0}},
	} {
		got, ok, err := rate(mb, c.speed, c.od, c.goal)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		for i := range got {
			if math.Abs(got[i]-c.want[i]) > 1e-9 {
				t.Errorf("speed %v, skill %d: %v, want %v", c.speed, i, got[i], c.want[i])
			}
		}
	}
	if _, ok, err := rate([]byte("not a map"), 1, 8, 0.95); ok || err != nil {
		t.Errorf("not a map: %v, %v", ok, err)
	}
}

func TestRate(t *testing.T) {
	mb, err := os.ReadFile("../../testdata/ao-infinity-hyper.osu")
	if err != nil {
		t.Fatal(err)
	}
	m := beatmap.Parse(string(mb))
	if v, err := OfMap(mb, m); err != nil || math.Abs(v[Overall]-7.6869) > 0.01 {
		t.Errorf("the map itself: %v, %v", v, err)
	}
	play := func(mods ...osr.Mod) *Rating {
		t.Helper()
		r, err := Rate(mb, m, &osr.Replay{CMax: 80, C300: 15, C200: 3, CMiss: 2, Stable: true, Mods: mods})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	plain, dt := play(), play(osr.Mod{Acronym: "DT"})
	if plain == nil || dt == nil || dt.Rate != 1.5 || dt.Values[Overall] <= plain.Values[Overall] {
		t.Fatalf("plain %+v, DT %+v", plain, dt)
	}
	if want := 0.9672; plain.Goal != want { // (80·305 + 15·300 + 3·200) / (100·305)
		t.Errorf("accuracy %v, want %v", plain.Goal, want)
	}
	if play(osr.Mod{Acronym: "WU"}) != nil || play(osr.Mod{Acronym: "NR"}) != nil {
		t.Error("Wind Up or No Release is rated")
	}
	if r, err := Rate(mb, m, &osr.Replay{CMax: 80, CMiss: 20}); r != nil || err != nil {
		t.Errorf("80%% is rated: %v, %v", r, err)
	}
	if g := goalOf(&osr.Replay{CMax: 90, CMiss: 10}, 0.56); math.Abs(g-(1-0.1*1.205)) > 1e-9 {
		t.Errorf("lazer play on a map with hold notes: %v", g)
	}
}

func TestSkills(t *testing.T) {
	var plays []Play
	add := func(id, m string, speed, goal, v float64) {
		plays = append(plays, Play{id, m, &Rating{goal, speed, Values{v, v, v - 1, v - 2, v - 3, v - 4, 0}}})
	}
	add("worse", "a", 1, 0.95, 20) // the best accuracy counts, not the best rating
	add("best", "a", 1, 0.97, 12)
	add("a-dt", "a", 1.5, 0.93, 11)
	add("a-third", "a", 1.2, 0.93, 10) // a third speed of one map does not count
	add("b", "b", 1, 0.93, 9)
	plays = append(plays, Play{ID: "unrated", Map: "c"})
	p := Skills(plays)
	if p == nil || p.Plays != 4 || len(p.Skills) != 5 || p.Skills[0].ID != Chordstream || p.Skills[0].Best.ID != "best" {
		t.Fatalf("%+v", p)
	}
	if want := aggregate([]float64{12, 11, 9}); p.Skills[0].Rating != want {
		t.Errorf("chordstream %v, want %v", p.Skills[0].Rating, want)
	}
	if want := (p.Skills[0].Rating + p.Skills[1].Rating + p.Skills[2].Rating + p.Skills[3].Rating) / 4; math.Abs(p.Overall-want) > 0.0051 {
		t.Errorf("overall %v is not the average of the best four, %v", p.Overall, want)
	}
	if Skills(nil) != nil {
		t.Error("a rating without plays")
	}
}
