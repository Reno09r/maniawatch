package web

import (
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/lang"
)

// Pattern is an article of the guide. The diagram is a string: rows from bottom to top separated by "/", column numbers in a row,
// "3~5" is a hold note in column 3 that lasts 5 rows, parts of a row with hold notes are separated by commas.
type Pattern struct {
	Slug       string
	Name, Text lang.Text
	Step       float64 // ms between rows, 0 means sixteenth
	Rows       string
	Key        string // the columns that form the pattern; empty means all

	SVG  template.HTML
	Seen []analysis.CauseCount // how the program itself types the main notes of the diagram, most frequent first
}

type patternGroup struct {
	Name  lang.Text
	Items []*Pattern
}

const sixteenth = 88 // a quarter of a beat at 170 BPM

// patternMain is the article that shows a type of the program in its pure form.
var patternMain = map[int]string{analysis.PTrill: "trill", analysis.PBracket: "bracket", analysis.PChordTrill: "chordtrill", analysis.PJack: "jack", analysis.PUnderLN: "under", analysis.PChordStream: "chordstream", analysis.PStream: "stream", analysis.PCalm: "calm"}

var patternBook = drawBook([]patternGroup{
	{lang.Text{EN: "One note at a time", RU: "По одной ноте"}, []*Pattern{
		{Slug: "stream", Name: lang.Text{EN: "Stream", RU: "Стрим"}, Rows: "1/5/3/6/2/7/4/1/6/3", Text: lang.Text{
			EN: "Single notes in an even flow, each in a new column.",
			RU: "Одиночные ноты идут ровно и подряд, каждая в новой колонке."}},
		{Slug: "burst", Name: lang.Text{EN: "Burst", RU: "Бёрст"}, Step: 44, Rows: "2/5/3/6/1////////4/7/2/5/3", Text: lang.Text{
			EN: "A short run faster than the main rhythm, then a pause.",
			RU: "Короткая очередь быстрее основного ритма, потом пауза."}},
		{Slug: "roll", Name: lang.Text{EN: "Roll", RU: "Ролл"}, Rows: "1/2/3/4/5/6/7/1/2/3", Text: lang.Text{
			EN: "Notes run across the columns in one direction, edge to edge, and start again. The fingers press in order, like a wave.",
			RU: "Ноты бегут по колонкам в одну сторону, от края до края и снова. Пальцы нажимают по порядку, как волна."}},
		{Slug: "staircase", Name: lang.Text{EN: "Staircase", RU: "Лестница"}, Rows: "2/3/4/5/6/7/6/5/4/3", Text: lang.Text{
			EN: "Like a roll, but it turns back at the edge. At the turn a finger comes back after one note.",
			RU: "То же, что ролл, но у края разворачивается обратно. На развороте палец возвращается через одну ноту."}},
		{Slug: "trill", Name: lang.Text{EN: "Two-handed trill", RU: "Трель двумя руками"}, Rows: "2/6/2/6/2/6/2/6/2/6", Text: lang.Text{
			EN: "Two columns in turn: left, right, left, right.",
			RU: "Две колонки по очереди: левая, правая, левая, правая."}},
		{Slug: "trill1", Name: lang.Text{EN: "One-handed trill", RU: "Трель одной рукой"}, Rows: "2/3/2/3/2/3/2/3/2/3", Text: lang.Text{
			EN: "Both columns belong to one hand, which is harder: two neighbouring fingers work without rest.",
			RU: "Обе колонки под одной рукой, поэтому труднее: два соседних пальца работают без отдыха."}},
		{Slug: "anchor", Name: lang.Text{EN: "Anchor", RU: "Якорь"}, Rows: "3/1/3/6/3/2/3/5/3/7", Key: "3", Text: lang.Text{
			EN: "One column repeats every other note while the others change. The finger seems tied to its key.",
			RU: "Одна колонка повторяется через ноту, пока остальные меняются. Палец будто привязан к клавише."}},
		{Slug: "calm", Name: lang.Text{EN: "Calm section", RU: "Спокойное место"}, Step: 300, Rows: "3/6/2/5", Text: lang.Text{
			EN: "Sparse notes with long gaps. Not a pattern from players' vocabulary, but this program's name for everything that fits no other type.",
			RU: "Редкие ноты с большими паузами. Не паттерн из словаря игроков, а название программы для всего, что не подошло под другие типы."}},
	}},
	{lang.Text{EN: "Repeats in one column", RU: "Повторы в одной колонке"}, []*Pattern{
		{Slug: "minijack", Name: lang.Text{EN: "Minijack", RU: "Миниджек"}, Rows: "1/4/4/6/2/2/5/7/3/3", Key: "423", Text: lang.Text{
			EN: "Two notes in a row in one column.",
			RU: "Две ноты подряд в одной колонке."}},
		{Slug: "jack", Name: lang.Text{EN: "Jack, longjack", RU: "Джек"}, Rows: "5/2/3/3/3/3/3/6/1/4", Key: "3", Text: lang.Text{
			EN: "Three or more notes in a row in one column, one finger hammering away. From four notes on it is called a longjack.",
			RU: "Три ноты и больше подряд в одной колонке, один палец стучит как отбойный молоток. От четырёх нот его называют лонгджеком."}},
		{Slug: "chordjack", Name: lang.Text{EN: "Chordjack", RU: "Чордджек"}, Rows: "13/135/35/1357/157/57/2567/26/246/46", Text: lang.Text{
			EN: "Dense chords in a row with repeating columns. Almost every finger plays its own jack.",
			RU: "Плотные аккорды подряд, в которых колонки повторяются. Почти каждый палец играет свой джек."}},
	}},
	{lang.Text{EN: "Chords", RU: "Аккорды"}, []*Pattern{
		{Slug: "chord", Name: lang.Text{EN: "Chord: jump, hand, quad", RU: "Аккорд"}, Step: 300, Rows: "15/246/37/1357", Text: lang.Text{
			EN: "Two or more notes at the same moment. Two are a jump, three a hand, four a quad.",
			RU: "Две ноты и больше в один момент. Две — джамп, три — хенд, четыре — квад."}},
		{Slug: "jumpstream", Name: lang.Text{EN: "Jumpstream", RU: "Джампстрим"}, Rows: "15/3/26/4/17/3/25/6/14/7", Text: lang.Text{
			EN: "A stream where some notes are doubles. The word comes from 4K; in 7K people usually say “chordstream”.",
			RU: "Стрим, в котором часть нот — двойки. Слово пришло из 4K, на 7K чаще говорят «чордстрим»."}},
		{Slug: "handstream", Name: lang.Text{EN: "Handstream", RU: "Хендстрим"}, Rows: "135/7/246/1/357/2/146/5/237/4", Text: lang.Text{
			EN: "A stream with triples. Also a word from 4K.",
			RU: "Стрим с тройками. Тоже слово из 4K."}},
		{Slug: "chordstream", Name: lang.Text{EN: "Chordstream", RU: "Чордстрим"}, Rows: "14/267/35/14/26/357/14/26/357/14", Text: lang.Text{
			EN: "A stream of chords of different sizes, neighbouring chords in different columns. The usual word in 7K.",
			RU: "Стрим из аккордов разного размера, соседние аккорды стоят в разных колонках. Обычное слово для 7K."}},
		{Slug: "doublestream", Name: lang.Text{EN: "Double stream", RU: "Двойной стрим"}, Rows: "15/26/37/15/26/37/15/26/37/15", Text: lang.Text{
			EN: "Two streams at once, usually one per hand.",
			RU: "Два стрима одновременно, обычно по одному на руку."}},
		{Slug: "chordtrill", Name: lang.Text{EN: "Chordtrill", RU: "Аккордовая трель"}, Rows: "13/57/13/57/13/57/13/57/13/57", Text: lang.Text{
			EN: "The same two chords in turn. Here each hand plays its own chord; if a chord is shared between the hands, it is a split trill.",
			RU: "Два одних и тех же аккорда по очереди. Здесь каждая рука играет свой аккорд; если аккорд делится между руками, это сплит-трель."}},
		{Slug: "bracket", Name: lang.Text{EN: "Brackets", RU: "Брекеты"}, Rows: "1357/26/1357/26/1357/246/157/246/157/26", Text: lang.Text{
			EN: "A dense flow of chords with two or more trills running at once, while the columns may change along the way. The most recognisable form: the outer fingers of a hand against the middle one, 1 and 3 against 2, 5 and 7 against 6.",
			RU: "Плотный поток аккордов, в котором идут две трели и больше сразу, а колонки по ходу могут меняться. Самый узнаваемый вид: крайние пальцы руки против среднего, 1 и 3 против 2, 5 и 7 против 6."}},
		{Slug: "grace", Name: lang.Text{EN: "Grace notes", RU: "Грейс-ноты"}, Step: 25, Rows: "1/3/5////////////7/5/3////////////2/4/6", Text: lang.Text{
			EN: "Almost a chord: the notes come one just after another. Press them as a quick roll, not all at once.",
			RU: "Почти аккорд: ноты стоят чуть одна за другой. Нажимать надо быстрым перебором, а не разом."}},
	}},
	{lang.Text{EN: "Hold notes", RU: "Лонг-ноты"}, []*Pattern{
		{Slug: "ln", Name: lang.Text{EN: "Hold note, LN", RU: "Лонг-нота"}, Step: 150, Rows: "2~3//6~4//3~2", Text: lang.Text{
			EN: "Press the note, hold it and release it in time. The release is judged too.",
			RU: "Ноту надо нажать, держать и вовремя отпустить. Отпускание тоже оценивается."}},
		{Slug: "under", Name: lang.Text{EN: "Notes under a hold (LN + stream)", RU: "Ноты под лонг-нотой"}, Rows: "1~10/3/6/2/5/3/7/2/6/3", Key: "23", Text: lang.Text{
			EN: "One finger holds while the other fingers of the same hand keep playing.",
			RU: "Один палец держит, остальные пальцы той же руки продолжают играть."}},
		{Slug: "shield", Name: lang.Text{EN: "Shield", RU: "Щит"}, Rows: "3/3~5///6/6~4", Text: lang.Text{
			EN: "An ordinary note with a hold right after it in the same column. Plays like a minijack.",
			RU: "Обычная нота, а сразу за ней в той же колонке лонг-нота. Играется как миниджек."}},
		{Slug: "revshield", Name: lang.Text{EN: "Reverse shield", RU: "Обратный щит"}, Rows: "3~4/////3/6~3////6", Text: lang.Text{
			EN: "The other way round: release a hold and press the same key again at once.",
			RU: "Наоборот: отпустил лонг-ноту и тут же снова нажал ту же клавишу."}},
		{Slug: "inverse", Name: lang.Text{EN: "Inverse", RU: "Инверс"}, Rows: "1~3,3~5,5~2,7~4/2~4,4~2,6~6//5~6/1~5,4~5/7~5/2~4,3~4//6~2", Text: lang.Text{
			EN: "A solid wall of holds: each one stretches almost to the next in its column. A lot of holding, releasing and reading.",
			RU: "Сплошная стена лонг-нот: каждая тянется почти до следующей в своей колонке. Много держать, отпускать и читать."}},
	}},
})

