// Package osr reads osu! replay files (.osr), including replays from the lazer storage.
package osr

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ulikunitz/xz/lzma"
)

// Frame is one replay frame: time from the start (ms) and a mask of pressed columns.
type Frame struct {
	T    int64
	Keys int
}

type Replay struct {
	Mode        int
	Version     int32
	BeatmapMD5  string
	Player      string
	ReplayMD5   string
	C300, C100  int
	C50, CMax   int
	C200, CMiss int
	Score       int32
	Combo       int
	Perfect     bool
	Mods        []Mod
	Stable      bool  // the replay was recorded in osu!stable
	Timestamp   int64 // .NET ticks
	Played      time.Time
	OnlineID    int64 // score id on osu.ppy.sh, if lazer recorded it
	ScoreURL    string
	Frames      []Frame
}

// Mod is a mod with its settings, as lazer writes it. Without settings the default applies.
type Mod struct {
	Acronym  string         `json:"acronym"`
	Settings map[string]any `json:"settings"`
}

// Num is a numeric mod setting, or def if it was not changed.
func (m Mod) Num(key string, def float64) float64 {
	if v, ok := m.Settings[key].(float64); ok {
		return v
	}
	return def
}

// legacyMods is the mods from the header bits: stable and early lazer versions have no others.
func legacyMods(b int32) []Mod {
	var out []Mod
	for _, n := range []struct {
		bit  int32
		name string
		over int32 // hidden when this bit is set: NC is written together with DT, PF together with SD
	}{{1, "NF", 0}, {2, "EZ", 0}, {8, "HD", 0}, {16, "HR", 0}, {32, "SD", 1 << 14}, {64, "DT", 1 << 9}, {256, "HT", 0}, {512, "NC", 0},
		{1024, "FL", 0}, {1 << 14, "PF", 0}, {1 << 20, "FI", 0}, {1 << 21, "RD", 0}, {1 << 29, "SV2", 0}, {1 << 30, "MR", 0}} {
		if b&n.bit != 0 && b&n.over == 0 {
			out = append(out, Mod{Acronym: n.name})
		}
	}
	return out
}

const dotnetEpochTicks = 621355968000000000

type reader struct {
	b []byte
	i int
}

var errShort = errors.New("the file is cut short")

func (r *reader) need(n int) error {
	if r.i+n > len(r.b) {
		return errShort
	}
	return nil
}
func (r *reader) u8() (int, error) {
	if err := r.need(1); err != nil {
		return 0, err
	}
	v := r.b[r.i]
	r.i++
	return int(v), nil
}
func (r *reader) u16() (int, error) {
	if err := r.need(2); err != nil {
		return 0, err
	}
	v := binary.LittleEndian.Uint16(r.b[r.i:])
	r.i += 2
	return int(v), nil
}
func (r *reader) i32() (int32, error) {
	if err := r.need(4); err != nil {
		return 0, err
	}
	v := int32(binary.LittleEndian.Uint32(r.b[r.i:]))
	r.i += 4
	return v, nil
}
func (r *reader) i64() (int64, error) {
	if err := r.need(8); err != nil {
		return 0, err
	}
	v := int64(binary.LittleEndian.Uint64(r.b[r.i:]))
	r.i += 8
	return v, nil
}
func (r *reader) uleb() (int, error) {
	res, sh := 0, 0
	for {
		x, err := r.u8()
		if err != nil {
			return 0, err
		}
		res |= (x & 0x7f) << sh
		sh += 7
		if x&0x80 == 0 {
			return res, nil
		}
		if sh > 35 {
			return 0, errors.New("number is too long")
		}
	}
}
func (r *reader) str() (string, error) {
	f, err := r.u8()
	if err != nil {
		return "", err
	}
	if f == 0 {
		return "", nil
	}
	if f != 0x0b {
		return "", errors.New("broken string in .osr")
	}
	l, err := r.uleb()
	if err != nil {
		return "", err
	}
	if err := r.need(l); err != nil {
		return "", err
	}
	s := string(r.b[r.i : r.i+l])
	r.i += l
	return s, nil
}

