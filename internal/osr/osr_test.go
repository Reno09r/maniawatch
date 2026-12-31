package osr

import (
	"os"
	"testing"
)

func TestParseSample(t *testing.T) {
	b, err := os.ReadFile("../../testdata/ao-infinity-hyper.osr")
	if err != nil {
		t.Fatal(err)
	}
	if mode, ok := LooksLikeReplay(b[:64]); !ok || mode != 3 {
		t.Fatalf("the header is not recognised as a mania replay: %v %v", mode, ok)
	}
	r, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode != 3 || r.BeatmapMD5 != "0421c0caf11c61fd29448f9090efc2b8" {
		t.Fatalf("mode %d, map %s", r.Mode, r.BeatmapMD5)
	}
	if r.CMax != 578 || r.C300 != 454 || r.C200 != 193 || r.C100 != 65 || r.C50 != 33 || r.CMiss != 54 {
		t.Fatalf("counts: %+v", r)
	}
	if len(r.Frames) < 1000 || r.Played.Year() < 2020 {
		t.Fatalf("%d frames, date %v", len(r.Frames), r.Played)
	}
}

func TestLegacyMods(t *testing.T) {
	names := func(b int32) (s string) {
		for _, m := range legacyMods(b) {
			s += m.Acronym + " "
		}
		return
	}
	if a, b := names(64|512|1<<30), names(32|1<<14); a != "NC MR " || b != "PF " {
		t.Fatalf("%q %q", a, b)
	}
}
