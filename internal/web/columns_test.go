package web

import (
	"strings"
	"testing"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/lang"
)

func TestColumnSays(t *testing.T) {
	ok := analysis.ColumnRow{Col: 1, Fair: 90, Own: analysis.Est{N: 20, Same: 20, Mean: 5, SE: 0.5}}
	ok.Acc = 95
	bad := analysis.ColumnRow{Col: 2, Fair: 95, Own: analysis.Est{N: 20, Same: 19, Mean: -6, SE: 0.5}}
	bad.Acc, bad.Miss, bad.MissRate, bad.Rest.MissRate, bad.Rest.Acc = 88, 50, 0.05, 0.01, 95
	bad.Causes[analysis.CLate], bad.Causes[analysis.CEarly] = 40, 10
	weak, good := columnSays(lang.EN, []analysis.ColumnRow{ok, bad})
	if len(weak) != 1 || !strings.Contains(weak[0].Title, "Column 2") || !strings.Contains(strings.Join(weak[0].Why, " "), "You are late more often") || !strings.Contains(good, "column 1") {
		t.Fatalf("%+v / %s", weak, good)
	}
	bad.Own.SE = 5 // the difference is within the margin of error: no finding
	ok.Own.SE = 5
	if weak, good = columnSays(lang.EN, []analysis.ColumnRow{ok, bad}); len(weak) != 0 || !strings.Contains(good, "no steady difference") {
		t.Fatalf("a finding out of noise: %+v / %s", weak, good)
	}
}
