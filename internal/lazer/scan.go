package lazer

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/osr"
	"github.com/Reno09r/maniawatch/internal/prism"
	"github.com/Reno09r/maniawatch/internal/store"
)

// Status is what the scan is doing now, for the page.
type Status struct {
	Loc      Location // empty if lazer is not installed
	Stable   string   // the osu!stable folder, if there is one
	Err      error    // shown on the page, see lang.Err
	Scanning bool
	LastScan time.Time
	LastDur  time.Duration
	LastNew  int // new scores in the last pass
	Checked  int // files checked in the last pass
}

// Scanner watches the osu! files and analyses new mania replays.
type Scanner struct {
	Explicit string // the lazer folder, if it was set by hand
	Stable   string // the same for osu!stable
	Store    *store.Store
	Log      *log.Logger

	mu     sync.Mutex
	runMu  sync.Mutex
	status Status
	known  map[string]int64 // modification time; 0 for lazer files, which never change
	online time.Time        // which online.db has been read

	files, replays, songs string // folders of this pass: lazer files/, stable Data/r and Songs
	songDirs              map[string]songDir
	audio                 songs
}

func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Scanner) set(f func(*Status)) {
	s.mu.Lock()
	f(&s.status)
	s.mu.Unlock()
}

// Run scans at once and then every interval until ctx is cancelled.
// trigger starts a pass by hand (the button on the page).
func (s *Scanner) Run(ctx context.Context, interval time.Duration, trigger <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := s.Scan(ctx); err != nil && !errors.Is(err, context.Canceled) {
			s.Log.Printf("scan: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-trigger:
		}
	}
}

// noteOffset remembers the audio offset of lazer. When exactly it was changed is not known, only that it was no later than
// the file was written, so a few scores with the new offset may be taken for old ones, but not the other way round.
func (s *Scanner) noteOffset(path string) {
	ms, err := strconv.ParseFloat(iniValue(path, "AudioOffset"), 64)
	st, e := os.Stat(path)
	if err != nil || e != nil {
		return // no such setting: the game has not saved it yet
	}
	if err := s.Store.PutOffset(ms, st.ModTime()); err != nil {
		s.Log.Printf("audio offset: %v", err)
	}
}

// Scan is one pass over the lazer and stable folders.
func (s *Scanner) Scan(ctx context.Context) error {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	loc := Resolve(s.Explicit)
	bad := loc.Check()
	stable, err := FindStable(s.Stable)
	s.files, s.replays, s.songs = "", "", ""
	if bad == nil {
		s.files = loc.FilesDir()
		s.noteOffset(filepath.Join(loc.Dir, "game.ini"))
	}
	if stable != "" {
		s.replays, s.songs = filepath.Join(stable, "Data", "r"), songsDir(stable)
		if s.Explicit == "" && loc.Dir == DefaultDir() && !exists(loc.Dir) {
			loc, bad = Location{}, nil // lazer is not installed, stable is enough
		}
	}
	bad = errors.Join(bad, err)
	s.set(func(st *Status) { st.Loc, st.Stable = loc, stable })
	if s.files == "" && stable == "" {
		s.set(func(st *Status) { st.Err = bad })
		return bad
	}
	if s.known == nil {
		k, err := s.Store.KnownFiles()
		if err != nil {
			return err
		}
		s.known, s.songDirs = k, map[string]songDir{}
	}
	start := time.Now()
	s.set(func(st *Status) {
		st.Scanning, st.Err = true, bad // one of the folders may be unavailable, the other one is still scanned
	})
	defer s.set(func(st *Status) { st.Scanning = false })

	newScores, checked := 0, 0
	visit := func(path, name string, mtime int64) bool {
		if m, ok := s.known[name]; ok && m == mtime {
			return true
		}
		checked++
		isNew, done, e := s.handle(path, name, mtime)
		if e != nil {
			s.Log.Printf("%s: %v", name, e)
		}
		if done {
			s.known[name] = mtime
		}
		if isNew {
			newScores++
		}
		if checked%5000 == 0 {
			s.Log.Printf("%d new files checked…", checked)
			s.set(func(st *Status) { st.Checked = checked })
		}
		return done
	}
	err = nil
	if s.files != "" {
		err = filepath.WalkDir(s.files, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == s.files {
					return err
				}
				return nil // unavailable subfolder: skip it
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !d.IsDir() {
				visit(path, d.Name(), 0)
			}
			return nil
		})
	}
	if err == nil && stable != "" {
		err = s.scanSongs(ctx, s.songs, visit) // maps first, so that replays find them right away
		rs, _ := os.ReadDir(s.replays)         // the folder does not exist until something is played in stable
		for _, f := range rs {
			if err == nil {
				err = ctx.Err()
			}
			if err == nil && strings.HasSuffix(f.Name(), ".osr") {
				visit(filepath.Join(s.replays, f.Name()), f.Name(), 0)
			}
		}
	}
	if err != nil {
		s.set(func(st *Status) { st.Err = err })
		return err
	}
	// replays whose map was missing before, and analyses of an old version
	ids, err := s.Store.ScoresNeeding(analysis.Version)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if p := s.pathOf(id); p != "" {
			if _, _, e := s.processReplay(p, id); e != nil {
				s.Log.Printf("%s: %v", id, e)
			}
		}
	}
	if err := s.indexMaps(ctx); err != nil {
		return err
	}
	if s.files != "" {
		s.refreshRanked(filepath.Join(loc.Dir, "online.db"))
	}
	dur := time.Since(start)
	s.set(func(st *Status) {
		st.LastScan, st.LastDur, st.LastNew, st.Checked = time.Now(), dur, newScores, checked
	})
	if checked > 0 || newScores > 0 {
		s.Log.Printf("pass took %v: %d new files, %d new scores", dur.Round(time.Millisecond), checked, newScores)
	}
	return bad
}

