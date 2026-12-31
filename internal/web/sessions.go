package web

import (
	"math"
	"sort"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/store"
)

// SessionGap is the break after which a new session begins.
const SessionGap = 30 * time.Minute

type Session struct {
	Start, End time.Time
	Scores     []store.Score // newest first
	Analyzed   int
	Notes      int
	Acc        float64 // average over notes
	MissPer1k  float64
	Mean, UR   float64 // averages over scores
	Max300     float64
}

// Sessions groups scores (newest first) into sessions.
func Sessions(scores []store.Score) []Session {
	var out []Session
	for _, sc := range scores {
		if n := len(out); n > 0 && out[n-1].Start.Sub(sc.Played) <= SessionGap {
			out[n-1].Scores = append(out[n-1].Scores, sc)
			out[n-1].Start = sc.Played
			continue
		}
		out = append(out, Session{Start: sc.Played, End: sc.Played, Scores: []store.Score{sc}})
	}
	for i := range out {
		s := &out[i]
		var accSum, mean, ur, m3 float64
		miss, nm, nu, n3 := 0, 0, 0, 0
		for _, sc := range s.Scores {
			if sc.Status != "ok" {
				continue
			}
			s.Analyzed++
			s.Notes += sc.Notes
			accSum += sc.Acc * float64(sc.Notes)
			miss += sc.Miss
			if !math.IsNaN(sc.Mean) {
				mean += sc.Mean
				nm++
			}
			if !math.IsNaN(sc.UR) {
				ur += sc.UR
				nu++
			}
			if !math.IsNaN(sc.Max300) {
				m3 += sc.Max300
				n3++
			}
		}
		s.Acc, s.MissPer1k, s.Mean, s.UR, s.Max300 = math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()
		if s.Notes > 0 {
			s.Acc = accSum / float64(s.Notes)
			s.MissPer1k = float64(miss) / float64(s.Notes) * 1000
		}
		if nm > 0 {
			s.Mean = mean / float64(nm)
		}
		if nu > 0 {
			s.UR = ur / float64(nu)
		}
		if n3 > 0 {
			s.Max300 = m3 / float64(n3)
		}
	}
	return out
}

// TrendText compares the last session with several previous ones.
func TrendText(l lang.Lang, ss []Session) []string {
	var done []Session
	for _, s := range ss {
		if s.Analyzed > 0 {
			done = append(done, s)
		}
	}
	if len(done) < 2 {
		return []string{l.T("A comparison needs at least two sessions with analysed scores.", "Для сравнения нужно хотя бы две сессии с разобранными скорами.")}
	}
	last := done[0]
	prev := done[1:]
	if len(prev) > 5 {
		prev = prev[:5]
	}
	avg := func(f func(Session) float64) float64 {
		s, n := 0.0, 0
		for _, x := range prev {
			if v := f(x); !math.IsNaN(v) {
				s += v
				n++
			}
		}
		if n == 0 {
			return math.NaN()
		}
		return s / float64(n)
	}
	pa := avg(func(s Session) float64 { return s.Acc })
	pm := avg(func(s Session) float64 { return s.MissPer1k })
	pu := avg(func(s Session) float64 { return s.UR })
	var out []string
	word := l.T("the average of the %d before it", "%d предыдущих", len(prev))
	if len(prev) == 1 {
		word = l.T("the one before it", "предыдущую")
	}
	d := last.Acc - pa
	switch {
	case math.IsNaN(d):
	case d >= 0.5:
		out = append(out, l.T("The last session is more accurate than %s: %s%% against %s%%.", "Последняя сессия точнее, чем в среднем за %s: %s%% против %s%%.", word, l.Num(last.Acc), l.Num(pa)))
	case d <= -0.5:
		out = append(out, l.T("The last session is weaker than %s: %s%% against %s%%.", "Последняя сессия слабее, чем в среднем за %s: %s%% против %s%%.", word, l.Num(last.Acc), l.Num(pa)))
	default:
		out = append(out, l.T("Accuracy is level with past sessions: %s%%.", "Точность на уровне прошлых сессий: %s%%.", l.Num(last.Acc)))
	}
	if !math.IsNaN(pm) && pm > 0 {
		r := last.MissPer1k / pm
		if r <= 0.8 {
			out = append(out, l.T("Fewer misses: %s per 1000 notes against %s.", "Миссов стало меньше: %s на 1000 нот против %s.", l.Num(last.MissPer1k), l.Num(pm)))
		} else if r >= 1.25 {
			out = append(out, l.T("More misses: %s per 1000 notes against %s.", "Миссов стало больше: %s на 1000 нот против %s.", l.Num(last.MissPer1k), l.Num(pm)))
		}
	}
	if !math.IsNaN(pu) && !math.IsNaN(last.UR) {
		if last.UR < pu*0.92 {
			out = append(out, l.T("Timing is steadier: UR %d against %d.", "Тайминг ровнее: UR %d против %d.", int(last.UR+0.5), int(pu+0.5)))
		} else if last.UR > pu*1.08 {
			out = append(out, l.T("Timing has loosened: UR %d against %d.", "Тайминг расползся: UR %d против %d.", int(last.UR+0.5), int(pu+0.5)))
		}
	}
	return out
}

