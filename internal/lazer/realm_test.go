package lazer

import (
	"encoding/binary"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Reno09r/maniawatch/internal/store"
)

// realmWriter lays out nodes the way Realm does, enough for a database with one row per leaf column.
type realmWriter []byte

func (w *realmWriter) add(flags byte, size int, body []byte) int64 {
	ref := int64(len(*w))
	*w = append(*w, 'A', 'A', 'A', 'A', flags, byte(size>>16), byte(size>>8), byte(size))
	*w = append(*w, body...)
	*w = append(*w, make([]byte, (8-len(body)%8)%8)...)
	return ref
}

func (w *realmWriter) ints(flags byte, v ...int64) int64 {
	var b []byte
	for _, x := range v {
		b = binary.LittleEndian.AppendUint64(b, uint64(x))
	}
	return w.add(flags|7, len(v), b)
}

func (w *realmWriter) short(v ...string) int64 { // 32 bytes each
	var b []byte
	for _, s := range v {
		e := make([]byte, 32)
		copy(e, s)
		e[31] = byte(31 - len(s))
		b = append(b, e...)
	}
	return w.add(1<<3|6, len(v), b)
}

func (w *realmWriter) medium(v ...string) int64 { // up to 63 bytes
	var ends []int64
	var b []byte
	for _, s := range v {
		b = append(append(b, s...), 0)
		ends = append(ends, int64(len(b)))
	}
	return w.ints(0x40, w.ints(0, ends...), w.add(2<<3|4, len(b), b), 0)
}

func (w *realmWriter) long(v ...string) int64 {
	var refs []int64
	for _, s := range v {
		refs = append(refs, w.add(2<<3|4, len(s)+1, append([]byte(s), 0)))
	}
	return w.ints(0x60, refs...)
}

// table takes the keys of the rows: a node with them, or an odd number for rows without gaps.
func (w *realmWriter) table(rows int64, names []string, cols ...int64) int64 {
	keys := make([]int64, len(names))
	for i := range keys {
		keys[i] = int64(i)
	}
	spec := w.ints(0x40, 0, w.short(names...), 0, 0, 0, w.ints(0, keys...))
	leaf := w.ints(0x40, append([]int64{rows}, cols...)...)
	return w.ints(0x40, spec, 0, w.ints(0xc0, 0, 1<<1|1, 0, leaf))
}

func testRealm(osu, song string) []byte {
	w := make(realmWriter, 24)
	copy(w[16:], "T-DB\x18\x18\x00\x01")
	files := w.table(2<<1|1, []string{"Hash"}, w.long(osu, song))
	named := w.table(w.add(4, 2, []byte{5, 200}), []string{"File", "Filename"}, w.ints(0, 1, 2), w.medium("Map [Hard].osu", `Sound\Song.MP3`))
	sets := w.table(1<<1|1, []string{"Files"}, w.ints(0x40, w.ints(0, 5, 200)))
	top := w.ints(0x40, w.short("class_File", "class_RealmNamedFileUsage", "class_BeatmapSet"), w.ints(0x40, files, named, sets))
	binary.LittleEndian.PutUint64(w[8:], uint64(top)) // the last byte of the header says that this one of the two is in use
	return w
}

func TestAudio(t *testing.T) {
	dir := t.TempDir()
	osu, song := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	put := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	db := testRealm(osu, song)
	put(filepath.Join(dir, "client.realm"), string(db))
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Scanner{Store: st, Log: log.New(io.Discard, "", 0)}
	s.status.Loc.Dir, s.status.Stable = dir, dir
	for name, md5 := range map[string]string{osu: "lazer", "1 A/m.osu": "stable", "1 A/bad.osu": "outside", "1 A/none.osu": "virtual"} {
		if err := st.PutFile(name, "osu", md5, 3, 0); err != nil {
			t.Fatal(err)
		}
	}
	put(hashPath(filepath.Join(dir, "files"), osu), "osu file format v14\n[General]\nAudioFilename: sound/song.mp3\n")
	put(filepath.Join(dir, "Songs", "1 A", "m.osu"), "osu file format v14\n[General]\nAudioFilename: a.ogg\n")
	put(filepath.Join(dir, "Songs", "1 A", "bad.osu"), "osu file format v14\n[General]\nAudioFilename: ..\\..\\secret.mp3\n")
	put(filepath.Join(dir, "Songs", "1 A", "none.osu"), "osu file format v14\n[General]\nAudioFilename: virtual\n")
	for md5, want := range map[string][2]string{
		"lazer":   {hashPath(filepath.Join(dir, "files"), song), "audio/mpeg"},
		"stable":  {filepath.Join(dir, "Songs", "1 A", "a.ogg"), "audio/ogg"},
		"outside": {}, "virtual": {}, "unknown": {},
	} {
		if path, typ, err := s.Audio(md5); path != want[0] || path != "" && typ != want[1] || err != nil {
			t.Errorf("%s: %q, %q, %v", md5, path, typ, err)
		}
	}

	// a database that is broken or caught in the middle of a write gives an error or less data, but never a crash
	bad := filepath.Join(dir, "bad.realm")
	for i := range db {
		b := append([]byte(nil), db...)
		b[i] ^= 0xff
		put(bad, string(b))
		mapSets(bad)
		put(bad, string(db[:i]))
		if _, err := mapSets(bad); err == nil {
			t.Fatalf("no error for a file cut at %d of %d", i, len(db))
		}
	}
}
