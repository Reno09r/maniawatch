package web

import (
	"bytes"
	"io"
	"log"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/lazer"
	"github.com/Reno09r/maniawatch/internal/osr"
	"github.com/Reno09r/maniawatch/internal/prism"
	"github.com/Reno09r/maniawatch/internal/store"
)

func TestPages(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var logs bytes.Buffer
	h := (&Server{Version: "1.2.3", Store: st, Scanner: &lazer.Scanner{Store: st, Log: log.New(io.Discard, "", 0)}, Log: log.New(&logs, "", 0)}).Handler()
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || logs.Len() > 0 || !strings.Contains(w.Body.String(), "</html>") {
			t.Fatalf("%s: code %d, log %q", path, w.Code, logs.String())
		}
		return w.Body.String()
	}
	for _, p := range []string{"/", "/profile", "/maps"} { // empty database
		get(p)
	}

	rb, err := os.ReadFile("../../testdata/ao-infinity-hyper.osr")
	if err != nil {
		t.Fatal(err)
	}
	mb, err := os.ReadFile("../../testdata/ao-infinity-hyper.osu")
	if err != nil {
		t.Fatal(err)
	}
	rp, err := osr.Parse(rb)
	if err != nil {
		t.Fatal(err)
	}
	m := beatmap.Parse(string(mb))
	res := analysis.Analyze(m, rp)
	for i, id := range []string{"old", "new"} {
		sc := store.Score{ID: id, Player: "<b>p</b>", Played: time.Unix(int64(1e9+i*600), 0), BeatmapMD5: "m", Status: "ok", Title: m.Title, Keys: 7,
			Notes: len(m.Notes), Acc: res.All.Acc + float64(i), Miss: res.All.Miss, UR: res.All.UR, Mean: res.All.Mean, Max300: res.MaxTo300, Prism: &prism.Rating{Goal: 0.95, Rate: 1, Values: prism.Values{7, 7, 5, 5, 6, 4, 0}}}
		if err := st.PutScore(sc, res); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutScore(store.Score{ID: "nomap", Player: "<b>p</b>", Status: "no_map", Acc: math.NaN()}, nil); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/cover/new": "<svg", "/static/DelaGothicOne.ttf": "", "/static/SofiaSansSemiCondensed.ttf": "", "/static/PressStart2P.ttf": "", "/static/DotGothic16.ttf": ""} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.Len() == 0 || !strings.HasPrefix(w.Body.String(), want) {
			t.Errorf("%s: code %d, %d bytes", path, w.Code, w.Body.Len())
		}
	}
	for _, p := range []string{"/", "/profile", "/maps", "/patterns", "/score/new", "/score/nomap"} { // both languages are complete and do not mix
		en, ru := get(p), get(p+"?lang=ru")
		en, ru = playData.ReplaceAllString(en, ""), playData.ReplaceAllString(ru, "") // nested arrays look like language marks
		if i := cyrillic.FindStringIndex(strings.Replace(en, ">Русский<", "", 1)); i != nil || !strings.Contains(en, `<html lang="en">`) {
			t.Errorf("%s: Russian text on the English page: %v", p, i)
		}
		if !cyrillic.MatchString(ru) || !strings.Contains(ru, `<html lang="ru">`) {
			t.Errorf("%s: ?lang=ru does not give Russian", p)
		}
		for _, bad := range []string{"%!", "[[", "]]"} {
			if strings.Contains(en, bad) || strings.Contains(ru, bad) {
				t.Errorf("%s: %q on the page", p, bad)
			}
		}
	}
	if !strings.Contains(get("/"), "maniawatch 1.2.3<") {
		t.Error("no version on the page")
	}
	for path, want := range map[string]string{"/": "best attempt", "/profile": "7K skills by Prism", "/maps": "Maps you have played", "/patterns": `id="bracket"`, "/score/new": `id="player"`, "/score/nomap": "is not on this computer yet"} {
		b := get(path)
		if !strings.Contains(b, want) {
			t.Errorf("%s: no %q", path, want)
		}
		if strings.Contains(b, "<b>p</b>") || strings.Contains(b, "NaN") {
			t.Errorf("%s: unescaped player name or NaN", path)
		}
	}
}

var cyrillic = regexp.MustCompile(`\p{Cyrillic}+`)
var playData = regexp.MustCompile(`"Hits":.*?"Judge"`)

