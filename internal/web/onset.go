package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
)

// OnsetView is the start of a miss streak for the score page.
type OnsetView struct {
	analysis.Onset
	Title string
	Why   []string
	SVG   template.HTML // the three longest streaks have one
}

func onsets(l lang.Lang, r *analysis.Result) []OnsetView {
	var out []OnsetView
	for _, o := range analysis.Onsets(r) {
		v := OnsetView{Onset: o, Why: onsetWhy(l, o)}
		if o.N >= 3 {
			v.Title = l.T("a streak of %s", "серия, %s", l.Misses(o.N))
		} else {
			v.Title = l.T("a combo of %d broke", "сорвалось комбо %d", o.Combo)
		}
		out = append(out, v)
	}
	big := make([]int, len(out))
	for i := range big {
		big[i] = i
	}
	sort.SliceStable(big, func(a, b int) bool { return out[big[a]].N > out[big[b]].N })
	for _, i := range big[:min(3, len(big))] {
		o := &out[i]
		a, span := o.A-2500*r.Rate, 4000*r.Rate
		var in []analysis.HitRec
		for _, h := range r.Hits {
			if h.T >= a && h.T < a+span {
				in = append(in, h)
			}
		}
		o.SVG = fieldSVG(l, in, a, span, r.Map.Keys, o.A)
	}
	return out
}

// onsetWhy is the first miss and the signs before it. Only what the presses show.
func onsetWhy(l lang.Lang, o analysis.Onset) []string {
	first := l.T("First miss: column %d", "Первый мисс — колонка %d", o.First.Col+1)
	if o.First.Tail {
		first += l.T(", the end of a hold note", ", конец лонг-ноты")
	} else if p, ok := patternOne[o.First.Pattern]; ok {
		first += ", " + l.Of(p)
	}
	if o.First.Cause != analysis.CNone {
		first += ": " + l.Of(analysis.CauseNames[o.First.Cause])
	}
	out := []string{first + "."}
	if o.N >= 3 && len(o.Cols) > 0 {
		if len(o.Cols) == 1 {
			out[0] += l.T(" The whole streak is in this column.", " Вся серия в этой колонке.")
		} else {
			s := make([]string, 0, 3)
			for _, c := range o.Cols[:min(3, len(o.Cols))] {
				s = append(s, fmt.Sprint(c))
			}
			out[0] += l.T(" Columns missed most in the streak: ", " Чаще всего в серии промахивались колонки ") + strings.Join(s, ", ") + "."
		}
	}
	if o.Before.N < 4 {
		return append(out, l.T("There were almost no notes before it: the break came right after a pause.", "Перед этим нот почти не было: срыв на входе после паузы."))
	}
	calm := true
	if o.Pattern != analysis.PCalm && 2*o.Same >= o.Before.N {
		out = append(out, l.T("The two seconds before it were mostly %s.", "За две секунды до этого шли в основном %s.", l.Of(analysis.PatternNames[o.Pattern])))
	}
	if o.Was > 0 && o.Speed >= 1.3*o.Was && o.Speed-o.Was >= 1.5 {
		out, calm = append(out, l.T("The map sped up: from %s to %s notes per second.", "Карта ускорилась: с %s до %s нот в секунду.", l.Num(o.Was), l.Num(o.Speed))), false
	}
	if d := o.Drift(); d != 0 {
		dir := l.T("later", "позже")
		if d < 0 {
			dir = l.T("earlier", "раньше")
		}
		out, calm = append(out, l.T("Your presses were already drifting: %s ms %s than usual.", "Нажатия уже поплыли: на %s мс %s обычного.", intn(math.Abs(d)), dir)), false
	}
	if d := o.Usual.Acc - o.Before.Acc; d >= 5 {
		out, calm = append(out, l.T("Accuracy had dropped before the miss: %s%% against %s%% over the map.", "Точность просела ещё до мисса: %s%% против %s%% по карте.", l.Num(o.Before.Acc), l.Num(o.Usual.Acc))), false
	}
	if o.Held {
		out, calm = append(out, l.T("A hold note was being held at that moment.", "В этот момент держалась лонг-нота.")), false
	}
	if calm {
		out = append(out, l.T("The presses before it were all steady, so the break was sudden.", "По нажатиям перед этим всё было ровно, срыв внезапный."))
	}
	return out
}

// patternOne is the type of a single note; a calm section is not named, it says nothing about the miss.
var patternOne = map[int]lang.Text{analysis.PTrill: {EN: "a trill", RU: "трель"}, analysis.PBracket: {EN: "brackets", RU: "брекеты"}, analysis.PChordTrill: {EN: "a chordtrill", RU: "аккордовая трель"},
	analysis.PJack: {EN: "a jack", RU: "джек"}, analysis.PUnderLN: {EN: "a note under a hold", RU: "нота под лонг-нотой"}, analysis.PChordStream: {EN: "a chord in a stream", RU: "аккорд в потоке"}, analysis.PStream: {EN: "a stream", RU: "стрим"}}
