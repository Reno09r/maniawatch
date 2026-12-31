package web

import (
	"strings"
	"testing"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

// After the offset is changed, the scores before that say nothing about it.
func TestOffsetMoved(t *testing.T) {
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	var scores []store.Score
	var rs []*analysis.Result
	for i := range 10 { // newest first, the last three without a shift
		scores = append(scores, store.Score{Status: "ok", Keys: 7, Played: day.AddDate(0, 0, -i)})
		r := &analysis.Result{Chords: make([]analysis.Chord, 4)}
		if i >= 3 {
			r.All.Mean = -12
		}
		rs = append(rs, r)
	}
	scores[1].Status = "no_map"
	at := day.AddDate(0, 0, -3)
	if n := since(scores, 7, at); n != 2 {
		t.Fatalf("scores after the change: %d", n)
	}
	if n := since(scores, 4, time.Time{}); n != 0 {
		t.Fatalf("scores of another key count: %d", n)
	}
	early := func(fresh int) bool {
		return strings.Contains(strings.Join(Habits(lang.EN, rs, fresh), " "), "press early")
	}
	if !early(10) || early(3) || early(0) {
		t.Fatal("early presses must be judged by the scores after the change")
	}

	o := analysis.Offsets{Columns: make([]analysis.Shift, 7)}
	o.Calm.N = 2
	if s := offsetSays(lang.EN, o, store.Offset{Was: 3, Now: -9, At: at})[0]; !strings.Contains(s, "from 3 to -9 ms") || !strings.Contains(s, "2 of the 10") {
		t.Fatal(s)
	}
	if s := offsetSays(lang.EN, o, store.Offset{Now: 3})[0]; !strings.HasPrefix(s, "Too early") {
		t.Fatal(s)
	}
}
