package analysis

import (
	"math"
	"testing"
)

// shifted is 20 scores on 4 keys: base ms in all columns, col2 more in the second one, dense more on dense sections.
func shifted(base, col2, dense float64) []*Result {
	var rs []*Result
	for s := range 20 {
		r := &Result{Windows: windowsFor(8, play{winRate: 1, diff: 1})}
		for i := range 400 {
			h := HitRec{Col: i % 4, Pattern: PCalm, Err: base + float64((i*7+s)%11-5)}
			if h.Col == 1 {
				h.Err += col2
			}
			if i >= 200 {
				h.Pattern, h.Err = PTrill, h.Err+dense
			}
			h.J = judge(h.Err, r.Windows, 1)
			r.Hits = append(r.Hits, h)
		}
		rs = append(rs, r)
	}
	return rs
}

func TestOffset(t *testing.T) {
	// a common shift is the offset's business, the columns have nothing to do with it
	o := ByOffset(shifted(12, 0, 0), 4, 20)
	if !o.NeedOffset() || math.Abs(o.Calm.Mean-12) > 0.5 {
		t.Fatalf("common shift: %+v", o.Calm)
	}
	for _, c := range o.Columns {
		if c.Off() {
			t.Fatalf("column %d is marked under a common shift", c.Col)
		}
	}
	// one finger is late
	o = ByOffset(shifted(0, 14, 0), 4, 20)
	for _, c := range o.Columns {
		if c.Off() != (c.Col == 2) {
			t.Fatalf("column %d: %+v", c.Col, c)
		}
	}
	if o.NeedOffset() || !o.Columns[1].Habit() || !(o.Gain > 0) {
		t.Fatalf("one finger: offset %v, gain %v", o.NeedOffset(), o.Gain)
	}
	// late only on dense sections: not the offset
	if o = ByOffset(shifted(0, 0, 10), 4, 20); o.NeedOffset() || !o.Gap.Sure() || math.Abs(o.Gap.Mean-10) > 0.5 {
		t.Fatalf("dense sections: %+v %+v", o.Calm, o.Gap)
	}
	// the offset was changed 12 scores ago: the older ones do not count for it
	rs := append(shifted(1, 0, 0)[:12], shifted(12, 0, 0)...)
	if o = ByOffset(rs, 4, 12); o.NeedOffset() || o.Calm.N != 12 || math.Abs(o.Calm.Mean-1) > 0.5 {
		t.Fatalf("after a change: %+v", o.Calm)
	}
	ByOffset(nil, 7, 0)
}
