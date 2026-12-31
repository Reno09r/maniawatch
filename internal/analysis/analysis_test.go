package analysis

import (
	"math"
	"os"
	"testing"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/osr"
)

func load(t *testing.T) (*beatmap.Map, *osr.Replay) {
	t.Helper()
	b, err := os.ReadFile("../../testdata/ao-infinity-hyper.osr")
	if err != nil {
		t.Fatal(err)
	}
	rp, err := osr.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	mb, err := os.ReadFile("../../testdata/ao-infinity-hyper.osu")
	if err != nil {
		t.Fatal(err)
	}
	return beatmap.Parse(string(mb)), rp
}

// The recount must match what the game showed: 578/454/193/65/33/54.
func TestSimulationMatchesGame(t *testing.T) {
	m, rp := load(t)
	r := Analyze(m, rp)
	want := Counts{578, 454, 193, 65, 33, 54}
	if r.SimCounts != want {
		t.Fatalf("recount %v, want %v", r.SimCounts, want)
	}
	if r.SimCounts != r.ReplayCounts {
		t.Fatalf("recount %v differs from the replay %v", r.SimCounts, r.ReplayCounts)
	}
	if math.Abs(r.All.Acc-85.54) > 0.01 {
		t.Fatalf("accuracy %.3f, want 85.54", r.All.Acc)
	}
	if len(r.Summary(lang.EN)) == 0 || len(r.Columns) != 7 || len(r.Segments) < 6 {
		t.Fatalf("incomplete analysis: %d lines, %d columns, %d segments", len(r.Summary(lang.EN)), len(r.Columns), len(r.Segments))
	}
}

func TestWindows(t *testing.T) {
	w := windowsFor(8, play{winRate: 1, diff: 1})
	// OD 8: MAX floor(16.1)+.5, 300 floor(40)+.5
	if w[JMax] != 16.5 || w[J300] != 40.5 {
		t.Fatalf("OD 8 windows: %v", w)
	}
}

// The tail is released early but inside the miss window: lazer gives a miss at once, pressing again does not help.
func TestEarlyTailReleaseIsMiss(t *testing.T) {
	m := &beatmap.Map{Mode: 3, Keys: 7, OD: 7, Notes: []beatmap.Note{{T: 1000, End: 2000, LN: true}}}
	tail := func(release int64) int {
		rp := &osr.Replay{Frames: []osr.Frame{{T: 1000, Keys: 1}, {T: release}, {T: release + 20, Keys: 1}, {T: 2000}}}
		return Simulate(m, rp).Hits[1].J
	}
	if j := tail(2000 - 220); j != JMiss { // the 50 window goes up to 195.75 ms, the miss window up to 249.75 ms
		t.Fatalf("release inside the miss window: %s, want miss", JudgeNames[j])
	}
	if j := tail(2000 - 300); j != J50 { // before all windows: pressing again is allowed, but gives 50 at most
		t.Fatalf("release before the miss window: %s, want 50", JudgeNames[j])
	}
}
