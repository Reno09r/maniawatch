package web

import (
	"math"
	"slices"
	"sort"
	"time"

	"github.com/Reno09r/maniawatch/internal/store"
)

// countsPP is whether this score's PP counts towards the osu! profile.
func countsPP(sc store.Score) bool {
	return sc.Status == "ok" && sc.Ranked == store.RankedYes && !sc.NoPP && sc.PP > 0 // NaN does not pass
}

// ppBonus is the profile bonus for the number of ranked maps with scores, as in UserTotalPerformanceAggregateHelper
// of the osu! server (github.com/ppy/osu-queue-score-statistics, MIT).
func ppBonus(maps int) float64 {
	return (417 - 1.0/3) * (1 - math.Pow(0.995, float64(min(maps, 1000))))
}

// PPGain is how much a map added to the profile in a day.
type PPGain struct {
	store.Score         // the best score of the day on it
	Was         float64 // best PP before this day, 0 means a new map
	Gain        float64 // including the bonus for a new map
}

// PPDay is the profile's gain over a calendar day: the total after the last score of the day minus the total before the first.
type PPDay struct {
	Day         time.Time
	N           int // scores that day, all attempts included
	Gain, Bonus float64
	Total       float64 // total with the bonus at the end of the day
	By          []PPGain
}

// ppDays replays the history (newest scores first) from the start and watches the profile grow. Newest days first.
func ppDays(scores []store.Score) []PPDay {
	var days []PPDay
	best := map[string]float64{}
	var top []float64 // best PP by map, ascending
	total := func() (t float64) {
		w := 1.0
		for _, pp := range slices.Backward(top) {
			t, w = t+w*pp, w*0.95
		}
		return t + ppBonus(len(top))
	}
	now := 0.0
	for _, sc := range slices.Backward(scores) {
		y, m, d := sc.Played.Local().Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
		if len(days) == 0 || !days[len(days)-1].Day.Equal(day) {
			days = append(days, PPDay{Day: day, Total: now})
		}
		cur := &days[len(days)-1]
		cur.N++
		was := best[sc.BeatmapMD5]
		if !countsPP(sc) || sc.PP <= was {
			continue
		}
		if was > 0 {
			i, _ := slices.BinarySearch(top, was)
			top = slices.Delete(top, i, i+1)
		} else {
			cur.Bonus += ppBonus(len(top)+1) - ppBonus(len(top))
		}
		i, _ := slices.BinarySearch(top, sc.PP)
		top, best[sc.BeatmapMD5] = slices.Insert(top, i, sc.PP), sc.PP
		gain := total() - now
		now += gain
		cur.Gain, cur.Total = cur.Gain+gain, now
		if i := slices.IndexFunc(cur.By, func(g PPGain) bool { return g.BeatmapMD5 == sc.BeatmapMD5 }); i >= 0 {
			cur.By[i].Score, cur.By[i].Gain = sc, cur.By[i].Gain+gain
		} else {
			cur.By = append(cur.By, PPGain{sc, was, gain})
		}
	}
	for _, d := range days {
		sort.SliceStable(d.By, func(i, j int) bool { return d.By[i].Gain > d.By[j].Gain })
	}
	slices.Reverse(days)
	return days
}

// Today is whether this is the current day.
func (d PPDay) Today() bool { return d.Day.Format("20060102") == time.Now().Format("20060102") }
