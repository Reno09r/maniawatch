package analysis

import (
	"fmt"
	"math"
	"testing"

	"github.com/Reno09r/maniawatch/internal/osr"
)

func mod(name string, kv ...any) osr.Mod {
	m := osr.Mod{Acronym: name, Settings: map[string]any{}}
	for i := 0; i < len(kv); i += 2 {
		m.Settings[kv[i].(string)] = kv[i+1]
	}
	return m
}

// Stars and windows were computed by the game itself (osu!lazer 2026.1223.1) for this map with mods.
func TestModsMatchGame(t *testing.T) {
	m, _ := load(t)
	for _, c := range []struct {
		mods  []osr.Mod
		stars float64
		w     Windows
	}{
		{nil, 2.534476, Windows{17.5, 43.5, 76.5, 106.5, 130.5, 167.5}},
		{[]osr.Mod{mod("DT", "speed_change", 1.2)}, 2.897710, Windows{20.5, 51.5, 91.5, 127.5, 156.5, 200.5}},
		{[]osr.Mod{mod("HT")}, 2.062231, Windows{12.5, 32.5, 57.5, 79.5, 97.5, 125.5}},
		{[]osr.Mod{mod("HR"), mod("DT")}, 3.439014, Windows{18.5, 46.5, 81.5, 113.5, 139.5, 178.5}},
		{[]osr.Mod{mod("DA", "overall_difficulty", 9.3)}, 2.534476, Windows{14.5, 36.5, 69.5, 99.5, 123.5, 160.5}},
		{[]osr.Mod{mod("CL")}, 2.534476, Windows{16.5, 43.5, 76.5, 106.5, 130.5, 167.5}},
		{[]osr.Mod{mod("RD", "seed", 12345.0), mod("MR")}, 2.534476, Windows{17.5, 43.5, 76.5, 106.5, 130.5, 167.5}},
		{[]osr.Mod{mod("HO")}, 2.534476, Windows{17.5, 43.5, 76.5, 106.5, 130.5, 167.5}},
		{[]osr.Mod{mod("IN")}, 4.690757, Windows{17.5, 43.5, 76.5, 106.5, 130.5, 167.5}},
		{[]osr.Mod{mod("WU")}, 2.534476, Windows{17.5, 43.5, 76.5, 106.5, 130.5, 167.5}},
	} {
		x, p := applyMods(m, &osr.Replay{Mods: c.mods})
		if s := Stars(x, p.starRate); math.Abs(s-c.stars) > 1e-6 {
			t.Errorf("%s: stars %v, in the game %v", ModText(c.mods), s, c.stars)
		}
		if w := windowsFor(x.OD, p); w != c.w {
			t.Errorf("%s: windows %v, in the game %v", ModText(c.mods), w, c.w)
		}
	}
	if m.Notes[0].Col != load2(t) {
		t.Error("mods changed the original map")
	}
}

func load2(t *testing.T) int { m, _ := load(t); return m.Notes[0].Col }

// Mirror: columns are the keys under the fingers, not the columns of the original map.
func TestMirrorKeepsFingers(t *testing.T) {
	m, rp := load(t)
	plain := Analyze(m, rp)
	rp.Mods = []osr.Mod{mod("MR")}
	for i := range rp.Frames { // the same result mirrored: the presses are mirrored too
		k, r := rp.Frames[i].Keys, 0
		for c := range m.Keys {
			r |= k >> c & 1 << (m.Keys - 1 - c)
		}
		rp.Frames[i].Keys = r
	}
	mr := Analyze(m, rp)
	if mr.SimCounts != plain.SimCounts {
		t.Fatalf("mirrored %v, plain %v", mr.SimCounts, plain.SimCounts)
	}
	if a, b := plain.Columns[1], mr.Columns[m.Keys-2]; a.Miss != b.Miss || a.Mean != b.Mean {
		t.Fatalf("column 2 plain %+v, column %d mirrored %+v", a.Group, m.Keys-1, b.Group)
	}
}

func TestModText(t *testing.T) {
	for want, ms := range map[string][]osr.Mod{
		"":           nil,
		"DT":         {mod("DT")},
		"DT 1.2x MR": {mod("MR"), mod("DT", "speed_change", 1.2)},
		"DA OD 9.3":  {mod("DA", "overall_difficulty", 9.3)},
	} {
		if got := ModText(ms); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for _, c := range []struct {
		ok bool
		ms []osr.Mod
	}{{true, nil}, {true, []osr.Mod{mod("DT"), mod("MR")}}, {false, []osr.Mod{mod("DT", "speed_change", 1.2)}}, {false, []osr.Mod{mod("HR")}}} {
		if ModsRanked(c.ms) != c.ok {
			t.Errorf("%s: ranked %v", fmt.Sprint(ModText(c.ms)), !c.ok)
		}
	}
}
