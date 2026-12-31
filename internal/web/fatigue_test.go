package web

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/Reno09r/maniawatch/internal/lang"
)

// 12 sessions of 14 maps with noise: a drop after map 8 must be found, its absence must not.
func TestFatigue(t *testing.T) {
	make12 := func(drop float64) [][]play {
		rnd := rand.New(rand.NewPCG(7, 7))
		var ss [][]play
		for range 12 {
			var ps []play
			mood := rnd.NormFloat64() * 5 // good and bad days must not get in the way
			for pos := 1; pos <= 14; pos++ {
				d := mood + rnd.NormFloat64()*2
				if pos > 8 {
					d -= drop
				}
				ps = append(ps, play{pos, d})
			}
			ss = append(ss, ps)
		}
		return ss
	}
	f := findFatigue(make12(4))
	if !f.Found() || f.After < 7 || f.After > 9 || f.Drop.Mean > -3 {
		t.Fatalf("a drop of 4 points after map 8: %+v", f)
	}
	if f.breakNow(lang.EN, f.After-1) != "" || !strings.Contains(f.breakNow(lang.EN, f.After), "Time for a break") {
		t.Fatal("the advice comes at the wrong time")
	}
	if f = findFatigue(make12(0)); f.Found() || f.breakNow(lang.EN, 20) != "" || !strings.Contains(f.says(lang.EN)[0], "No drop") {
		t.Fatalf("fatigue out of noise: %+v", f)
	}
	if f = findFatigue(nil); f.Found() || f.says(lang.EN) == nil {
		t.Fatalf("no sessions: %+v", f)
	}
}
