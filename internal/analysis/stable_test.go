package analysis

import (
	"testing"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

// Stable rules at OD 9: MAX 16, 300 37, 200 70, 100 100, 50 124, miss 161 ms.
// With them the recount of five real stable replays differed from the game on 16 notes out of 24,529.
func TestStableRules(t *testing.T) {
	one := beatmap.Note{T: 1000}
	ln := beatmap.Note{T: 1000, End: 2000, LN: true}
	for _, c := range []struct {
		name  string
		note  beatmap.Note
		holds [][2]int64
		want  int
		lazer int // the tail is judged separately, only the head is here
	}{
		{"exact", one, [][2]int64{{1010, 1050}}, JMax, JMax},
		{"early between 100 and 50, then on time", one, [][2]int64{{890, 920}, {1000, 1050}}, JMax, J50},
		{"early between 50 and miss", one, [][2]int64{{850, 880}, {1000, 1050}}, JMiss, JMiss},
		{"110 late: there are no late 50s", one, [][2]int64{{1110, 1150}}, JMiss, J50},
		{"hold note, exact", ln, [][2]int64{{1005, 2010}}, JMax, JMax},
		{"head exact, tail 60 late", ln, [][2]int64{{1000, 2060}}, J300, JMax},
		{"head 60, tail 60", ln, [][2]int64{{1060, 2060}}, J200, J200},
		{"released and pressed again", ln, [][2]int64{{1000, 1400}, {1500, 2000}}, J50, JMax},
		{"released early", ln, [][2]int64{{1000, 1400}}, JMiss, JMax},
		{"held too long", ln, [][2]int64{{1000, 2150}}, JMiss, JMax},
	} {
		for _, stable := range []bool{true, false} {
			rp := &osr.Replay{Stable: stable}
			for _, h := range c.holds {
				rp.Frames = append(rp.Frames, osr.Frame{T: h[0], Keys: 1}, osr.Frame{T: h[1]})
			}
			m := &beatmap.Map{Mode: 3, Keys: 7, OD: 9, Notes: []beatmap.Note{c.note}}
			want, hits := c.lazer, Simulate(m, rp).Hits
			if stable {
				want = c.want
				if len(hits) != 1 {
					t.Errorf("%s: %d judgements, stable gives one per note", c.name, len(hits))
				}
			}
			if hits[0].J != want {
				t.Errorf("%s, stable %v: %s, want %s", c.name, stable, JudgeNames[hits[0].J], JudgeNames[want])
			}
		}
	}
	// with ScoreV2 the tail is judged separately again
	rp := &osr.Replay{Stable: true, Mods: []osr.Mod{mod("SV2")}, Frames: []osr.Frame{{T: 1000, Keys: 1}, {T: 2000}}}
	if h := Simulate(&beatmap.Map{Mode: 3, Keys: 7, OD: 9, Notes: []beatmap.Note{ln}}, rp).Hits; len(h) != 2 {
		t.Errorf("ScoreV2: %d judgements, want 2", len(h))
	}
}
