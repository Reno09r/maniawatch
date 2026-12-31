package web

import (
	"math"
	"sort"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/prism"
	"github.com/Reno09r/maniawatch/internal/store"
)

const trainMaps = 3 // maps under one piece of advice

// Advice is one thing to work on: what the scores show and what to do about it.
type Advice struct {
	Title string
	Why   []string
	Do    string
	Maps  []TrainMap
	More  bool // the maps page has more of these
}

type TrainMap struct {
	store.Map
	Note string
}

// Train is the advice: the offset, then what the scores prove, then the skills that have hardly been played. Everything in it comes from the scores; what they do not show is in Fine and Early.
type Train struct {
	Funnel
	Items       []Advice
	Fine, Early string // what was checked and is no problem, and what there is too little data for
}

// form is what the profile page already knows about the player.
type form struct {
	P      Profile
	Cols   []analysis.ColumnRow
	Off    analysis.Offsets
	Says   []string // about the offset, see offsetSays
	Tired  Fatigue
	Speed  []analysis.SpeedRow
	Skills *prismView
}

func trainOf(l lang.Lang, f form, scores []store.Score, lib []store.Map) Train {
	var t Train
	var fine, early []string
	played := map[string]bool{}
	for _, sc := range scores {
		played[sc.BeatmapMD5] = true
	}
	// For the skills, maps within reach are those that at 95% are worth no more than the player's strongest play.
	strongest := strongestPlay(rated(scores, f.P.Keys))
	var reach []store.Map
	for _, m := range lib {
		if m.Profile.Prism[prism.Overall] <= strongest {
			reach = append(reach, m)
		}
	}

	switch {
	case f.Off.NeedOffset():
		t.Items = append(t.Items, Advice{Title: l.T("The offset first", "Сначала оффсет"), Why: f.Says[:1]})
	case f.Off.Calm.N < 10:
		early = append(early, l.T("the offset", "оффсет"))
	default:
		fine = append(fine, l.T("the offset", "оффсет"))
	}

	var untried []Advice
	for _, s := range lowSkills(f, scores, lib) {
		if a := s.advice(l, f, reach, played, strongest); s.proven() {
			t.Items = append(t.Items, a)
		} else {
			untried = append(untried, a)
		}
	}

	if cols, _ := columnSays(l, f.Cols); len(cols) > 0 {
		t.Items = append(t.Items, columnAdvice(l, f, cols[0]))
	} else if f.P.Scores >= 10 {
		fine = append(fine, l.T("the difference between columns", "разница между колонками"))
	} else {
		early = append(early, l.T("the columns", "колонки"))
	}

	weak := f.P.weakest()
	var maps []Pick
	maps, t.Funnel = picks(f.P, lib, played, patternShare(weak.ID))
	if weak.N > 0 && weak.Acc < f.P.All.Acc-1 {
		t.Items = append(t.Items, patternAdvice(l, f, weak, maps))
	}

	if g := f.Off.Gap; g.Sure() && math.Abs(g.Mean) >= 3 {
		a := Advice{Title: l.T("Dense sections: %s ms later", "Плотные места: на %s мс позже", intn(g.Mean)),
			Why: []string{l.T("On dense sections you press %s ms later than on calm ones. The offset does not cure this.", "На плотных местах жмёшь на %s мс позже, чем на спокойных. Оффсет это не лечит.", intn(g.Mean))}}
		if g.Mean < 0 {
			a = Advice{Title: l.T("Dense sections: %s ms earlier", "Плотные места: на %s мс раньше", intn(-g.Mean)),
				Why: []string{l.T("On dense sections you press %s ms earlier than on calm ones. The offset does not cure this.", "На плотных местах жмёшь на %s мс раньше, чем на спокойных. Оффсет это не лечит.", intn(-g.Mean))}}
		}
		if f.P.Comfort > 0 {
			a.Do = l.T("Work at about %d notes/s: up to there your accuracy stays at 90%% or higher. Go denser once the presses there are even.", "Работай примерно на %d нот/с: до этой плотности точность держится от 90%%. Плотнее бери, когда нажатия там станут ровными.", f.P.Comfort)
		}
		t.Items = append(t.Items, a)
	}

	switch {
	case f.Tired.Found():
		t.Items = append(t.Items, Advice{Title: l.T("A break after map %d", "Перерыв после %d-й карты", f.Tired.After), Why: f.Tired.says(l)})
	case f.Tired.After == 0:
		early = append(early, l.T("fatigue", "усталость"))
	default:
		fine = append(fine, l.T("fatigue", "усталость"))
	}
	t.Items = append(t.Items, untried...)
	t.Fine, t.Early = strings.Join(fine, ", "), strings.Join(early, ", ")
	return t
}

