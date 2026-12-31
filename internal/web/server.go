// Package web is a page on localhost with the score list, sessions and breakdowns.
package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/lazer"
	"github.com/Reno09r/maniawatch/internal/store"
)

//go:embed templates/*.html
var tplFS embed.FS

//go:embed static
var staticFS embed.FS

type Server struct {
	Store         *store.Store
	Scanner       *lazer.Scanner
	Trigger       chan struct{}
	DefaultPlayer string
	Log           *log.Logger
	Lang          lang.Lang // until the reader picks one on the page
	Version       string
	tpl           map[lang.Lang]*template.Template
}

func ms(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "—"
	}
	switch v := int(math.Floor(x + 0.5)); {
	case v > 0:
		return fmt.Sprintf("+%d", v)
	case v < 0:
		return fmt.Sprintf("−%d", -v)
	}
	return "0"
}

func intn(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "—"
	}
	return fmt.Sprintf("%d", int(math.Floor(x+0.5)))
}

// parse builds the templates for one language.
func parse(l lang.Lang) *template.Template {
	t := template.New("").Funcs(template.FuncMap{
		"lang":   func() lang.Lang { return l },
		"say":    l.Of,
		"sayErr": l.Err,
		"count":  lang.Count,
		"num":    l.Num,
		"ms":     ms,
		"intn":   intn,
		"pct":    func(x float64) string { return l.Num(x * 100) },
		"fmtT":   analysis.FmtT,
		"judge":  func(i int) string { return analysis.JudgeNames[i] },
		"date":   l.Date,
		"day":    l.Day,
		"clock":  func(t time.Time) string { return t.Local().Format("15:04") },
		"dur": func(msv float64) string {
			if math.IsNaN(msv) {
				return "—"
			}
			return analysis.FmtT(msv)
		},
		"since": func(t time.Time) string {
			if t.IsZero() {
				return l.T("not yet", "ещё не было")
			}
			d := time.Since(t).Round(time.Second)
			if d < time.Minute {
				return l.T("%d s ago", "%d с назад", int(d.Seconds()))
			}
			return l.T("%d min ago", "%d мин назад", int(d.Minutes()))
		},
		"signed": func(x float64) string { // a difference in accuracy, −0.0 is never shown
			v := l.Num(math.Abs(x))
			switch {
			case math.IsNaN(x):
				return "—"
			case v == "0":
				return "0"
			case x < 0:
				return "−" + v
			}
			return "+" + v
		},
		"odd": func(i int) bool { return i%2 == 1 },
		"middle": func(keys int) int { // number of the middle column, or 0
			if keys%2 == 0 {
				return 0
			}
			return keys/2 + 1
		},
		"lr":     lrBar,
		"minus":  func(a, b float64) float64 { return a - b },
		"grade":  grade,
		"pp":     ppText,
		"stars":  func(x float64) string { return starText(l, x) },
		"star1":  func(x float64) string { return stars(l, x) },
		"fix2":   func(x float64) string { return l.Fixed(x, 2) },
		"heat":   heat,
		"limit":  func(r analysis.SpeedRow) string { return speedLimit(l, r) },
		"speed":  func(i int) string { return speedName(l, i) },
		"bpm":    func(i int) string { return speedBPM(l, i) },
		"lnname": func(r analysis.LNRow) string { return lnName(l, r) },
		"hand": func(id int) string {
			return [...]string{l.T("left hand", "левая рука"), l.T("middle column", "средняя колонка"), l.T("right hand", "правая рука")}[id+1]
		},
		"third": func(i int) string {
			return [...]string{l.T("start", "начало"), l.T("middle", "середина"), l.T("end", "конец")}[i]
		},
		"add": func(a, b int) int { return a + b },
		"rel2": func(x float64, ls []analysis.PPLoss) float64 { // relative to the biggest loss
			m := 0.0
			for _, l := range ls {
				m = math.Max(m, l.PP)
			}
			return 100 * x / m
		},
		"dict": func(kv ...any) map[string]any { // several values for one nested template
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[kv[i].(string)] = kv[i+1]
			}
			return m
		},
		"signint": func(n int) string { return ms(float64(n)) },
		"skills":  func(m analysis.MapProfile) string { return mainSkills(l, m) },
		"sleeve":  func(m analysis.MapProfile) template.HTML { return sleeveSVG(l, m) },
		"round":   math.Round,
		"ver":     func() int { return analysis.Version },
		"long":    func(s string) bool { return utf8.RuneCountInString(s) > 34 },
		"nan":     math.IsNaN,
		"plural":  lang.Plural,
		"pattern": func(i int) string { return l.Of(analysis.PatternNames[i]) },
		"pslug":   func(i int) string { return patternMain[i] },
		"hint":    func(i int) string { return l.Of(analysis.PatternHints[i]) },
		"cause":   func(i int) string { return l.Of(analysis.CauseNames[i]) },
		// share is a part of the whole in percent, for the width of bars
		"share": func(n, total int) float64 { return 100 * float64(n) / math.Max(1, float64(total)) },
		// rel is the share of misses relative to the worst column
		"rel": func(x float64, cols []analysis.Column) float64 {
			m := 0.0
			for _, c := range cols {
				if c.MissRate > m { // NaN does not pass
					m = c.MissRate
				}
			}
			if m == 0 || math.IsNaN(x) {
				return 0
			}
			return 100 * x / m
		},
	})
	files, _ := tplFS.ReadDir("templates")
	for _, f := range files {
		b, _ := tplFS.ReadFile("templates/" + f.Name())
		template.Must(t.New(f.Name()).Parse(l.Page(string(b))))
	}
	return t
}

