package web

import (
	"fmt"
	"math"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
)

// ColumnSays is the finding about one column in plain words.
type ColumnSays struct {
	Title string
	Why   []string
	Row   analysis.ColumnRow
}

// columnSays explains the weak columns, worst first, and briefly names the strong ones.
// A weak column is worse than the others on the same notes too, and steadily so from score to score.
func columnSays(l lang.Lang, rows []analysis.ColumnRow) (weak []ColumnSays, good string) {
	var best []string
	for _, c := range rows {
		if c.Own.Sure() && c.Own.Mean > 0 && c.Gap() >= 1 {
			best = append(best, fmt.Sprintf("%d (%s%%)", c.Col, l.Num(c.Acc)))
		}
	}
	for i := len(rows) - 1; i >= 0; i-- {
		c := rows[i]
		if !c.Own.Sure() || c.Own.Mean > 0 || c.Gap() > -1 {
			continue
		}
		weak = append(weak, ColumnSays{
			Row:   c,
			Title: l.T("Column %d: %s%%", "Колонка %d: %s%%", c.Col, l.Num(c.Acc)),
			Why:   append([]string{l.T("On the same notes the other columns give %[1]s%%, so it is the finger and not the maps. Worse than the rest in %[2]d of %[4]d scores.", "На таких же нотах остальные колонки дают %s%%, так что дело в пальце, а не в картах. Хуже остальных в %d %s из %d.", l.Num(c.Fair), c.Own.Same, lang.Plural(c.Own.Same, "скоре", "скорах", "скорах"), c.Own.N)}, columnWhy(l, c)...),
		})
	}
	switch {
	case len(best) > 0:
		good = l.T("Best: columns ", "Лучше всего: колонки ") + strings.Join(best, ", ") + "."
		if len(best) == 1 {
			good = l.T("Best: column ", "Лучше всего: колонка ") + best[0] + "."
		}
	case len(weak) == 0:
		good = l.T("There is no steady difference between the columns.", "Устойчивой разницы между колонками не видно.")
	}
	return weak, good
}

func columnWhy(l lang.Lang, c analysis.ColumnRow) []string {
	var out []string
	early, late := c.Causes[analysis.CEarly], c.Causes[analysis.CLate]
	near, none := c.Causes[analysis.CWrongCol], c.Causes[analysis.CNoPress]

	if c.MissRate > 1.3*c.Rest.MissRate && c.Miss >= 20 {
		t := l.T("Misses are %s%% against %s%% for the rest: late %d, early %d, probably hit the neighbouring column %d, no press %d.", "Миссов %s%% против %s%% у остальных: поздно %d, рано %d, похоже, нажал соседнюю %d, не нажал %d.", l.Num(100*c.MissRate), l.Num(100*c.Rest.MissRate), late, early, near, none)
		switch {
		case float64(late) > 1.4*float64(early):
			t += l.T(" You are late more often.", " Чаще опаздываешь.")
		case float64(early) > 1.4*float64(late):
			t += l.T(" You rush more often.", " Чаще торопишься.")
		default:
			t += l.T(" Early and late are almost equal: the finger loses the rhythm rather than just lagging.", " Рано и поздно почти поровну: палец сбивается с ритма, а не просто опаздывает.")
		}
		out = append(out, t)
	}

	if d := analysis.HitLoss(c.Group) - analysis.HitLoss(c.Rest); d >= 0.5 {
		t := l.T("Another %s points are lost to inaccurate presses.", "Ещё %s п.п. теряются на неточных нажатиях.", l.Num(d))
		if c.SD > 1.1*c.Rest.SD {
			t += l.T(" The spread is %s ms against %s: your presses are uneven.", " Разброс %s мс против %s: жмёшь неровно.", intn(c.SD), intn(c.Rest.SD))
		}
		if math.Abs(c.Mean) >= 4 && c.Bias >= 0.1 {
			dir := l.T("late", "поздно")
			if c.Mean < 0 {
				dir = l.T("early", "рано")
			}
			t += l.T(" On average you press %s by %s ms, which costs %s points.", " В среднем жмёшь %s на %s мс, это стоит %s п.п.", dir, intn(math.Abs(c.Mean)), l.Num(c.Bias))
		}
		out = append(out, t)
	}

	if p := c.Pattern; p.N > 0 && p.Other-p.Acc >= 2 {
		where := l.T("on ", "там, где ") + l.Of(analysis.PatternNames[p.ID])
		if p.ID == analysis.PCalm {
			where = l.T("even on calm sections", "даже на спокойных местах")
		}
		t := l.T("It falls behind most %s: %s%% against %s%%.", "Сильнее всего отстаёт %s: %s%% против %s%%.", where, l.Num(p.Acc), l.Num(p.Other))
		if m := c.Move; m.N > 0 && m.Other-m.Acc >= 2 {
			if m.ID+1 == c.Col {
				t += l.T(" Repeating the same key is the hardest: %s%%.", " Труднее всего повтор той же клавиши: %s%%.", l.Num(m.Acc))
			} else {
				t += l.T(" Hitting it right after column %d is the hardest: %s%%.", " Труднее всего попасть сразу после колонки %d: %s%%.", m.ID+1, l.Num(m.Acc))
			}
		}
		out = append(out, t)
	}

	if c.Extra >= 1.3*c.RestExtra && c.Extra >= 20 {
		out = append(out, l.T("Stray presses: %s per 1000 notes against %s. The finger probably catches the key when there is no note.", "Лишних нажатий %s на 1000 нот против %s: похоже, палец цепляет клавишу, когда ноты нет.", intn(c.Extra), intn(c.RestExtra)))
	}
	return out
}

// tailSays is the columns where hold notes are released worse than elsewhere. Strong columns can have this too.
func tailSays(l lang.Lang, rows []analysis.ColumnRow) []string {
	var out []string
	for _, c := range rows {
		if c.Tail.N < 100 || c.RestTail.Acc-c.Tail.Acc < 2 {
			continue
		}
		t := l.T("You release hold notes in column %d at %s%% against %s%% for the rest", "Лонг-ноты в колонке %d отпускаешь на %s%% против %s%% у остальных", c.Col, l.Num(c.Tail.Acc), l.Num(c.RestTail.Acc))
		switch d := c.TailErr - c.RestTailErr; {
		case d >= 5:
			t += l.T(": you hold too long, %s ms on average", ": держишь слишком долго, в среднем %s мс", ms(c.TailErr))
		case d <= -5:
			t += l.T(": you release earlier than elsewhere, %s ms on average", ": отпускаешь раньше, чем в других, в среднем %s мс", ms(c.TailErr))
		}
		out = append(out, t+".")
	}
	return out
}
