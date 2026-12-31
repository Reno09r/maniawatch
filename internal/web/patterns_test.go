package web

import (
	"testing"

	"github.com/Reno09r/maniawatch/internal/analysis"
)

// The diagrams and what is said about them are checked against the real classifier: if a rule changes, the guide cannot go wrong silently.
func TestPatternBook(t *testing.T) {
	want := map[string]int{
		"stream": analysis.PStream, "burst": analysis.PStream, "roll": analysis.PStream, "staircase": analysis.PStream, "grace": analysis.PStream,
		"trill": analysis.PTrill, "trill1": analysis.PTrill, "anchor": analysis.PTrill, "calm": analysis.PCalm, "chord": analysis.PCalm, "ln": analysis.PCalm,
		"jack": analysis.PJack, "chordjack": analysis.PJack, "chordtrill": analysis.PChordTrill, "bracket": analysis.PBracket, "inverse": analysis.PJack,
		"minijack": analysis.PJack, "shield": analysis.PJack, "revshield": analysis.PJack, // the first note of the pair is not a repeat yet
		"jumpstream": analysis.PChordStream, "handstream": analysis.PChordStream, "chordstream": analysis.PChordStream, "doublestream": analysis.PChordStream,
		"under": analysis.PUnderLN,
	}
	got := map[string]*Pattern{}
	for _, g := range patternBook {
		for _, p := range g.Items {
			if got[p.Slug] != nil {
				t.Errorf("%s: listed twice", p.Slug)
			}
			got[p.Slug] = p
			has := map[int]int{}
			for _, s := range p.Seen {
				has[s.ID] = s.N
			}
			if w, ok := want[p.Slug]; !ok || has[w] == 0 || has[w] < p.Seen[0].N {
				t.Errorf("%s: the program sees %v, want %d", p.Slug, p.Seen, w)
			}
			busy := map[int]float64{}
			for _, n := range p.notes(p.Step) {
				if n.Col < 0 || n.Col > 6 || n.T > 900 || n.End > 900 {
					t.Errorf("%s: note outside the diagram %+v", p.Slug, n)
				}
				if end, ok := busy[n.Col]; ok && n.T <= end {
					t.Errorf("%s: notes overlap %+v", p.Slug, n)
				}
				busy[n.Col] = max(n.T, n.End)
			}
		}
	}
	for id, slug := range patternMain {
		if got[slug] == nil || got[slug].Seen[0].ID != id {
			t.Errorf("type %d: article %q does not show it", id, slug)
		}
	}
	for slug, id := range map[string]int{"bracket": analysis.PBracket, "chordtrill": analysis.PChordTrill} { // the type does not depend on speed
		for _, step := range []float64{60, 110, 150} {
			if s := got[slug].seen(got[slug].notes(step)); s[0].ID != id {
				t.Errorf("%s at %v ms: %v", slug, step, s)
			}
		}
	}
}
