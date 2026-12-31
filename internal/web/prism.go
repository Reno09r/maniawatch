package web

import (
	"html/template"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/prism"
	"github.com/Reno09r/maniawatch/internal/store"
)

// The names Mania Tracker shows, and what they mean.
var prismNames = map[int][2]lang.Text{
	prism.Chordstream: {{EN: "Chordstream", RU: "Chordstream"}, {EN: "streams, plain and with chords", RU: "стримы, обычные и с аккордами"}},
	prism.Bracket:     {{EN: "Bracket", RU: "Bracket"}, {EN: "interlocking chords", RU: "аккорды вперемежку"}},
	prism.Jack:        {{EN: "Jack", RU: "Jack"}, {EN: "repeats of one key, single and in chords", RU: "повторы клавиш, одиночные и в аккордах"}},
	prism.Technical:   {{EN: "Technical", RU: "Technical"}, {EN: "uneven rhythm", RU: "неровный ритм"}},
	prism.Delay:       {{EN: "Delay", RU: "Delay"}, {EN: "fast rolls across the columns", RU: "быстрые прокаты по колонкам"}},
	prism.LN:          {{EN: "LN", RU: "LN"}, {EN: "hold notes", RU: "лонг-ноты"}},
}

type prismRow struct {
	ID          int
	Name, Note  lang.Text
	Rating      float64
	Best        store.Score
	Value, Rate float64 // of the best play
}

type prismView struct {
	Overall float64
	Plays   int
	Rows    []prismRow
}

// prismOf is the player's skills by Prism on one key count, nil if there is nothing to rate.
func prismOf(scores []store.Score, keys int) *prismView {
	var plays []prism.Play
	by := map[string]store.Score{}
	for _, sc := range rated(scores, keys) {
		plays = append(plays, playOfScore(sc))
		by[sc.ID] = sc
	}
	p := prism.Skills(plays)
	if p == nil {
		return nil
	}
	v := &prismView{Overall: p.Overall, Plays: p.Plays}
	for _, s := range p.Skills {
		n := prismNames[s.ID]
		v.Rows = append(v.Rows, prismRow{s.ID, n[0], n[1], s.Rating, by[s.Best.ID], s.Best.Values[s.ID], s.Best.Rate})
	}
	return v
}

func playOfScore(sc store.Score) prism.Play {
	return prism.Play{ID: sc.ID, Map: sc.BeatmapMD5, Rating: sc.Prism}
}

func rated(scores []store.Score, keys int) (out []store.Score) {
	for _, sc := range scores {
		if sc.Status == "ok" && sc.Keys == keys && sc.Prism != nil {
			out = append(out, sc)
		}
	}
	return out
}

// strongestPlay is what the best of rated scores is worth.
func strongestPlay(scores []store.Score) (v float64) {
	for _, sc := range scores {
		v = max(v, sc.Prism.Values[prism.Overall])
	}
	return v
}

const weeksShown = 26

// prismWeek is the ratings at the end of a week, from all the plays up to then.
type prismWeek struct {
	Start  time.Time // Monday
	Rating prism.Values
	Best   prism.Values // the strongest play of this week alone
	New    int          // rated plays in this week
}

func monday(t time.Time) time.Time {
	t = t.Local()
	return time.Date(t.Year(), t.Month(), t.Day()-(int(t.Weekday())+6)%7, 0, 0, 0, 0, time.Local)
}

// prismWeeks is the ratings week by week, oldest first, from the first week with a rating to the last one with a play.
// scores are newest first.
func prismWeeks(scores []store.Score, keys int) []prismWeek {
	in := rated(scores, keys)
	if len(in) == 0 {
		return nil
	}
	start := monday(in[len(in)-1].Played)
	if from := monday(in[0].Played).AddDate(0, 0, -7*(weeksShown-1)); start.Before(from) {
		start = from
	}
	var out []prismWeek
	var plays []prism.Play
	i := len(in) - 1
	for ; !start.After(in[0].Played); start = start.AddDate(0, 0, 7) {
		w, next := prismWeek{Start: start}, start.AddDate(0, 0, 7)
		for ; i >= 0 && in[i].Played.Before(next); i-- {
			plays = append(plays, playOfScore(in[i]))
			if in[i].Played.Before(start) {
				continue // older than the chart
			}
			w.New++
			for id, v := range in[i].Prism.Values {
				w.Best[id] = max(w.Best[id], v)
			}
		}
		p := prism.Skills(plays)
		if p == nil {
			continue
		}
		w.Rating[prism.Overall] = p.Overall
		for _, s := range p.Skills {
			w.Rating[s.ID] = s.Rating
		}
		out = append(out, w)
	}
	return out
}

type weekChart struct {
	Name lang.Text
	Gain string // over the last week
	SVG  template.HTML
}

type weeksView struct {
	Charts []weekChart // the overall rating first
	Since  time.Time   // the last week
}

// weeksOf is the charts of prismWeeks, nil if there is only one week. They share one scale.
func weeksOf(l lang.Lang, ws []prismWeek) *weeksView {
	if len(ws) < 2 {
		return nil
	}
	last, before := ws[len(ws)-1], ws[len(ws)-2]
	points := func(id int) (out []pt) {
		for _, w := range ws {
			p := pt{Label: l.Short(w.Start), Y: math.NaN()}
			if v := w.Rating[id]; v > 0 {
				p.Y = v
				p.Tip = l.T("week of %s: %s", "неделя с %s: %s", l.Day(w.Start), l.Fixed(v, 2)) + ", "
				if w.New == 0 {
					p.Tip += l.T("no new plays", "новых скоров нет")
				} else {
					p.Tip += l.T("strongest play of the week %s, plays rated %d", "сильнейший скор недели %s, засчитано скоров %d", l.Fixed(w.Best[id], 2), w.New)
				}
			}
			out = append(out, p)
		}
		return out
	}
	gain := func(id int) string {
		if before.Rating[id] == 0 {
			return ""
		}
		d := math.Round(100*(last.Rating[id]-before.Rating[id])) / 100
		switch {
		case d > 0:
			return "+" + l.Fixed(d, 2)
		case d < 0:
			return "−" + l.Fixed(-d, 2)
		}
		return "0"
	}
	v := &weeksView{Since: last.Start}
	var all []pt
	for id := range last.Rating {
		all = append(all, points(id)...)
	}
	for id := range last.Rating {
		n := prismNames[id][0]
		if id == prism.Overall {
			n = lang.Text{EN: "Overall", RU: "Общий"}
		}
		if svg := lineSVGOn(l, l.Of(n), "", points(id), 400, 190, math.NaN(), "", all); svg != "" {
			v.Charts = append(v.Charts, weekChart{n, gain(id), svg})
		}
	}
	return v
}

// mainSkills names the skills that make up most of a map's difficulty, the strongest first.
func mainSkills(l lang.Lang, m analysis.MapProfile) string {
	var ids []int
	for id := prism.Chordstream; id <= prism.LN; id++ {
		if m.Prism[id] > 0 && m.Prism[id] >= 0.9*m.Prism[prism.Overall] {
			ids = append(ids, id)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return m.Prism[ids[i]] > m.Prism[ids[j]] })
	var out []string
	for _, id := range ids {
		out = append(out, l.Of(prismNames[id][0]))
	}
	return strings.Join(out, ", ")
}