// refreshRanked learns from the lazer list which maps are ranked. Without the list the status stays unknown.
func (s *Scanner) refreshRanked(path string) {
	st, err := os.Stat(path)
	if err != nil || st.ModTime().Equal(s.online) {
		return
	}
	if err := s.Store.RefreshRanked(path); err != nil {
		s.Log.Printf("ranked map list: %v", err)
		return
	}
	s.online = st.ModTime()
}

// indexMaps builds profiles of mania maps that are not in the database yet: suggestions are picked from them.
func (s *Scanner) indexMaps(ctx context.Context) error {
	names, err := s.Store.MapsNeeding(analysis.Version)
	if err != nil {
		return err
	}
	if len(names) > 0 {
		s.online = time.Time{} // the status of new maps has not been checked yet
	}
	for _, n := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		b, err := os.ReadFile(s.usualPath(n))
		if err != nil {
			continue // the game may have deleted the map
		}
		sum := md5.Sum(b)
		m := beatmap.Parse(string(b))
		profile := analysis.ProfileMap(m)
		if profile.Prism, err = prism.OfMap(b, m); err != nil { // suggestions by pattern do not need it
			s.Log.Printf("%s: %v", n, err)
		}
		if err := s.Store.PutMap(store.Map{Name: n, MD5: hex.EncodeToString(sum[:]), Title: m.Title, Artist: m.Artist, Version: m.Version,
			Keys: m.Keys, Notes: len(m.Notes), OD: m.OD, Profile: profile}, analysis.Version); err != nil {
			return err
		}
	}
	return nil
}

// usualPath is where a file with this name lives. In lazer it is files/<1 character>/<2 characters>/<hash>. In stable
// names have an extension: a map is named by its path inside Songs, a replay lies right in Data/r.
func (s *Scanner) usualPath(name string) string {
	dir, rel := s.files, filepath.Join(name[:1], name[:2], name)
	switch filepath.Ext(name) {
	case ".osu":
		dir, rel = s.songs, filepath.FromSlash(name)
	case ".osr":
		dir, rel = s.replays, name
	}
	if dir == "" {
		return "" // this game is unavailable now
	}
	return filepath.Join(dir, rel)
}

