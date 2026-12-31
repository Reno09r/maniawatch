package web

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

func TestPlayer(t *testing.T) {
	r := &analysis.Result{Rate: 1.5, Map: analysis.MapInfo{Keys: 7},
		Hits:    []analysis.HitRec{{T: 1000, Err: -12.4, Col: 2}, {T: 1100, Err: math.NaN(), Col: 3, J: analysis.JMiss, Cause: analysis.CNoPress}},
		Presses: [][][2]float64{nil, nil, {{981, 1050}}}}
	b, err := json.Marshal(playOf(lang.EN, store.Score{}, r))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Hits, Presses [][]*float64
		Judge, Causes []string
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Hits) != 2 || *got.Hits[0][4] != -12 || got.Hits[1][4] != nil || got.Causes[int(*got.Hits[1][6])] != "no press" ||
		len(got.Presses) != 1 || *got.Presses[0][0] != 2 || *got.Presses[0][1] != 981 || len(got.Judge) != 6 {
		t.Errorf("%s", b)
	}
	if playOf(lang.EN, store.Score{}, &analysis.Result{}) != nil {
		t.Error("a player without notes")
	}

	on := []OnsetView{{Onset: analysis.Onset{Collapse: analysis.Collapse{A: 5000, B: 6000, N: 3}}, Why: []string{"why"}}}
	s := spots(lang.EN, on, []Closeup{{A: 3000, B: 7000}, {A: 1000, B: 4000}}) // the first one shows the same streak
	if len(s) != 2 || s[0].A != 1000 || s[0].Num != 0 || s[1].Num != 1 {
		t.Errorf("%+v", s)
	}
}