// lowSkill is a Prism skill that is lower than usual next to the player's strongest one.
type lowSkill struct {
	prismRow
	Counts bool         // whether it is in the overall rating
	Strong float64      // the share of the skill in a map from which the map counts as one for this skill
	Played int          // maps of this skill among the played ones
	Diff   analysis.Est // accuracy on them minus the expected one
}

// proven means that the accuracy on maps of the skill shows a weakness. A low rating alone may mean that they were not played.
func (s lowSkill) proven() bool { return s.Diff.Sure() && s.Diff.Mean < 0 }

// skillShare is how much of a map's difficulty is in this skill.
func skillShare(id int) func(store.Map) float64 {
	return func(m store.Map) float64 {
		if m.Profile.Prism[prism.Overall] <= 0 {
			return 0
		}
		return m.Profile.Prism[id] / m.Profile.Prism[prism.Overall]
	}
}

// lowSkills is at most two of them, the lowest first. The skills have different scales: Bracket is low on almost any map.
// So each is compared with its usual share in the maps of the library and not with the other skills directly.
// LN is left out: most maps have no hold notes to speak of.
func lowSkills(f form, scores []store.Score, lib []store.Map) []lowSkill {
	if f.Skills == nil {
		return nil
	}
	top := 0.0
	for _, r := range f.Skills.Rows {
		if r.ID != prism.LN {
			top = max(top, r.Rating)
		}
	}
	type low struct {
		lowSkill
		rel float64
	}
	var lows []low
	for i, r := range f.Skills.Rows {
		var shares []float64
		for _, m := range lib {
			if x := skillShare(r.ID)(m); x > 0 {
				shares = append(shares, x)
			}
		}
		if r.ID == prism.LN || len(shares) < 50 {
			continue
		}
		sort.Float64s(shares)
		if rel := r.Rating / top / shares[len(shares)/2]; rel < 1 {
			lows = append(lows, low{lowSkill{prismRow: r, Counts: i < 4, Strong: shares[len(shares)*3/4]}, rel})
		}
	}
	sort.SliceStable(lows, func(i, j int) bool { return lows[i].rel < lows[j].rel })

	by := map[string]store.Map{}
	for _, m := range lib {
		by[m.MD5] = m
	}
	var out []lowSkill
	for _, x := range lows[:min(2, len(lows))] {
		s, seen, tried := x.lowSkill, map[string]bool{}, map[string]bool{}
		var diff []float64
		for _, sc := range scores { // the latest score on each map
			m, ok := by[sc.BeatmapMD5]
			if !ok || sc.Status != "ok" || skillShare(s.ID)(m) < s.Strong {
				continue
			}
			tried[m.MD5] = true
			if sc.Mods != "" || seen[m.MD5] { // the expected accuracy is for the map as it is
				continue
			}
			seen[m.MD5] = true
			if want, ok := f.P.expect(m.Profile); ok {
				diff = append(diff, sc.Acc-want)
			}
		}
		s.Played = len(tried)
		if len(diff) > 0 {
			s.Diff = analysis.Estimate(diff)
		}
		out = append(out, s)
	}
	return out
}