// pathOf is the same, but the file is checked, and a lazer file is searched for in the whole storage if needed.
func (s *Scanner) pathOf(name string) string {
	p := s.usualPath(name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if s.files == "" || filepath.Ext(name) != "" {
		return ""
	}
	var found string
	filepath.WalkDir(s.files, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == name {
			found = path
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// handle looks at one new file. done=false means "try again next time".
func (s *Scanner) handle(path, name string, mtime int64) (newScore, done bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return false, false, err
	}
	head := make([]byte, 64)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	f.Close()

	switch {
	case beatmap.LooksLikeBeatmap(head):
		b, err := os.ReadFile(path)
		if err != nil {
			return false, false, err
		}
		sum := md5.Sum(b)
		return false, true, s.Store.PutFile(name, "osu", hex.EncodeToString(sum[:]), beatmap.QuickMode(b), mtime)
	default:
		if mode, ok := osr.LooksLikeReplay(head); ok {
			if mode != 3 {
				return false, true, s.Store.PutFile(name, "osr", "", mode, mtime)
			}
			isNew, done, err := s.processReplay(path, name)
			if done {
				if e := s.Store.PutFile(name, "osr", "", mode, mtime); e != nil {
					return isNew, false, e
				}
			}
			return isNew, done, err
		}
		return false, true, s.Store.PutFile(name, "other", "", 0, mtime)
	}
}

func (s *Scanner) processReplay(path, name string) (newScore, done bool, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, false, err
	}
	rp, err := osr.Parse(b)
	if err != nil {
		// the file may still be being written: try fresh ones again
		if st, e := os.Stat(path); e == nil && time.Since(st.ModTime()) < 2*time.Minute {
			return false, false, err
		}
		return false, true, s.Store.PutFile(name, "bad", "", 3, 0)
	}
	sc := store.Score{ID: name, Player: rp.Player, Played: rp.Played, BeatmapMD5: rp.BeatmapMD5, Mods: analysis.ModText(rp.Mods), NoPP: !analysis.ModsRanked(rp.Mods),
		ScoreValue: int(rp.Score), Combo: rp.Combo, ScoreURL: rp.ScoreURL, Status: "no_map"}
	if dup, err := s.Store.HaveCopy(sc); err != nil || dup { // stable scores imported into lazer are in both games
		return false, err == nil, err
	}
	mapName, ok, err := s.Store.MapByMD5(rp.BeatmapMD5)
	if err != nil {
		return false, false, err
	}
	if !ok {
		return true, true, s.Store.PutScore(sc, nil)
	}
	mb, err := os.ReadFile(s.pathOf(mapName))
	if err != nil {
		return false, false, err
	}
	m := beatmap.Parse(string(mb))
	sc.Title, sc.Artist, sc.Version, sc.Keys, sc.OD, sc.Notes = m.Title, m.Artist, m.Version, m.Keys, m.OD, len(m.Notes)
	if m.Mode != 3 {
		sc.Status = "convert"
		sc.Err = "convert from another mode"
		return true, true, s.Store.PutScore(sc, nil)
	}
	if rp.Stable && slices.ContainsFunc(rp.Mods, func(x osr.Mod) bool { return x.Acronym == "RD" }) {
		sc.Status = "random"
		sc.Err = "Random in osu!stable: the replay does not record the column order"
		return true, true, s.Store.PutScore(sc, nil)
	}
	if sc.Prism, err = prism.Rate(mb, m, rp); err != nil { // the rest of the analysis does not need it
		s.Log.Printf("%s: %v", name, err)
	}
	res := analysis.Analyze(m, rp)
	sc.Status = "ok"
	sc.OD, sc.Notes = res.Map.OD, res.Map.Notes // Difficulty Adjust and Invert change them
	sc.AnalysisVersion = analysis.Version
	sc.Acc, sc.Miss, sc.Mean, sc.UR, sc.Max300, sc.Duration = res.All.Acc, res.All.Miss, res.All.Mean, res.All.UR, res.MaxTo300, res.DurationMS
	sc.Stars, sc.PP, sc.Course = res.Stars, res.PP, res.Course
	if res.SimCounts != res.ReplayCounts {
		sc.Err = "the recount differs from the game"
	}
	return true, true, s.Store.PutScore(sc, res)
}
