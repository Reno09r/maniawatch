package analysis

import (
	"bytes"
	"encoding/gob"
	"math"
	"reflect"
	"testing"

	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
)

func TestPatterns(t *testing.T) {
	n := func(t float64, col int) beatmap.Note { return beatmap.Note{T: t, Col: col} }
	for _, c := range []struct {
		name  string
		notes []beatmap.Note
		want  []int
	}{
		{"trill", []beatmap.Note{n(0, 0), n(100, 1), n(200, 0), n(300, 1)}, []int{PTrill, PTrill, PTrill, PTrill}},
		{"jack", []beatmap.Note{n(0, 2), n(180, 2)}, []int{PCalm, PJack}},
		{"stream", []beatmap.Note{n(0, 0), n(100, 1), n(200, 2), n(300, 3)}, []int{PStream, PStream, PStream, PStream}},
		{"chord in a stream", []beatmap.Note{n(0, 0), n(100, 2), n(100, 5)}, []int{PStream, PChordStream, PChordStream}},
		{"under a hold note", []beatmap.Note{{T: 0, Col: 0, End: 900, LN: true}, n(500, 1), n(700, 6)}, []int{PCalm, PUnderLN, PCalm}},
		{"bracket", []beatmap.Note{n(0, 0), n(0, 2), n(90, 1), n(180, 0), n(180, 2), n(270, 1)}, []int{PBracket, PBracket, PBracket, PBracket, PBracket, PBracket}},
		{"chord trill", []beatmap.Note{n(0, 0), n(0, 2), n(90, 4), n(90, 6), n(180, 0), n(180, 2), n(270, 4), n(270, 6)}, []int{PChordTrill, PChordTrill, PChordTrill, PChordTrill, PChordTrill, PChordTrill, PChordTrill, PChordTrill}},
		{"brackets with changing notes", []beatmap.Note{n(0, 0), n(0, 4), n(90, 1), n(90, 2), n(90, 6), n(180, 0), n(180, 3), n(180, 4), n(270, 2), n(270, 5), n(270, 6)},
			[]int{PBracket, PBracket, PChordStream, PBracket, PBracket, PBracket, PChordStream, PBracket, PBracket, PChordStream, PBracket}},
		{"three rows are not a trill yet", []beatmap.Note{n(0, 0), n(0, 2), n(90, 4), n(90, 6), n(180, 0), n(180, 2)}, []int{PChordStream, PChordStream, PChordStream, PChordStream, PJack, PJack}},
		{"chordjack", []beatmap.Note{n(0, 0), n(0, 2), n(90, 0), n(90, 2), n(180, 0), n(180, 2), n(270, 0), n(270, 2)}, []int{PChordStream, PChordStream, PJack, PJack, PJack, PJack, PJack, PJack}},
	} {
		if got := Patterns(c.notes, 7, 1); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// with DT the same notes are one and a half times closer
	if got := Patterns([]beatmap.Note{n(0, 2), n(270, 2)}, 7, 1.5); got[1] != PJack {
		t.Errorf("DT is ignored: %v", got)
	}
}

func TestMissCauses(t *testing.T) {
	m := &beatmap.Map{Mode: 3, Keys: 7, OD: 7, Notes: []beatmap.Note{{T: 1000, Col: 0}, {T: 3000, Col: 0}, {T: 5000, Col: 0}, {T: 7000, Col: 0}, {T: 9000, Col: 0}}}
	tap := func(at int64, col int) []osr.Frame { return []osr.Frame{{T: at, Keys: 1 << col}, {T: at + 50}} }
	var fr []osr.Frame
	fr = append(fr, tap(1000, 0)...) // exactly on the note
	fr = append(fr, tap(3250, 0)...) // late
	fr = append(fr, tap(5010, 1)...) // neighbouring column
	fr = append(fr, tap(6850, 0)...) // early, inside the miss window; the note at 9000 has no press
	r := Analyze(m, &osr.Replay{Frames: fr})
	var got []int
	for _, h := range r.Hits {
		got = append(got, h.Cause)
	}
	if want := []int{CNone, CLate, CWrongCol, CEarly, CNoPress}; !reflect.DeepEqual(got, want) {
		t.Fatalf("causes %v, want %v", got, want)
	}

	// a perfect press with an error of 0 must survive being saved to the database
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(r); err != nil {
		t.Fatal(err)
	}
	var back Result
	if err := gob.NewDecoder(&b).Decode(&back); err != nil {
		t.Fatal(err)
	}
	if back.Hits[0].Err != 0 || !math.IsNaN(back.Hits[4].Err) {
		t.Fatalf("hit error is distorted: %v, %v", back.Hits[0].Err, back.Hits[4].Err)
	}
}

// The new summaries must agree with the old ones on a real replay.
func TestRecordsAgree(t *testing.T) {
	m, rp := load(t)
	r := Analyze(m, rp)
	if s := Sum(r.Hits); s.C != r.SimCounts || math.Abs(s.Acc-r.All.Acc) > 1e-9 || math.Abs(s.Mean-r.All.Mean) > 1e-9 {
		t.Fatalf("totals differ: %+v and %+v", s, r.All)
	}
	n, causes := 0, 0
	for _, p := range r.Patterns {
		n += p.N
	}
	for _, c := range r.Causes {
		causes += c.N
	}
	if n != len(m.Notes) || causes != r.All.Miss {
		t.Fatalf("%d notes of %d in patterns, %d causes for %d misses", n, len(m.Notes), causes, r.All.Miss)
	}
}
