package analysis

import (
	"math"
	"testing"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

const wantPP = 10.32400363547808

// The reference was computed by the calculator of the installed game (osu!lazer 2026.1223.1).
func TestStarsAndPPMatchGame(t *testing.T) {
	m, rp := load(t)
	if a, b := Stars(m, 1), Stars(m, 1.5); math.Abs(a-2.534476420594122) > 1e-9 || math.Abs(b-3.439013888385415) > 1e-9 {
		t.Fatalf("stars %v and with DT %v", a, b)
	}
	r := Analyze(m, rp)
	if math.Abs(r.PP-wantPP) > 1e-9 {
		t.Fatalf("PP %v, want %v", r.PP, wantPP)
	}
	lost := 0.0
	for _, l := range r.PPLosses {
		lost += l.PP
	}
	if math.Abs(r.MaxPP-r.PP-lost) > 1e-9 || !(r.PP < r.NoMissPP && r.NoMissPP < r.MaxPP) {
		t.Fatalf("%v left %v, losses %v, without misses %v", r.MaxPP, r.PP, lost, r.NoMissPP)
	}
	if a, b := PP(3, 0.95, 1000, ppMult([]osr.Mod{{Acronym: "NF"}, {Acronym: "EZ"}})), PP(3, 0.95, 1000, 1); math.Abs(a-b*0.375) > 1e-9 {
		t.Fatalf("NF and EZ: %v against %v", a, b)
	}
	if PP(3, 0.79, 1000, 1) != 0 || ppLosses(Counts{J50: 10}, 100) != nil {
		t.Fatal("there is no PP below 80%")
	}
}

func TestDetailCoversEveryNote(t *testing.T) {
	m, rp := load(t)
	r := Analyze(m, rp)
	rs := []*Result{r}
	n := 0
	for _, h := range ByHand(r.Hits, m.Keys) {
		n += h.N
	}
	if n != r.All.N {
		t.Fatalf("%d notes of %d by hand", n, r.All.N)
	}
	n = 0
	for _, s := range Thirds(r) {
		n += s.N
	}
	if n != r.All.N {
		t.Fatalf("%d notes of %d by thirds", n, r.All.N)
	}
	if mv := ByMove(rs, m.Keys, 1); len(mv) != m.Keys || len(mv[0]) != m.Keys {
		t.Fatalf("transitions: %d rows", len(mv))
	}
	if len(BySpeed(rs, 1)) == 0 || len(ByLength(rs)) == 0 || ByAroundMiss(rs).After.N == 0 {
		t.Fatal("empty breakdown: speed, hold length or what follows a miss")
	}
	// an empty result must not bring the pages down
	e := Analyze(&beatmap.Map{Mode: 3, Keys: 7, OD: 7}, &osr.Replay{})
	Thirds(e)
	if d := ByAroundMiss([]*Result{e}); d.Sure() {
		t.Fatal("a finding without data")
	}
}