func (s *Server) Handler() http.Handler {
	s.tpl = map[lang.Lang]*template.Template{lang.EN: parse(lang.EN), lang.RU: parse(lang.RU)}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer, keepPrefs)
	r.Get("/", s.index)
	r.Get("/profile", s.profile)
	r.Get("/maps", s.mapsPage)
	r.Get("/patterns", s.patterns)
	r.Get("/score/{id}", s.score)
	r.Get("/cover/{id}", s.cover)
	r.Get("/audio/{id}", s.audio)
	r.Get("/static/*", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".js") { // scripts have to match the page
			w.Header().Set("Cache-Control", "max-age=604800")
		}
		http.FileServerFS(staticFS).ServeHTTP(w, r)
	})
	r.Post("/rescan", s.rescan)
	r.Get("/api/scores", s.apiScores)
	return r
}

// prefs are the choices made in the page header; the first value is the default.
var prefs = map[string][]string{"style": {"poster", "synth"}, "lang": {"en", "ru"}}

// pref takes a choice from the address, then from the cookie. An empty string means no choice yet.
func pref(r *http.Request, name string) string {
	if v := r.URL.Query().Get(name); slices.Contains(prefs[name], v) {
		return v
	}
	if c, err := r.Cookie(name); err == nil && slices.Contains(prefs[name], c.Value) {
		return c.Value
	}
	return ""
}