func TestStyle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := (&Server{Store: st, Scanner: &lazer.Scanner{Store: st, Log: log.New(io.Discard, "", 0)}, Log: log.New(io.Discard, "", 0)}).Handler()
	get := func(path, cookie string) (bool, string) {
		r := httptest.NewRequest("GET", path, nil)
		if cookie != "" {
			r.Header.Set("Cookie", "style="+cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return strings.Contains(w.Body.String(), "PressStart2P"), w.Header().Get("Set-Cookie") + w.Body.String()
	}
	for _, c := range []struct {
		path, cookie string
		synth        bool
		want         string
	}{
		{"/", "", false, `href="?style=synth"`},
		{"/?all=1", "synth", true, `href="?all=1&amp;style=poster"`},
		{"/profile?style=synth", "", true, "style=synth; Path=/"},
		{"/maps?style=poster", "synth", false, "style=poster; Path=/"},
		{"/?style=x", "", false, `href="?style=synth"`},
		{"/?lang=ru", "", false, "lang=ru; Path=/"},
		{"/", "poster; lang=ru", false, `<html lang="ru">`},
		{"/?all=1", "synth; lang=ru", true, `href="?all=1&amp;lang=en"`},
	} {
		if synth, body := get(c.path, c.cookie); synth != c.synth || !strings.Contains(body, c.want) {
			t.Errorf("%s, cookie %q: synth %v, has %q: %v", c.path, c.cookie, synth, c.want, strings.Contains(body, c.want))
		}
	}
}

func TestGrade(t *testing.T) {
	for acc, want := range map[float64]string{100: "SS", 99.99: "S", 95: "S", 94.99: "A", 90: "A", 80: "B", 70: "C", 69.9: "D"} {
		if g := grade(acc); g != want {
			t.Errorf("%v: %q, want %q", acc, g, want)
		}
	}
	if grade(math.NaN()) != "" {
		t.Error("a grade without accuracy")
	}
}

func TestPredict(t *testing.T) {
	curve := []CurvePt{{NPS: 4, Acc: 96}, {NPS: 8, Acc: 88}}
	if a, ok := predict(curve, analysis.MapProfile{Segs: []analysis.MapSeg{{NPS: 4.5, N: 100}, {NPS: 8.2, N: 100}}}); !ok || a != 92 {
		t.Fatalf("forecast %v %v, want 92", a, ok)
	}
	if _, ok := predict(curve, analysis.MapProfile{Segs: []analysis.MapSeg{{NPS: 4.5, N: 100}, {NPS: 20, N: 100}}}); ok {
		t.Fatal("a forecast for an unknown density")
	}
}

func TestPicksFunnel(t *testing.T) {
	m := func(id string, nps float64, jacks int) store.Map {
		x := store.Map{MD5: id, Title: id, Notes: 100, Profile: analysis.MapProfile{Stars: 2, Segs: []analysis.MapSeg{{NPS: nps, N: 100}}}}
		x.Profile.Types[analysis.PJack] = jacks
		return x
	}
	p := Profile{Curve: []CurvePt{{NPS: 4, Acc: 98}, {NPS: 6, Acc: 93}, {NPS: 8, Acc: 85}}}
	p.All.Acc, p.All.C = 95, analysis.Counts{90, 5, 5}
	p.Patterns = []analysis.Named{{ID: analysis.PJack, Group: analysis.Group{N: 1000, Acc: 80}}}
	got, f := picks(p, []store.Map{m("played", 6, 0), m("unknown", 30, 0), m("easier", 4, 0), m("harder", 8, 0), m("few", 6, 5), m("many", 6, 40)}, map[string]bool{"played": true}, patternShare(p.weakest().ID))
	if f.Lib != 6 || f.Played != 1 || f.Unknown != 1 || f.Easy != 1 || f.Hard != 1 || f.Fit != 2 {
		t.Fatalf("funnel %+v", f)
	}
	if len(got) != 2 || got[0].MD5 != "many" || !(got[0].PP > 0) {
		t.Fatalf("picks %+v", got)
	}
}

func TestTopPP(t *testing.T) {
	s := func(id, md5 string, pp float64, r store.Ranked) store.Score {
		return store.Score{ID: id, BeatmapMD5: md5, Status: "ok", PP: pp, Ranked: r}
	}
	top, total := topPP([]store.Score{s("1", "a", 50, store.RankedYes), s("2", "a", 100, store.RankedYes), s("3", "b", 40, store.RankedYes),
		s("4", "c", 500, store.RankedNo), s("5", "d", math.NaN(), store.RankedYes)})
	if len(top) != 2 || top[0].ID != "2" || math.Abs(total-138) > 1e-9 {
		t.Fatalf("total %v, %+v", total, top)
	}
}

// One map at different speeds is separate attempts, and PP with a custom speed does not count towards the profile.
func TestModsSplitAttempts(t *testing.T) {
	s := func(id, mods string, nopp bool) store.Score {
		return store.Score{ID: id, BeatmapMD5: "a", Status: "ok", Acc: 90, PP: 10, Mods: mods, NoPP: nopp, Ranked: store.RankedYes}
	}
	scores := []store.Score{s("1", "DT 1.2x", true), s("2", "DT", false), s("3", "DT", false)}
	if got := byMap(scores); len(got) != 2 || got[1].N != 2 {
		t.Fatalf("attempts: %+v", got)
	}
	if top, _ := topPP(scores[:1]); len(top) != 0 {
		t.Fatal("PP at an unranked speed is in the total")
	}
}