// advice marks the maps it suggests as played, so that the next skill gets others. reach is the maps worth at most strongest.
func (s lowSkill) advice(l lang.Lang, f form, reach []store.Map, played map[string]bool, strongest float64) Advice {
	name := l.Of(s.Name)
	a := Advice{Title: name + ": " + l.Of(s.Note)}
	why := l.T("The rating is %s, with %s overall.", "Рейтинг %s при общем %s.", l.Fixed(s.Rating, 2), l.Fixed(f.Skills.Overall, 2))
	if !s.Counts {
		why += l.T(" It is not in the overall rating yet: that takes the four strongest skills.", " В общий рейтинг он пока не входит: туда идут четыре сильнейших навыка.")
	}
	a.Why = append(a.Why, why)
	switch {
	case s.Played == 0:
		a.Why = append(a.Why, l.T("You have not played a single map where %s stands out, so this is untried rather than proven weak.", "Карт, где %s выражен, ты не сыграл ни одной. Так что это скорее неизведанное место, чем доказанная слабость.", name))
	case s.Diff.N < 10:
		a.Why = append(a.Why, l.T("Maps played where %s stands out: %d. That is too few to call it a weakness.", "Сыграно карт, где %s выражен: %d. Этого мало, чтобы назвать его слабостью.", name, s.Played))
	case s.proven():
		a.Why = append(a.Why, l.T("This is a real weakness: on %d maps where it stands out your accuracy is %s points lower than expected for their difficulty.", "Это настоящая слабость: на %d картах, где он выражен, точность на %s п.п. ниже ожидаемой для их трудности.", s.Diff.N, l.Num(-s.Diff.Mean)))
	default:
		a.Why = append(a.Why, l.T("On maps where it stands out (%d) you play no worse than expected for their difficulty, so harder ones will raise the rating.", "На картах, где он выражен (%d), ты играешь не хуже ожидаемого для их трудности, так что рейтинг поднимут карты потруднее.", s.Diff.N))
	}
	// Easier maps first. A map worth much less than the rating would not move it.
	var found []store.Map
	for _, m := range reach {
		if !played[m.MD5] && skillShare(s.ID)(m) >= s.Strong && m.Profile.Prism[s.ID] >= 0.9*s.Rating {
			found = append(found, m)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		return found[i].Profile.Prism[prism.Overall] < found[j].Profile.Prism[prism.Overall]
	})
	for _, m := range found[:min(trainMaps, len(found))] {
		played[m.MD5] = true
		a.Maps = append(a.Maps, TrainMap{m, l.T("%s at 95%% is worth %s", "%s за 95%% — %s", name, l.Fixed(m.Profile.Prism[s.ID], 2))})
	}
	if len(found) == 0 {
		a.Do = l.T("Your library has no unplayed maps for this within reach: new ones are needed.", "В библиотеке нет несыгранных карт на это по твоим силам: нужны новые.")
		return a
	}
	a.Do = l.T("To play: maps where %s stands out more than in three quarters of your library and which at 95%% are worth no more than your strongest play (%s). A play counts above 90%% accuracy.", "Что сыграть: карты, где %s выражен сильнее, чем в трёх четвертях библиотеки, и которые за 95%% стоят не больше твоего сильнейшего скора (%s). Скор идёт в счёт с точности выше 90%%.", name, l.Fixed(strongest, 2))
	if len(found) < trainMaps {
		a.Do += l.T(" There are no more like that in the library: new ones are needed.", " Других таких в библиотеке нет, нужны новые.")
	}
	return a
}

func patternAdvice(l lang.Lang, f form, weak analysis.Named, maps []Pick) Advice {
	name := l.Of(analysis.PatternNames[weak.ID])
	a := Advice{Title: l.T("Pattern: ", "Паттерн: ") + name, More: true,
		Why: []string{l.T("The least accurate pattern: %s%% against %s%% overall.", "Точность тут ниже всего: %s%% при общей %s%%.", l.Num(weak.Acc), l.Num(f.P.All.Acc))}}
	for _, r := range f.Speed {
		if r.ID != weak.ID {
			continue
		}
		switch holds, fails := speedEdge(r); {
		case fails < 0: // no speed where it breaks down
		case holds < 0:
			a.Do = l.T("Do not raise the speed yet: even the slowest ones, with gaps of %s (%s), are at %s%%. First bring those to 90%%.", "Скорость пока не поднимай: даже самые медленные, с паузами %s (%s), идут на %s%%. Сначала доведи их до 90%%.", speedName(l, fails), speedBPM(l, fails), l.Num(r.Cells[fails].Acc))
		default:
			a.Do = l.T("Work at the edge: with gaps of %s (%s) you hold 90%%, with %s (%s) it is already %s%%.", "Работай на границе: на паузах %s (%s) держишь 90%%, на %s (%s) уже %s%%.", speedName(l, holds), speedBPM(l, holds), speedName(l, fails), speedBPM(l, fails), l.Num(r.Cells[fails].Acc))
		}
	}
	for _, x := range maps {
		if x.Share > 0 && len(a.Maps) < trainMaps {
			a.Maps = append(a.Maps, TrainMap{x.Map, l.T("about %s%% expected, %s: %s%% of the notes", "ждётся около %s%%, %s: %s%% нот", intn(x.Pred), name, l.Num(100*x.Share))})
		}
	}
	return a
}

func columnAdvice(l lang.Lang, f form, says ColumnSays) Advice {
	a := Advice{Title: says.Title, Why: says.Why[:min(2, len(says.Why))]}
	total := 0
	for _, c := range f.Cols {
		total += c.N
	}
	c := says.Row
	a.Why = append(a.Why, l.T("At the level of the others it would add about %s points to the whole accuracy.", "На уровне остальных она прибавила бы к общей точности около %s п.п.", l.Fixed(-c.Gap()*float64(c.N)/float64(max(1, total)), 1)))
	if f.P.Comfort > 0 {
		a.Do = l.T("Even it out on maps up to %d notes/s, where your accuracy stays at 90%% or higher.", "Выравнивай её на картах до %d нот/с, где точность держится от 90%%.", f.P.Comfort)
	}
	if p := c.Pattern; p.N > 0 && p.Other-p.Acc >= 2 && p.ID != analysis.PCalm {
		a.Do += l.T(" Start with %s: it falls behind most there.", " Начни там, где она отстаёт сильнее всего: %s.", l.Of(analysis.PatternNames[p.ID]))
		a.Do = strings.TrimSpace(a.Do)
	}
	return a
}
