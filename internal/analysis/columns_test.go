package analysis

import (
	"math"
	"testing"
)

func TestByColumns(t *testing.T) {
	// 20 scores on 4 keys: the second column is late and misses, the rest are even
	var rs []*Result
	for s := range 20 {
		r := &Result{Windows: windowsFor(8, play{winRate: 1, diff: 1}), Rate: 1, Map: MapInfo{Keys: 4}, Extra: []int{0, 10, 1, 1}}
		for i := range 400 {
			h := HitRec{T: float64(i * 300), Col: i % 4, Pattern: PCalm, Err: float64((i*7+s)%11 - 5)}
			if h.Col == 1 {
				h.Err += 30
			}
			h.J = judge(h.Err, r.Windows, 1)
			if h.Col == 1 && i%5 == 0 {
				h.J, h.Err, h.Cause = JMiss, math.NaN(), CLate
			}
			r.Hits = append(r.Hits, h)
		}
		rs = append(rs, r)
	}
	cs := ByColumns(rs, 4)
	bad := cs[len(cs)-1]
	if bad.Col != 2 || !bad.Own.Sure() || bad.Gap() > -10 || bad.Causes[CLate] != 400 || !(bad.Bias > 0) || !(bad.Extra > bad.RestExtra) {
		t.Fatalf("weak column: %+v", bad)
	}
	if bad.Pattern.ID != PCalm || bad.Pattern.Acc >= bad.Pattern.Other {
		t.Fatalf("pattern: %+v", bad.Pattern)
	}
	for _, c := range cs[:3] {
		if c.Miss != 0 || c.Gap() < 0 {
			t.Fatalf("column %d: %+v", c.Col, c)
		}
	}

	// on a real replay no note gets lost
	m, rp := load(t)
	r := Analyze(m, rp)
	n, miss, extra := 0, 0, 0
	for _, c := range ByColumns([]*Result{r}, 7) {
		n, miss = n+c.N, miss+c.Miss
		if c.N+c.Rest.N != r.All.N || math.IsNaN(c.Fair) {
			t.Fatalf("column %d: %d + %d of %d, on the same notes %v", c.Col, c.N, c.Rest.N, r.All.N, c.Fair)
		}
	}
	for _, x := range r.Extra {
		extra += x
	}
	if n != r.All.N || miss != r.All.Miss || extra > r.Stray {
		t.Fatalf("%d notes, %d misses, %d stray presses of %d", n, miss, extra, r.Stray)
	}
	if ByColumns(nil, 7) != nil {
		t.Fatal("columns without scores")
	}
}
