package web

import (
	"math"
	"testing"
	"time"

	"github.com/Reno09r/maniawatch/internal/store"
)

func TestPPDays(t *testing.T) {
	s := func(day, hour int, md5 string, pp float64) store.Score {
		return store.Score{ID: md5, BeatmapMD5: md5, Status: "ok", PP: pp, Ranked: store.RankedYes, Played: time.Date(2026, 12, day, hour, 0, 0, 0, time.Local)}
	}
	loved, dt := s(2, 9, "z", 500), s(2, 9, "y", 500)
	loved.Ranked, dt.NoPP = store.RankedNo, true
	scores := []store.Score{ // newest first
		s(3, 1, "a", 119),
		s(2, 23, "a", 120), s(2, 12, "a", 110), s(2, 11, "c", 40), s(2, 10, "b", 45), dt, loved,
		s(1, 11, "b", 50), s(1, 10, "a", 100),
	}
	d := ppDays(scores)
	if len(d) != 3 {
		t.Fatalf("%d days", len(d))
	}
	// a day's gain is the difference of the profile totals after and before it
	sum := func(from int) float64 {
		top, w := topPP(scores[from:])
		return w + ppBonus(len(top))
	}
	if want := sum(1) - sum(7); math.Abs(d[1].Gain-want) > 1e-9 || math.Abs(d[1].Total-sum(1)) > 1e-9 {
		t.Errorf("gain %v, total %v, want %v and %v", d[1].Gain, d[1].Total, want, sum(1))
	}
	if g := d[1].By; d[1].N != 6 || len(g) != 2 || g[0].BeatmapMD5 != "c" || g[0].Was != 0 || g[1].PP != 120 || g[1].Was != 100 ||
		math.Abs(g[0].Gain+g[1].Gain-d[1].Gain) > 1e-9 {
		t.Errorf("what made the gain: %+v", d[1])
	}
	if want := ppBonus(3) - ppBonus(2); math.Abs(d[1].Bonus-want) > 1e-9 {
		t.Errorf("bonus %v, want %v", d[1].Bonus, want)
	}
	if d[0].Gain != 0 || len(d[0].By) != 0 || d[0].Total != d[1].Total {
		t.Errorf("a score below the best changed the profile: %+v", d[0])
	}
	if b := ppBonus(5000); math.Abs(b-413.9) > 0.1 {
		t.Errorf("bonus for 1000 maps and more: %v", b)
	}
}
