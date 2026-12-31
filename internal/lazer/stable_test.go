package lazer

import (
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Reno09r/maniawatch/internal/store"
)

func write(t *testing.T, b []byte, parts ...string) {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A stable folder with maps on another drive, next to a lazer with the same score imported.
func TestScanStable(t *testing.T) {
	tmp := t.TempDir()
	stable, songs, lz := filepath.Join(tmp, "osu!"), filepath.Join(tmp, "D", "Songs"), filepath.Join(tmp, "lazer")
	osu, osr := read(t, "../../testdata/ao-infinity-hyper.osu"), read(t, "../../testdata/ao-infinity-hyper.osr")
	write(t, []byte("Username = x\r\nBeatmapDirectory = "+songs+"\r\n"), stable, "osu!.x.cfg")
	write(t, osr, stable, "Data", "r", "abc-123.osr")
	write(t, osu, songs, "pack", "1 set", "hyper.osu")
	write(t, []byte("not a map"), songs, "pack", "1 set", "bg.jpg")
	putHashed(t, lz, osr)
	putHashed(t, lz, osu)

	st, err := store.Open(filepath.Join(tmp, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	scan := func(sc *Scanner) {
		t.Helper()
		if err := sc.Scan(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	quiet := log.New(io.Discard, "", 0)
	sc := &Scanner{Explicit: lz, Stable: stable, Store: st, Log: quiet}
	scan(sc)
	if _, _, n := st.Counts(); n != 1 {
		t.Fatalf("%d scores, the same score from both games must be there once", n)
	}
	if ms, err := st.Maps(7); err != nil || len(ms) != 1 {
		t.Fatalf("%d maps (%v), want one", len(ms), err)
	}
	scan(sc)
	if n := sc.Status().Checked; n != 0 {
		t.Fatalf("%d files read again", n)
	}

	// lazer is not installed at all: this is not an error
	for _, k := range []string{"HOME", "APPDATA", "XDG_DATA_HOME"} {
		t.Setenv(k, filepath.Join(tmp, "home"))
	}
	st3, err := store.Open(filepath.Join(tmp, "db3.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st3.Close()
	alone := &Scanner{Stable: stable, Store: st3, Log: quiet}
	scan(alone)
	if _, _, n := st3.Counts(); n != 1 || alone.Status().Err != nil || alone.Status().Loc.Dir != "" {
		t.Fatalf("stable only: %d scores, %+v", n, alone.Status())
	}

	// the lazer folder was given but does not exist: stable is analysed, the lazer problem is reported
	st2, err := store.Open(filepath.Join(tmp, "db2.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	sc = &Scanner{Explicit: filepath.Join(tmp, "missing"), Stable: stable, Store: st2, Log: quiet}
	if err := sc.Scan(context.Background()); err == nil || sc.Status().Err == nil {
		t.Error("nothing is said about the missing lazer folder")
	}
	if s, res, err := st2.Score("abc-123.osr"); err != nil || s.Status != "ok" || res == nil || s.Miss != 54 {
		t.Fatalf("the stable score is not analysed: %+v %v", s, err)
	}

	// the author updated the map in place: one stays in the library, the new one
	p := filepath.Join(songs, "pack", "1 set", "hyper.osu")
	write(t, bytes.Replace(osu, []byte("Version:"), []byte("Version:v2 "), 1), p)
	later := time.Now().Add(time.Minute)
	os.Chtimes(p, later, later)
	os.Chtimes(filepath.Dir(p), later, later)
	sc.Scan(context.Background())
	if ms, _ := st2.Maps(7); len(ms) != 1 || ms[0].Version[:2] != "v2" {
		t.Fatalf("after the map update: %+v", ms)
	}
}

func TestFindStable(t *testing.T) {
	if _, err := FindStable(t.TempDir()); err == nil {
		t.Error("an empty folder is taken for stable")
	}
	for cmd, want := range map[string]string{
		`"C:\Games\osu!\osu!.exe" "%1"`: `C:\Games\osu!`,
		`osu!.exe`:                      "",
		"":                              "",
	} {
		if got := exeDir(cmd); got != want {
			t.Errorf("%s: %q, want %q", cmd, got, want)
		}
	}
}