// LooksLikeReplay quickly checks the beginning of a file: this is how replays are told from
// the rest in the lazer storage, where files have no extensions. It returns the game mode.
func LooksLikeReplay(head []byte) (mode int, ok bool) {
	if len(head) < 40 {
		return 0, false
	}
	mode = int(head[0])
	if mode > 3 {
		return 0, false
	}
	ver := binary.LittleEndian.Uint32(head[1:5])
	if ver < 20000000 || ver > 40000000 {
		return 0, false
	}
	if head[5] != 0x0b || head[6] != 32 {
		return 0, false
	}
	for _, c := range head[7:39] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return 0, false
		}
	}
	return mode, true
}

func decompress(b []byte) ([]byte, error) {
	zr, err := lzma.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// Parse reads a whole .osr.
func Parse(b []byte) (*Replay, error) {
	r := &reader{b: b}
	rp := &Replay{}
	var err error
	step := func(f func() error) {
		if err == nil {
			err = f()
		}
	}
	step(func() (e error) { rp.Mode, e = r.u8(); return })
	step(func() (e error) { rp.Version, e = r.i32(); return })
	step(func() (e error) { rp.BeatmapMD5, e = r.str(); return })
	step(func() (e error) { rp.Player, e = r.str(); return })
	step(func() (e error) { rp.ReplayMD5, e = r.str(); return })
	step(func() (e error) { rp.C300, e = r.u16(); return })
	step(func() (e error) { rp.C100, e = r.u16(); return })
	step(func() (e error) { rp.C50, e = r.u16(); return })
	step(func() (e error) { rp.CMax, e = r.u16(); return })
	step(func() (e error) { rp.C200, e = r.u16(); return })
	step(func() (e error) { rp.CMiss, e = r.u16(); return })
	step(func() (e error) { rp.Score, e = r.i32(); return })
	step(func() (e error) { rp.Combo, e = r.u16(); return })
	step(func() error { p, e := r.u8(); rp.Perfect = p != 0; return e })
	step(func() error {
		b, e := r.i32()
		rp.Mods, rp.Stable = legacyMods(b), rp.Version < 30000000 // lazer versions start from this number
		return e
	})
	step(func() (e error) { _, e = r.str(); return }) // HP bar
	step(func() (e error) { rp.Timestamp, e = r.i64(); return })
	var length int32
	step(func() (e error) { length, e = r.i32(); return })
	if err != nil {
		return nil, fmt.Errorf(".osr header: %w", err)
	}
	if length < 0 || r.i+int(length) > len(b) {
		return nil, fmt.Errorf(".osr header: %w", errShort)
	}
	raw, err := decompress(b[r.i : r.i+int(length)])
	if err != nil {
		return nil, fmt.Errorf("unpacking frames: %w", err)
	}
	r.i += int(length)

	// the end: score id (stable) and the JSON from lazer with online_id
	func() {
		id, e := r.i64()
		if e != nil {
			return
		}
		if id > 0 {
			rp.OnlineID = id
			rp.ScoreURL = fmt.Sprintf("https://osu.ppy.sh/scores/mania/%d", id)
		}
		l, e := r.i32()
		if e != nil || l <= 0 || r.i+int(l) > len(b) {
			return
		}
		j, e := decompress(b[r.i : r.i+int(l)])
		if e != nil {
			return
		}
		var info struct {
			OnlineID int64  `json:"online_id"`
			Mods     *[]Mod `json:"mods"`
		}
		if json.Unmarshal(j, &info) != nil {
			return
		}
		if info.Mods != nil { // settings and mods that had no bit of their own are here
			rp.Mods = *info.Mods
		}
		if info.OnlineID > 0 {
			rp.OnlineID = info.OnlineID
			rp.ScoreURL = fmt.Sprintf("https://osu.ppy.sh/scores/%d", info.OnlineID)
		}
	}()

	var t int64
	for _, fr := range strings.Split(string(raw), ",") {
		p := strings.Split(fr, "|")
		if len(p) < 4 {
			continue
		}
		w, e1 := strconv.ParseInt(strings.TrimSpace(p[0]), 10, 64)
		x, e2 := strconv.ParseFloat(strings.TrimSpace(p[1]), 64)
		if e1 != nil || e2 != nil {
			continue
		}
		if w == -12345 {
			continue
		}
		t += w
		rp.Frames = append(rp.Frames, Frame{T: t, Keys: int(math.Round(x))})
	}
	if rp.Timestamp > dotnetEpochTicks {
		rp.Played = time.UnixMilli((rp.Timestamp - dotnetEpochTicks) / 10000)
	}
	return rp, nil
}