// notes parses the diagram. A mistake in it is a mistake in the code, caught by the test and by the very first start.
func (p *Pattern) notes(step float64) (out []beatmap.Note) {
	for i, row := range strings.Split(p.Rows, "/") {
		t := float64(i) * step
		for _, part := range strings.Split(row, ",") {
			if col, n, ln := strings.Cut(part, "~"); ln {
				k, err := strconv.Atoi(n)
				if err != nil || len(col) != 1 {
					panic("diagram " + p.Slug + ": " + part)
				}
				out = append(out, beatmap.Note{T: t, Col: int(col[0] - '1'), LN: true, End: t + float64(k)*step})
				continue
			}
			for _, c := range part {
				out = append(out, beatmap.Note{T: t, Col: int(c - '1')})
			}
		}
	}
	return out
}

// main is whether the note belongs to the pattern rather than to the background around it.
func (p *Pattern) main(n beatmap.Note) bool {
	return p.Key == "" || strings.Contains(p.Key, strconv.Itoa(n.Col+1))
}

func (p *Pattern) seen(notes []beatmap.Note) []analysis.CauseCount {
	n := map[int]int{}
	for i, id := range analysis.Patterns(notes, 7, 1) {
		if p.main(notes[i]) {
			n[id]++
		}
	}
	var out []analysis.CauseCount
	for id, k := range n {
		out = append(out, analysis.CauseCount{ID: id, N: k})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].N > out[j].N || out[i].N == out[j].N && out[i].ID < out[j].ID
	})
	return out
}

