// Package beatmap reads osu! maps (.osu) as far as mania needs it.
package beatmap

import (
	"bytes"
	"math"
	"sort"
	"strconv"
	"strings"
)

type Note struct {
	T   float64
	Col int
	End float64 // 0 if this is not a hold note
	LN  bool
	Idx int // order in the file
}

type Map struct {
	Mode       int
	Keys       int
	OD, HP     float64
	Title      string
	TitleASCII string
	Artist     string
	Version    string
	Creator    string
	Audio      string // the name of the song file, or "virtual"
	BeatmapID  int
	SetID      int
	Notes      []Note
	Beats      []Beat
}

// Beat is the beat length from moment T on, ms.
type Beat struct{ T, Len float64 }

// BeatLength is the beat length at moment t; before the first point that point applies too.
func (m *Map) BeatLength(t float64) float64 {
	l := 1000.0 // what the game uses for a map without points
	for i, b := range m.Beats {
		if i > 0 && b.T > t {
			break
		}
		l = b.Len
	}
	return l
}

// LooksLikeBeatmap checks the beginning of a file.
func LooksLikeBeatmap(head []byte) bool {
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	head = bytes.TrimLeft(head, " \t\r\n")
	return bytes.HasPrefix(head, []byte("osu file format"))
}

// QuickMode gets the Mode value from [General] without a full parse.
func QuickMode(b []byte) int {
	i := bytes.Index(b, []byte("\nMode:"))
	if i < 0 {
		return 0
	}
	rest := b[i+6:]
	if j := bytes.IndexByte(rest, '\n'); j >= 0 {
		rest = rest[:j]
	}
	v, _ := strconv.Atoi(strings.TrimSpace(string(rest)))
	return v
}

func num(s string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return def
	}
	return v
}

func Parse(text string) *Map {
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	sec := ""
	kv := map[string]string{}
	var objs []string
	var beats []Beat
	for _, raw := range lines {
		l := strings.TrimSpace(raw)
		if l == "" || strings.HasPrefix(l, "//") {
			continue
		}
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			sec = l[1 : len(l)-1]
			continue
		}
		switch sec {
		case "HitObjects":
			objs = append(objs, l)
		case "TimingPoints":
			p := strings.Split(l, ",")
			if len(p) < 2 || len(p) > 6 && strings.TrimSpace(p[6]) == "0" {
				continue // a green point only changes the scroll speed
			}
			if b := num(strings.TrimSpace(p[1]), -1); b >= 0 {
				beats = append(beats, Beat{num(strings.TrimSpace(p[0]), 0), math.Min(60000, math.Max(6, b))})
			}
		case "General", "Metadata", "Difficulty":
			if k := strings.IndexByte(l, ':'); k > 0 {
				kv[strings.TrimSpace(l[:k])] = strings.TrimSpace(l[k+1:])
			}
		}
	}
	m := &Map{
		Mode: int(num(kv["Mode"], 0)),
		OD:   num(kv["OverallDifficulty"], 5),
		HP:   num(kv["HPDrainRate"], 5),
	}
	sort.SliceStable(beats, func(i, j int) bool { return beats[i].T < beats[j].T })
	m.Beats = beats
	m.Keys = int(math.Round(num(kv["CircleSize"], 7)))
	if m.Keys < 1 {
		m.Keys = 7
	}
	first := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	m.TitleASCII = kv["Title"]
	m.Title = first(kv["TitleUnicode"], kv["Title"])
	m.Artist = first(kv["ArtistUnicode"], kv["Artist"])
	m.Version = kv["Version"]
	m.Creator = kv["Creator"]
	m.Audio = kv["AudioFilename"]
	m.BeatmapID = int(num(kv["BeatmapID"], 0))
	m.SetID = int(num(kv["BeatmapSetID"], 0))
	for _, l := range objs {
		p := strings.Split(l, ",")
		if len(p) < 4 {
			continue
		}
		x := num(p[0], 0)
		t := num(p[2], 0)
		typ := int(num(p[3], 0))
		col := int(math.Floor(x * float64(m.Keys) / 512))
		if col < 0 {
			col = 0
		}
		if col > m.Keys-1 {
			col = m.Keys - 1
		}
		n := Note{T: t, Col: col, Idx: len(m.Notes)}
		if typ&128 != 0 && len(p) > 5 {
			n.End = num(strings.SplitN(p[5], ":", 2)[0], 0)
			n.LN = true
		}
		m.Notes = append(m.Notes, n)
	}
	sort.SliceStable(m.Notes, func(i, j int) bool {
		if m.Notes[i].T != m.Notes[j].T {
			return m.Notes[i].T < m.Notes[j].T
		}
		return m.Notes[i].Col < m.Notes[j].Col
	})
	return m
}
