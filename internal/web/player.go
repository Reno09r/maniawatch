package web

import (
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

// replay is a score for static/player.js. Times are map time in ms; they are rounded to keep the page small.
type replay struct {
	Keys    int
	Rate    float64
	Pitch   bool         // the speed mod changes the pitch of the song too
	Hits    [][7]any     // time, end of the hold note or 0, column, judgement, error in ms or null, 1 for a tail, cause
	Presses [][3]float64 // column, when the key went down and up
	Judge   []string
	Causes  []string
	Text    map[string]string
}

func playOf(l lang.Lang, sc store.Score, r *analysis.Result) *replay {
	if len(r.Hits) == 0 {
		return nil
	}
	p := &replay{Keys: r.Map.Keys, Rate: r.Rate, Pitch: strings.Contains(sc.Mods, "NC") || strings.Contains(sc.Mods, "DC"), Judge: append(analysis.JudgeNames[:analysis.JMiss:analysis.JMiss], l.T("miss", "мисс")), Text: map[string]string{
		"column": l.T("column", "колонка"), "early": l.T("ms early", "мс рано"), "late": l.T("ms late", "мс поздно"), "exact": l.T("exact", "ровно"),
		"tail": l.T("release", "отпускание"), "play": l.T("Play", "Играть"), "pause": l.T("Pause", "Пауза"),
		"around": l.T("accuracy here", "точность здесь"), "rest": l.T("almost no notes here", "здесь почти нет нот"), "here": l.T("the player is here", "плеер сейчас здесь"), "misses": l.T("misses", "миссов"),
		"peak": l.T("peak", "пик"), "nps": l.T("notes/s", "нот/с")}}
	for _, c := range analysis.CauseNames {
		p.Causes = append(p.Causes, l.Of(c))
	}
	for _, h := range r.Hits {
		var err any
		if !math.IsNaN(h.Err) {
			err = math.Round(h.Err)
		}
		tail := 0
		if h.Tail {
			tail = 1
		}
		p.Hits = append(p.Hits, [7]any{math.Round(h.T), math.Round(h.End), h.Col, h.J, err, tail, h.Cause})
	}
	for k, ps := range r.Presses {
		for _, x := range ps {
			p.Presses = append(p.Presses, [3]float64{float64(k), x[0], x[1]})
		}
	}
	return p
}

// Spot is a place worth watching: a miss streak, a broken combo or a drop in accuracy.
type Spot struct {
	A, B  float64
	Num   int // the number on the page if it is an onset, otherwise 0
	Title string
	Why   string
}

// spots is the onsets and those hardest spots that no onset covers, in map order.
func spots(l lang.Lang, on []OnsetView, hard []Closeup) []Spot {
	var out []Spot
	for i, o := range on {
		out = append(out, Spot{o.A, o.B, i + 1, o.Title, o.Why[0]})
	}
	for _, c := range hard {
		if !slices.ContainsFunc(on, func(o OnsetView) bool { return o.A <= c.B && o.B >= c.A }) {
			out = append(out, Spot{c.A, c.B, 0, l.T("accuracy drops to %s%%", "точность падает до %s%%", l.Num(c.Acc)), ""})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].A < out[j].A })
	return out
}