func drawBook(book []patternGroup) []patternGroup {
	for _, g := range book {
		for _, p := range g.Items {
			if p.Step == 0 {
				p.Step = sixteenth
			}
			notes := p.notes(p.Step)
			p.Seen, p.SVG = p.seen(notes), patternSVG(p, notes)
		}
	}
	return book
}

// patternSVG is notes on seven columns, time goes up, all diagrams share one scale.
func patternSVG(p *Pattern, notes []beatmap.Note) template.HTML {
	const lw, H, scale = 26.0, 246.0, 0.25
	y := func(t float64) float64 { return H - 12 - t*scale }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g" role="img" aria-labelledby="%s-name">`, 7*lw, H+18, p.Slug)
	for k := 0; k < 7; k++ {
		fmt.Fprintf(&b, `<rect class="lane%s" x="%g" y="0" width="%g" height="%g"/><text class="ax" x="%g" y="%g" text-anchor="middle">%d</text>`,
			map[bool]string{true: " mid"}[k == 3], float64(k)*lw, lw-2, H, float64(k)*lw+lw/2-1, H+15, k+1)
	}
	for _, n := range notes {
		cls, x := "pn", float64(n.Col)*lw
		if !p.main(n) {
			cls = "pn dim"
		}
		if n.LN {
			fmt.Fprintf(&b, `<rect class="%s ln" x="%g" y="%.1f" width="%g" height="%.1f"/>`, cls, x+5, y(n.End), lw-12, y(n.T)-y(n.End))
		}
		fmt.Fprintf(&b, `<rect class="%s" x="%g" y="%.1f" width="%g" height="7"/>`, cls, x+1, y(n.T)-3.5, lw-4)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// patternType is a type the program tells apart and what from the guide falls into it.
type patternType struct {
	ID   int
	Acc  float64
	N    int
	Also []*Pattern
}

func patternTypes(own []analysis.Named) []patternType {
	var out []patternType
	for _, id := range analysis.PatternOrder {
		t := patternType{ID: id}
		for _, o := range own {
			if o.ID == id {
				t.Acc, t.N = o.Acc, o.N
			}
		}
		for _, g := range patternBook {
			for _, p := range g.Items {
				total, n := 0, 0
				for _, s := range p.Seen {
					total += s.N
					if s.ID == id {
						n = s.N
					}
				}
				if p.Slug != patternMain[id] && 5*n >= 2*total {
					t.Also = append(t.Also, p)
				}
			}
		}
		out = append(out, t)
	}
	return out
}

func (s *Server) patterns(w http.ResponseWriter, r *http.Request) {
	data, scores, ok := s.load(w, r, "patterns")
	if !ok {
		return
	}
	rs, err := s.Store.Results(data["Player"].(string), mainKeys(scores), profileScores)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var hits []analysis.HitRec
	for _, r := range rs {
		hits = append(hits, r.Hits...)
	}
	data["Book"], data["Types"], data["Scores"] = patternBook, patternTypes(analysis.ByPattern(hits)), len(rs)
	s.render(w, "patterns.html", data)
}
