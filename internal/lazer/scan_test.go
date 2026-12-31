package lazer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Reno09r/maniawatch/internal/store"
)

// putHashed stores a file the way lazer does: files/<1>/<2>/<sha256>.
func putHashed(t *testing.T, root string, b []byte) string {
	t.Helper()
	s := sha256.Sum256(b)
	h := hex.EncodeToString(s[:])
	p := filepath.Join(root, "files", h[:1], h[:2], h)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return h
}

func read(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The standard folder on a Mac with storage.ini, the data on an "external drive".
func TestScanExternalStorage(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "Library", "Application Support", "osu")
	ext := filepath.Join(tmp, "Volumes", "External", "osu-data")
	os.MkdirAll(base, 0o755)
	os.WriteFile(filepath.Join(base, "storage.ini"), []byte("FullPath = "+ext+"\n"), 0o644)

	st, err := store.Open(filepath.Join(tmp, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := &Scanner{Explicit: base, Store: st, Log: log.New(io.Discard, "", 0)}

	// the drive is not connected
	err = sc.Scan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "external drive") {
		t.Fatalf("want an error about the drive, got %v", err)
	}

	// the drive is connected: only the replay and an unrelated file at first
	replay := putHashed(t, ext, read(t, "../../testdata/ao-infinity-hyper.osr"))
	putHashed(t, ext, []byte("\x89PNG not a replay, just some background image bytes ............"))
	if err := sc.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, _, err := st.Score(replay)
	if err != nil || s.Status != "no_map" {
		t.Fatalf("want status no_map without the map: %+v %v", s, err)
	}

	// the map has appeared (downloaded later, say): the analysis is done by itself
	putHashed(t, ext, read(t, "../../testdata/ao-infinity-hyper.osu"))
	if err := sc.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, res, err := st.Score(replay)
	if err != nil || s.Status != "ok" || res == nil {
		t.Fatalf("no analysis: %+v %v", s, err)
	}
	if s.Miss != 54 || res.SimCounts[0] != 578 || s.Err != "" {
		t.Fatalf("wrong numbers: miss %d, MAX %d, err %q", s.Miss, res.SimCounts[0], s.Err)
	}
	if got := sc.Status().Loc.Dir; got != ext {
		t.Fatalf("folder %q, want %q", got, ext)
	}
	// a second pass reads nothing again
	if err := sc.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := sc.Status().Checked; n != 0 {
		t.Fatalf("%d files read again", n)
	}
}

// The offset of lazer is remembered, and a change of it is dated by the settings file. That file is only read.
func TestOffsetChange(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "files"), 0o755)
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := &Scanner{Explicit: dir, Store: st, Log: log.New(io.Discard, "", 0)}
	ini, day := filepath.Join(dir, "game.ini"), time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	for i, x := range []struct {
		text    string
		was, is float64
		at      time.Time
	}{
		{"", 0, 0, time.Time{}}, // no setting yet
		{"Skin = x\nAudioOffset = 3.0\n", 0, 3, time.Time{}},
		{"Skin = y\nAudioOffset = 3.0\n", 0, 3, time.Time{}}, // another setting was changed
		{"AudioOffset = -4.5\n", 3, -4.5, day.AddDate(0, 0, 3)},
		{"Skin = x\nAudioOffset = -4.5\n", 3, -4.5, day.AddDate(0, 0, 3)},
		{"AudioOffset = 3\n", -4.5, 3, day.AddDate(0, 0, 5)}, // back again
	} {
		os.WriteFile(ini, []byte(x.text), 0o644)
		os.Chtimes(ini, day.AddDate(0, 0, i), day.AddDate(0, 0, i))
		if err := sc.Scan(context.Background()); err != nil {
			t.Fatal(err)
		}
		if o, err := st.Offset(); err != nil || o.Was != x.was || o.Now != x.is || !o.At.Equal(x.at) {
			t.Fatalf("step %d: %+v %v", i, o, err)
		}
	}
}