// keepPrefs remembers in cookies what was chosen with ?style= and ?lang=.
func keepPrefs(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name := range prefs {
			if r.URL.Query().Get(name) != "" && pref(r, name) != "" {
				http.SetCookie(w, &http.Cookie{Name: name, Value: pref(r, name), Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) lang(r *http.Request) lang.Lang {
	if v := pref(r, "lang"); v != "" {
		return lang.Parse(v)
	}
	return s.Lang
}

func (s *Server) player(r *http.Request) (string, []string) {
	players, _ := s.Store.Players()
	if p := r.URL.Query().Get("player"); p != "" {
		return p, players
	}
	if s.DefaultPlayer != "" {
		return s.DefaultPlayer, players
	}
	if len(players) > 0 {
		return players[0], players
	}
	return "", players
}

func (s *Server) render(w http.ResponseWriter, name string, data map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpl[data["Lang"].(lang.Lang)].ExecuteTemplate(w, name, data); err != nil {
		s.Log.Printf("template %s: %v", name, err)
	}
}

// page is what all pages share: the header, the player choice, the state of the drive.
func (s *Server) page(r *http.Request, nav, player string, players []string) map[string]any {
	synth, l := pref(r, "style") == "synth", s.lang(r)
	swap := func(name, value string) template.URL { // the same page with another choice
		q := r.URL.Query()
		q.Del("style")
		q.Del("lang")
		q.Set(name, value)
		return template.URL("?" + q.Encode())
	}
	return map[string]any{"Lang": l, "Synth": synth, "SwapStyle": swap("style", prefs["style"][map[bool]int{false: 1}[synth]]), "SwapLang": swap("lang", (!l).String()),
		"Nav": nav, "Path": r.URL.Path, "Player": player, "Players": players, "Version": s.Version, "Status": s.Scanner.Status()}
}

// load is the scores of the chosen player. ok=false if a response has already been sent.
func (s *Server) load(w http.ResponseWriter, r *http.Request, nav string) (data map[string]any, scores []store.Score, ok bool) {
	player, players := s.player(r)
	scores, err := s.Store.Scores(player, 5000)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return nil, nil, false
	}
	data = s.page(r, nav, player, players)
	for _, x := range Sessions(scores) { // the section colour is the grade of the last analysed session
		if x.Analyzed > 0 {
			data["Last"] = x
			break
		}
	}
	return data, scores, true
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	data, scores, ok := s.load(w, r, "home")
	if !ok {
		return
	}
	recent, err := s.Store.Results(data["Player"].(string), 0, 10)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ss := Sessions(scores)
	shown := ss
	if len(shown) > 10 && r.URL.Query().Get("all") == "" {
		shown = shown[:10]
	}
	data["Sessions"], data["AllSessions"] = shown, len(ss)
	moved, err := s.Store.Offset()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	data["Trend"], data["Habits"], data["HabitN"] = TrendText(s.lang(r), ss), Habits(s.lang(r), recent, since(scores, 0, moved.At)), len(recent)
	data["AccSVG"], data["URSVG"] = trendSVG(s.lang(r), ss)
	if len(ss) > 0 && time.Since(ss[0].End) < SessionGap { // the session is still going on
		f, err := s.fatigue(data["Player"].(string), scores, mainKeys(scores))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		data["Break"] = f.breakNow(s.lang(r), ss[0].Analyzed)
	}
	data["Marks"] = marks(byMap(scores))
	if days := ppDays(scores); len(days) > 0 && days[0].Total > 0 {
		data["Day"], data["DayBy"] = days[0], days[0].By[:min(8, len(days[0].By))]
	}
	data["Files"], data["Maps"], data["Total"] = s.Store.Counts()
	s.render(w, "index.html", data)
}

// mainKeys is the number of keys on which the player has the most analysed scores.
func mainKeys(scores []store.Score) int {
	n, best := map[int]int{}, 0
	for _, sc := range scores {
		if sc.Status == "ok" {
			if n[sc.Keys]++; n[sc.Keys] > n[best] {
				best = sc.Keys
			}
		}
	}
	return best
}

// profile is the player's page; mapsPage is their maps and suggestions. Both use the same profile.
func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	data, scores, ok := s.load(w, r, "profile")
	if !ok {
		return
	}
	keys := mainKeys(scores)
	rs, err := s.Store.Results(data["Player"].(string), keys, profileScores)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if len(rs) > 0 {
		p := BuildProfile(rs, keys)
		data["P"], data["CurveSVG"], data["Weak"] = p, curveSVG(s.lang(r), p.Curve), p.weakest()
		var hits []analysis.HitRec
		for _, x := range rs {
			hits = append(hits, x.Hits...)
		}
		moves := analysis.ByMove(rs, keys, 60)
		data["Moves"], data["WorstMoves"] = moves, worstMoves(moves)
		data["Speed"], data["Hands"], data["LNs"] = analysis.BySpeed(rs, 100), analysis.ByHand(hits, keys), analysis.ByLength(rs)
		data["Around"] = analysis.ByAroundMiss(rs)
		cols := analysis.ByColumns(rs, keys)
		data["Cols"], data["TailSays"] = cols, tailSays(s.lang(r), cols)
		data["WeakCols"], data["GoodCols"] = columnSays(s.lang(r), cols)
		moved, err := s.Store.Offset()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		off := analysis.ByOffset(rs, keys, since(scores, keys, moved.At))
		offSays := offsetSays(s.lang(r), off, moved)
		data["Off"], data["OffSays"] = off, offSays
		f, err := s.fatigue(data["Player"].(string), scores, keys)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		data["Tired"], data["TiredSays"] = f, f.says(s.lang(r))
		lib, err := s.Store.Maps(keys)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if keys == 7 {
			data["Seven"], data["Dan"] = true, danFrom(s.lang(r), danPoints(scores, lib))
		}
		p.Line = lineOf(latest(scores, keys, len(rs)), profiles(lib))
		data["P"] = p
		skills := prismOf(scores, keys)
		data["Prism"] = skills
		data["Weeks"] = weeksOf(s.lang(r), prismWeeks(scores, keys))
		data["Train"] = trainOf(s.lang(r), form{p, cols, off, offSays, f, analysis.BySpeed(rs, 100), skills}, scores, lib)
		data["Bands"] = byStars(scores, keys)
		top, total := topPP(scores)
		data["TopN"], data["TotalPP"], data["Top"] = len(top), total+ppBonus(len(top)), top[:min(10, len(top))]
		days := ppDays(scores)
		data["BonusPP"], data["Days"] = ppBonus(len(top)), days[:min(30, len(days))]
	}
	s.render(w, "profile.html", data)
}

func (s *Server) mapsPage(w http.ResponseWriter, r *http.Request) {
	data, scores, ok := s.load(w, r, "maps")
	if !ok {
		return
	}
	keys := mainKeys(scores)
	rs, err := s.Store.Results(data["Player"].(string), keys, profileScores)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	data["Played"] = byMap(scores)
	if len(rs) > 0 {
		lib, err := s.Store.Maps(keys)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		played := map[string]bool{}
		for _, sc := range scores {
			played[sc.BeatmapMD5] = true
		}
		p, last := BuildProfile(rs, keys), latest(scores, keys, len(rs))
		p.Line = lineOf(last, profiles(lib))
		data["P"], data["Weak"], data["Lib"] = p, p.weakest(), len(lib)
		data["Strongest"] = strongestPlay(rated(scores, keys))
		data["PredErr"] = predictError(rs, last, lib)
		data["Picks"], data["F"] = picks(p, lib, played, patternShare(p.weakest().ID))
	}
	s.render(w, "maps.html", data)
}

func (s *Server) score(w http.ResponseWriter, r *http.Request) {
	sc, res, err := s.Store.Score(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data := s.page(r, "", sc.Player, nil)
	data["S"], data["R"] = sc, res
	if res != nil {
		data["Sheet"] = sheetSVG(s.lang(r), res)
		on := onsets(s.lang(r), res)
		data["Timeline"], data["ErrHist"], data["Closeups"], data["Onsets"] = timelineSVG(s.lang(r), res, on), errHistSVG(s.lang(r), res), closeups(s.lang(r), res), on
		data["Play"], data["Spots"] = playOf(s.lang(r), sc, res), spots(s.lang(r), on, data["Closeups"].([]Closeup))
		data["JudgeIdx"] = []int{0, 1, 2, 3, 4, 5}
		one := []*analysis.Result{res}
		data["Thirds"], data["Hands"], data["LNs"] = analysis.Thirds(res), analysis.ByHand(res.Hits, res.Map.Keys), analysis.ByLength(one)
		data["Speed"], data["Around"] = analysis.BySpeed(one, 20), analysis.ByAroundMiss(one)
		scores, err := s.Store.Scores(sc.Player, 5000)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		for _, a := range byMap(scores) {
			if a.Last.BeatmapMD5 == sc.BeatmapMD5 && a.Last.Mods == sc.Mods && a.N > 1 {
				data["Attempts"], data["AttemptsSVG"], data["Marks"] = a, attemptsSVG(s.lang(r), a), marks([]Attempts{a})
				for i, x := range a.All {
					if x.ID != sc.ID || i+1 >= a.N {
						continue
					}
					_, old, err := s.Store.Score(a.All[i+1].ID)
					if err != nil {
						http.Error(w, err.Error(), 500)
						return
					}
					if c := compare(s.lang(r), res, old, a.All[i+1]); old != nil && c != nil {
						data["Cmp"] = c
					}
				}
			}
		}
	}
	s.render(w, "score.html", data)
}

// audio is the song of a score's map, from the game's folder.
func (s *Server) audio(w http.ResponseWriter, r *http.Request) {
	sc, _, err := s.Store.Score(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	path, typ, err := s.Scanner.Audio(sc.BeatmapMD5)
	if err != nil {
		s.Log.Printf("song of %s: %v", sc.ID, err)
	}
	if path == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", typ)
	http.ServeContent(w, r, "", time.Time{}, f)
}

// cover is a score's cover; the address includes the analysis version, so it can be cached.
func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	_, res, err := s.Store.Score(chi.URLParam(r, "id"))
	if err != nil || res == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "max-age=604800")
	io.WriteString(w, coverSVG(res))
}

func (s *Server) rescan(w http.ResponseWriter, r *http.Request) {
	select {
	case s.Trigger <- struct{}{}:
	default:
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// apiScores is the same data as JSON, for your own charts for example.
func (s *Server) apiScores(w http.ResponseWriter, r *http.Request) {
	player, _ := s.player(r)
	scores, err := s.Store.Scores(player, 2000)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	f := func(x float64) *float64 {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return &x
	}
	type row struct {
		ID, Player, Status, Title, Version, Mods string
		Played                                   time.Time
		Keys, Notes, Miss                        int
		Acc, Mean, UR, Max300, Stars, PP         *float64
		ScoreURL                                 string `json:",omitempty"`
	}
	var out []row
	for _, sc := range scores {
		out = append(out, row{sc.ID, sc.Player, sc.Status, sc.Title, sc.Version, sc.Mods, sc.Played,
			sc.Keys, sc.Notes, sc.Miss, f(sc.Acc), f(sc.Mean), f(sc.UR), f(sc.Max300), f(sc.Stars), f(sc.PP), sc.ScoreURL})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(out)
}
