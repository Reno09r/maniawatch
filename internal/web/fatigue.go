package web

import (
	"fmt"
	"html/template"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

const (
	fatigueScores   = 500
	fatigueSessions = 5 // with fewer sessions there is nothing to compare
)

// PlaceRow is accuracy on maps in this place of a session against the average of the same session.
type PlaceRow struct {
	Name lang.Text
	analysis.Est
}

// Fatigue is after which map of a session accuracy drops.
type Fatigue struct {
	Rows     []PlaceRow
	After    int          // the most noticeable break; 0 means too few sessions
	Drop     analysis.Est // after the break minus before it, one number per session
	Chance   float64      // how often a drop like this comes up when maps are shuffled within sessions
	Sessions int
}

func (f Fatigue) Found() bool { return f.After > 0 && f.Drop.Mean < 0 && f.Chance < 0.05 }

var placeBins = []struct {
	to   int
	name lang.Text
}{{1, lang.Text{EN: "first", RU: "первая"}}, {3, same("2–3")}, {6, same("4–6")}, {10, same("7–10")}, {15, same("11–15")}, {1 << 30, lang.Text{EN: "16 and on", RU: "16 и дальше"}}}

func same(s string) lang.Text { return lang.Text{EN: s, RU: s} }

type play struct {
	pos  int     // position in the session
	diff float64 // accuracy minus the one expected for this density
}

func (s *Server) fatigue(player string, scores []store.Score, keys int) (Fatigue, error) {
	rs, err := s.Store.Results(player, keys, fatigueScores)
	if err != nil {
		return Fatigue{}, err
	}
	return findFatigue(plays(scores, rs, keys)), nil
}

// plays sorts the scores into sessions, from the first map of a session to the last.
// rs is the analyses of the scores on keys keys, newest first.
func plays(scores []store.Score, rs []*analysis.Result, keys int) [][]play {
	curve := curveOf(rs)
	var out [][]play
	i := 0
	for _, s := range Sessions(scores) {
		var ps []play
		left := s.Analyzed
		for _, sc := range s.Scores {
			if sc.Status != "ok" {
				continue
			}
			pos := left // how many maps had been played in the session by this score
			left--
			if sc.Keys != keys || i >= len(rs) {
				continue
			}
			if rs[i].OddWindows {
				i++
				continue
			}
			var m analysis.MapProfile
			for _, g := range rs[i].Segments {
				m.Segs = append(m.Segs, analysis.MapSeg{NPS: g.NPS, N: g.N})
			}
			i++
			if want, ok := predict(curve, m); ok {
				ps = append([]play{{pos, sc.Acc - want}}, ps...)
			}
		}
		out = append(out, ps)
	}
	return out
}

func findFatigue(ss [][]play) Fatigue {
	var f Fatigue
	bins := make([][]float64, len(placeBins))
	for _, ps := range ss {
		if len(ps) < 5 {
			continue
		}
		f.Sessions++
		avg := 0.0
		for _, p := range ps {
			avg += p.diff / float64(len(ps))
		}
		for _, p := range ps {
			b := 0
			for p.pos > placeBins[b].to {
				b++
			}
			bins[b] = append(bins[b], p.diff-avg)
		}
	}
	for i, x := range bins {
		if len(x) >= 5 {
			f.Rows = append(f.Rows, PlaceRow{placeBins[i].name, analysis.Estimate(x)})
		}
	}

	f.After, f.Drop = worstBreak(ss)
	if f.After == 0 {
		return f
	}
	// The break was picked as the worst of many, so the usual margin of error flatters it.
	// The honest check: shuffle the maps within sessions and look for the worst break again.
	const tries = 1000
	mixed := make([][]play, len(ss))
	for i, ps := range ss {
		mixed[i] = append([]play(nil), ps...)
	}
	rnd := rand.New(rand.NewPCG(1, 2)) // reloading the page does not change the answer
	hits, t := 0, f.Drop.Mean/f.Drop.SE
	for range tries {
		for _, ps := range mixed {
			rnd.Shuffle(len(ps), func(a, b int) { ps[a].diff, ps[b].diff = ps[b].diff, ps[a].diff })
		}
		if _, d := worstBreak(mixed); d.Mean/d.SE <= t {
			hits++
		}
	}
	f.Chance = float64(hits+1) / (tries + 1)
	return f
}

// worstBreak is the break after which accuracy drops most noticeably. Each session gives
// one difference, after minus before, otherwise long sessions would outweigh the rest.
func worstBreak(ss [][]play) (after int, drop analysis.Est) {
	best := math.Inf(1)
	for k := 3; ; k++ {
		var d []float64
		for _, ps := range ss {
			var a, b, na, nb float64
			for _, p := range ps {
				if p.pos <= k {
					a, na = a+p.diff, na+1
				} else {
					b, nb = b+p.diff, nb+1
				}
			}
			if na >= 2 && nb >= 2 {
				d = append(d, b/nb-a/na)
			}
		}
		if len(d) < fatigueSessions {
			return after, drop
		}
		if e := analysis.Estimate(d); e.SE > 0 && e.Mean/e.SE < best {
			best, after, drop = e.Mean/e.SE, k, e
		}
	}
}

func (f Fatigue) says(l lang.Lang) []string {
	switch {
	case f.After == 0:
		return []string{l.T("Too early to judge: at least 5 long sessions are needed.", "Пока рано судить: нужно хотя бы 5 длинных сессий.")}
	case f.Found():
		return []string{
			l.T("After map %d accuracy drops by %s points on average. Take a break there.", "После %d-й карты точность падает в среднем на %s п.п. Сделай здесь перерыв.", f.After, l.Num(-f.Drop.Mean)),
			l.T("This happened in %d of %d sessions. By chance a drop like this comes up %s%% of the time.", "Так было в %d сессиях из %d. Случайно такое падение выходит в %s%% случаев.", f.Drop.Same, f.Drop.N, l.Num(100*f.Chance)),
		}
	}
	out := []string{l.T("No drop in accuracy over a session is visible, so there is no need yet for a break after a set number of maps.", "Падения точности по ходу сессии не видно, перерыв по числу карт пока не нужен.")}
	if f.Drop.Mean < 0 {
		out = append(out, l.T("The closest to one is after map %d: accuracy is %s points lower from there on, in %d of %d sessions. But a difference like this also comes up by chance, %s%% of the time.", "Ближе всего к нему граница после %d-й карты: дальше точность ниже на %s п.п., так было в %d сессиях из %d. Но такая разница выходит и случайно, в %s%% случаев.",
			f.After, l.Num(-f.Drop.Mean), f.Drop.Same, f.Drop.N, intn(100*f.Chance)))
	}
	return append(out, l.T("A drop smaller than %s points cannot be made out over this many sessions. Once it shows, advice on which map to rest after will appear here and on the scores page.", "Если падение меньше %s п.п., на стольких сессиях его не разглядеть. Когда оно станет заметным, здесь и на странице скоров появится совет, после какой карты отдохнуть.", l.Num(2.5*f.Drop.SE)))
}

// breakNow is advice for the session going on right now.
func (f Fatigue) breakNow(l lang.Lang, played int) string {
	if !f.Found() || played < f.After {
		return ""
	}
	return l.T("Time for a break: this session already has %d maps, and after map %d your accuracy is usually %s points lower.", "Пора сделать перерыв: в этой сессии карт уже %d, а после %d-й точность у тебя обычно ниже на %s п.п.", played, f.After, l.Num(-f.Drop.Mean))
}

// offsetSays is what to do about the shifts: the offset moves all columns at once and will not fix one finger.
func offsetSays(l lang.Lang, o analysis.Offsets, moved store.Offset) []string {
	late := func(x float64) string {
		if x < 0 {
			return l.T("early", "рано")
		}
		return l.T("late", "поздно")
	}
	abs := func(x float64) string { return intn(math.Abs(x)) }
	var out, cols []string
	calm := false
	for _, c := range o.Columns {
		if !c.Off() {
			continue
		}
		cols = append(cols, fmt.Sprint(c.Col))
		t := l.T("You press column %d %s by %s ms, in %d of %d scores.", "Колонку %d жмёшь %s на %s мс, так в %d скорах из %d.", c.Col, late(c.All.Mean), abs(c.All.Mean), c.All.Same, c.All.N)
		if c.Habit() {
			calm = true
			t += l.T(" On calm sections too (%s ms), so it is not only speed: the finger itself presses %s.", " На спокойных местах тоже (%s мс), значит дело не только в скорости: палец сам жмёт %s.", ms(c.Calm.Mean), late(c.All.Mean))
		} else {
			t += l.T(" On calm sections this is gone: the finger slips at speed.", " На спокойных местах этого нет, палец сбивается на скорости.")
		}
		out = append(out, t)
	}
	if len(cols) > 0 {
		what := l.T("take easier maps with the same layout and raise the density only once these columns run evenly.", "возьми карты полегче с той же раскладкой и поднимай плотность, только когда эти колонки идут ровно.")
		if calm {
			what = l.T("practise light maps with chords and make sure the presses there line up with the other fingers.", "погоняй лёгкие карты с аккордами и следи, чтобы нажатия там совпадали с остальными пальцами.")
		}
		noun := l.T("column", "колонкой")
		if len(cols) > 1 {
			noun = l.T("columns", "колонками")
		}
		out = append(out, l.T("What to do about %s %s: %s Hitting evenly there, the same presses would give %s points more accuracy, not counting misses.", "Что делать с %s %s: %s Если попадать там ровно, с теми же нажатиями точность была бы выше на %s п.п., не считая миссов.", noun, strings.Join(cols, l.T(" and ", " и ")), what, l.Num(o.Gain)))
	}

	var head string
	switch {
	case o.Calm.N < 10 && !moved.At.IsZero():
		head = l.T("The offset was changed from %s to %s ms on %s. It is judged only by the scores after that: %d of the 10 needed so far.", "Оффсет изменён с %s на %s мс, %s. Он оценивается только по скорам после этого: пока их %d из нужных 10.", l.Num(moved.Was), l.Num(moved.Now), l.Short(moved.At), o.Calm.N)
	case o.Calm.N < 10:
		head = l.T("Too early to judge the offset: not enough scores.", "Про оффсет судить рано: мало скоров.")
	case o.NeedOffset():
		head = l.T("Shift the offset by %s ms from the current one. On calm sections you press %s by %s ms with all columns at once. In lazer this is Audio offset in the audio settings.", "Сдвинь оффсет на %s мс от нынешнего. На спокойных местах жмёшь %s на %s мс всеми колонками сразу. В lazer это Audio offset в настройках звука.", ms(-o.Calm.Mean), late(o.Calm.Mean), abs(o.Calm.Mean))
	default:
		head = l.T("Leave the offset alone: on calm sections of the last %d scores the average error is only %s ms.", "Оффсет не трогай: на спокойных местах последних %d скоров средняя ошибка всего %s мс.", o.Calm.N, ms(o.Calm.Mean))
	}
	out = append([]string{head}, out...)
	if o.Gap.Sure() && math.Abs(o.Gap.Mean) >= 3 {
		if o.Gap.Mean > 0 {
			out = append(out, l.T("On dense sections everything goes another %s ms later. That is not the offset: you are falling behind the map.", "На плотных местах всё уходит ещё на %s мс позже. Это не оффсет: не успеваешь за картой.", abs(o.Gap.Mean)))
		} else {
			out = append(out, l.T("On dense sections everything goes %s ms earlier: you rush. The offset will not help here.", "На плотных местах всё уходит на %s мс раньше: торопишься. Оффсет тут не поможет.", abs(o.Gap.Mean)))
		}
	}
	if o.Hands.Sure() && math.Abs(o.Hands.Mean) >= 3 {
		a, b := l.T("Left", "Левая"), l.T("right", "правой")
		if o.Hands.Mean < 0 {
			a, b = l.T("Right", "Правая"), l.T("left", "левой")
		}
		out = append(out, l.T("%s hand is %s ms later than the %s on average.", "%s рука в среднем на %s мс позже %s.", a, abs(o.Hands.Mean), b))
	}
	return out
}

// lrBar is a bar to the left or right of the middle of a cell, max is the value at the edge.
func lrBar(x, max float64) template.CSS {
	if math.IsNaN(x) {
		return "display:none"
	}
	w := 50 * math.Min(1, math.Abs(x)/max)
	left := 50.0
	if x < 0 {
		left -= w
	}
	return template.CSS(fmt.Sprintf("left:%.1f%%;width:%.1f%%", left, w))
}
