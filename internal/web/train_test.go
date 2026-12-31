package web

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/prism"
	"github.com/Reno09r/maniawatch/internal/store"
)

func ratedScore(id, md5 string, at time.Time, acc float64, v prism.Values) store.Score {
	return store.Score{ID: id, BeatmapMD5: md5, Status: "ok", Keys: 7, Played: at, Acc: acc, Prism: &prism.Rating{Goal: 0.95, Rate: 1, Values: v}}
}

func TestPrismWeeks(t *testing.T) {
	mon := time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local)
	v := func(x float64) prism.Values { return prism.Values{x, x, x, x, x, x, 0} }
	ws := prismWeeks([]store.Score{ // newest first
		ratedScore("d", "4", mon.AddDate(0, 0, 21), 95, v(9)), // a Monday at midnight is already the next week
		ratedScore("c", "3", mon.AddDate(0, 0, 7), 95, v(7)),
		ratedScore("b", "2", mon.Add(-time.Second).AddDate(0, 0, 7), 95, v(6)),
		ratedScore("a", "1", mon.Add(time.Hour), 95, v(5)),
	}, 7)
	if len(ws) != 4 || !ws[0].Start.Equal(mon) || !ws[3].Start.Equal(mon.AddDate(0, 0, 21)) {
		t.Fatalf("weeks: %+v", ws)
	}
	for i, want := range []int{2, 1, 0, 1} {
		if ws[i].New != want {
			t.Errorf("week %d: %d plays, want %d", i, ws[i].New, want)
		}
	}
	if ws[0].Best[prism.Jack] != 6 || ws[2].Rating != ws[1].Rating || ws[3].Rating[prism.Overall] <= ws[2].Rating[prism.Overall] {
		t.Errorf("ratings: %+v", ws)
	}
	if weeksOf(lang.EN, ws[:1]) != nil || len(weeksOf(lang.EN, ws).Charts) != 6 {
		t.Error("the charts need two weeks and leave out skills with no rating")
	}
	old := prismWeeks([]store.Score{ratedScore("b", "2", mon, 95, v(6)), ratedScore("a", "1", mon.AddDate(-3, 0, 0), 95, v(9))}, 7)
	if len(old) != weeksShown || old[0].New != 0 || old[0].Best[prism.Jack] != 0 || old[0].Rating[prism.Jack] == 0 {
		t.Errorf("an old play counts but is not on the chart: %d weeks, %+v", len(old), old[0])
	}
}

// A skill with a low rating is called weak only when its maps were played and went worse than expected.
func TestTrainSkills(t *testing.T) {
	m := func(id string, overall, delay float64) store.Map {
		return store.Map{MD5: id, Title: id, Keys: 7, Notes: 100, Profile: analysis.MapProfile{Stars: 2, Segs: []analysis.MapSeg{{NPS: 5, N: 100}},
			Prism: prism.Values{overall, overall, overall * 0.7, overall * 0.7, overall * 0.8, delay, 0}}}
	}
	var lib []store.Map
	var scores []store.Score
	for i := range 60 {
		id := fmt.Sprint("plain", i)
		lib = append(lib, m(id, 5, 3.5))
		if i < 12 {
			scores = append(scores, ratedScore(id, id, time.Unix(1e9, 0), 95, prism.Values{5, 5, 3.5, 3.5, 4, 2, 0}))
		}
	}
	for i := range 14 {
		lib = append(lib, m(fmt.Sprint("rolls", i), 4, 4))
	}
	for i := range 10 {
		lib = append(lib, m(fmt.Sprint("beyond", i), 12, 12))
	}
	delay := func(scores []store.Score) (Advice, bool) {
		p := Profile{Keys: 7, Scores: 60, Curve: []CurvePt{{NPS: 5, Acc: 95}}}
		p.All.Acc = 95
		f := form{P: p, Skills: prismOf(scores, 7)}
		for _, a := range trainOf(lang.EN, f, scores, lib).Items {
			if strings.HasPrefix(a.Title, "Delay") {
				return a, strings.Contains(strings.Join(a.Why, " "), "real weakness")
			}
		}
		t.Fatal("no advice on the low skill")
		return Advice{}, false
	}
	a, weak := delay(scores)
	if weak || !strings.Contains(strings.Join(a.Why, " "), "untried") || len(a.Maps) != trainMaps {
		t.Errorf("not played: %+v", a)
	}
	for _, x := range a.Maps {
		if !strings.HasPrefix(x.Title, "rolls") {
			t.Errorf("suggested %s", x.Title)
		}
	}
	for i := range 11 {
		id := fmt.Sprint("rolls", i)
		scores = append(scores, ratedScore(id, id, time.Unix(1e9, 0), 85+float64(i%3), prism.Values{3, 3, 2, 2, 2, 2, 0}))
	}
	if a, weak := delay(scores); !weak || len(a.Maps) != 3 {
		t.Errorf("played and worse than expected: %+v", a)
	}
}

// The forecast goes by Prism once ten maps are played, never beyond the hardest of them, and by density without Prism.
func TestExpect(t *testing.T) {
	at := func(x float64) analysis.MapProfile {
		return analysis.MapProfile{Prism: prism.Values{x}, Segs: []analysis.MapSeg{{NPS: 5, N: 100}}}
	}
	lib := map[string]analysis.MapProfile{}
	var scores []store.Score
	for i := range 11 {
		id, x := fmt.Sprint(i), 2+float64(i)*0.5
		lib[id] = at(x)
		scores = append(scores, store.Score{BeatmapMD5: id, Acc: 100 - 2*x}, store.Score{BeatmapMD5: id, Acc: 10}) // the older score does not count
	}
	lib["mod"] = at(20)
	scores = append(scores, store.Score{BeatmapMD5: "mod", Acc: 50, Mods: "HT"})
	p := Profile{Curve: []CurvePt{{NPS: 5, Acc: 97}}, Line: lineOf(scores, lib)}
	if p.Line.N != 11 || p.Line.Hardest != 7 {
		t.Fatalf("line: %+v", p.Line)
	}
	for _, c := range []struct {
		x, want float64
		ok      bool
	}{{6, 88, true}, {7.1, 0, false}, {0, 97, true}} { // 0: Prism does not rate the map
		if a, ok := p.expect(at(c.x)); ok != c.ok || a < c.want-1e-9 || a > c.want+1e-9 {
			t.Errorf("Prism %v: %v %v, want %v %v", c.x, a, ok, c.want, c.ok)
		}
	}
	p.Line = lineOf(scores[:6], lib) // three maps
	if a, ok := p.expect(at(2.5)); p.Line.N != 0 || !ok || a != 97 {
		t.Errorf("too few maps for a line: %v %v", a, ok)
	}
}