// Habits is what repeats in the latest analyses rather than in a single score. Early and late are judged only by the first
// fresh of them, those played since the offset was changed.
func Habits(l lang.Lang, results []*analysis.Result, fresh int) []string {
	if len(results) < 3 {
		return nil
	}
	n := len(results)
	var out []string
	count := func(f func(*analysis.Result) bool) int {
		c := 0
		for _, r := range results {
			if f(r) {
				c++
			}
		}
		return c
	}
	need := (n*6 + 9) / 10 // 60% of the scores
	if c := count(func(r *analysis.Result) bool {
		return r.Density.Dense.N > 0 && r.Density.Light.N > 0 && r.Density.Light.Acc-r.Density.Dense.Acc > 3
	}); c >= need {
		out = append(out, l.T("Accuracy drops on dense parts in %d of the last %d scores. The main thing to work on is reading dense sections.", "На плотных местах точность проседает в %d из %d последних скоров. Главная зона роста: чтение плотных кусков.", c, n))
	}
	if timed := results[:min(fresh, n)]; len(timed) >= 3 {
		late, early, n := 0, 0, len(timed)
		for _, r := range timed {
			if r.All.Mean >= 4 {
				late++
			} else if r.All.Mean <= -4 {
				early++
			}
		}
		if need := (n*6 + 9) / 10; late >= need {
			out = append(out, l.T("You press late in %d of %d scores.", "Жмёшь поздно в %d из %d скоров.", late, n))
		} else if early >= need {
			out = append(out, l.T("You press early in %d of %d scores, the offset is worth checking.", "Жмёшь рано в %d из %d скоров, стоит проверить оффсет.", early, n))
		}
	}
	// hands
	left, right := 0, 0
	colMiss := map[int]int{}
	totalMiss := 0
	for _, r := range results {
		k := r.Map.Keys
		half := k / 2
		for i, c := range r.Columns {
			if i < half {
				left += c.Miss
			}
			if i >= k-half {
				right += c.Miss
			}
			if k == results[0].Map.Keys {
				colMiss[c.Col] += c.Miss
			}
		}
		totalMiss += r.All.Miss
	}
	if totalMiss >= 20 {
		mx, mn, side := left, right, l.T("Left", "Левая")
		if right > left {
			mx, mn, side = right, left, l.T("Right", "Правая")
		}
		if float64(mx) >= 1.4*math.Max(1, float64(mn)) {
			out = append(out, l.T("%s hand is steadily weaker: %s against %d.", "%s рука стабильно слабее: %s против %d.", side, l.Misses(mx), mn))
		}
		type cm struct{ col, n int }
		var cs []cm
		for c, m := range colMiss {
			cs = append(cs, cm{c, m})
		}
		sort.Slice(cs, func(i, j int) bool { return cs[i].n > cs[j].n || cs[i].n == cs[j].n && cs[i].col < cs[j].col })
		if len(cs) > 0 && float64(cs[0].n) >= 0.25*float64(totalMiss) {
			out = append(out, l.T("You miss most often in column %d: %d of %d.", "Чаще всего миссуешь в колонке %d: %d из %d.", cs[0].col, cs[0].n, totalMiss))
		}
	}
	// chords
	var s1m, s1n, smm, smn int
	for _, r := range results {
		s1m += r.Chords[0].Miss
		s1n += r.Chords[0].N
		for _, c := range r.Chords[1:] {
			smm += c.Miss
			smn += c.N
		}
	}
	if s1n >= 100 && smn >= 100 {
		a, b := float64(s1m)/float64(s1n), float64(smm)/float64(smn)
		if b > a*1.5 && smm >= 10 {
			out = append(out, l.T("You drop chords more often than single notes: %s%% misses against %s%%.", "Аккорды теряешь чаще одиночных: %s%% миссов против %s%%.", l.Num(b*100), l.Num(a*100)))
		}
	}
	// hold notes
	var lm, ln, tm, tn int
	for _, r := range results {
		lm += r.Types.LNHead.Miss + r.Types.LNTail.Miss
		ln += r.Types.LNHead.N + r.Types.LNTail.N
		tm += r.Types.Tap.Miss
		tn += r.Types.Tap.N
	}
	if ln >= 100 && tn > 0 {
		a, b := float64(lm)/float64(ln), float64(tm)/float64(tn)
		if a > b*1.5 && lm >= 10 {
			out = append(out, l.T("Hold notes go worse than ordinary ones: %s%% misses against %s%%.", "Лонг-ноты даются хуже обычных: %s%% миссов против %s%%.", l.Num(a*100), l.Num(b*100)))
		}
	}
	if len(out) == 0 {
		out = append(out, l.T("No steady weak spots in the latest scores.", "Устойчивых слабых мест в последних скорах не видно."))
	}
	return out
}
