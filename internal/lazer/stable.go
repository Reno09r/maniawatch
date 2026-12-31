package lazer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Reno09r/maniawatch/internal/lang"
)

// FindStable finds the osu!stable folder or returns an empty string. explicit is the path from the flag
// or OSU_STABLE; the program itself looks for stable only on Windows, in the same places as lazer.
func FindStable(explicit string) (string, error) {
	isStable := func(dir string) bool {
		return exists(filepath.Join(dir, "Songs")) || exists(filepath.Join(dir, "Data", "r"))
	}
	if explicit != "" {
		if !isStable(explicit) {
			return "", lang.Text{EN: fmt.Sprintf("there are no Songs and Data/r folders in %q. Check the path to osu!stable (the -stable flag or OSU_STABLE)", explicit),
				RU: fmt.Sprintf("в %q нет папок Songs и Data/r. Проверь путь к osu!stable (флаг -stable или OSU_STABLE)", explicit)}
		}
		return explicit, nil
	}
	if runtime.GOOS != "windows" {
		return "", nil
	}
	for _, dir := range append(registryDirs(), filepath.Join(os.Getenv("LOCALAPPDATA"), "osu!")) {
		if dir != "" && isStable(dir) {
			return dir, nil
		}
	}
	return "", nil
}

// exeDir gets the game folder from a command like "C:\osu!\osu!.exe" "%1".
func exeDir(command string) string {
	p := strings.SplitN(command, `"`, 3)
	if len(p) < 3 {
		return ""
	}
	return p[1][:max(0, strings.LastIndex(p[1], `\`))]
}

// songsDir is the maps folder. It may have been moved: the path is then in osu!.<user name>.cfg.
func songsDir(stable string) string {
	songs := "Songs"
	files, _ := os.ReadDir(stable)
	mine := "osu!." + os.Getenv("USERNAME") + ".cfg"
	for _, f := range files {
		n := f.Name()
		own := strings.EqualFold(n, mine)
		if !own && !(songs == "Songs" && strings.HasPrefix(n, "osu!.") && strings.HasSuffix(n, ".cfg")) {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(stable, n))
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == "BeatmapDirectory" && strings.TrimSpace(v) != "" {
				songs = strings.TrimSpace(v)
			}
		}
		if own {
			break
		}
	}
	if filepath.IsAbs(songs) {
		return songs
	}
	return filepath.Join(stable, songs)
}

// songDir is what a maps folder held at the last pass. A folder's time changes when files appear
// in it, so an unchanged one need not be read again.
type songDir struct {
	mtime int64
	subs  []string
}

// scanSongs walks the stable maps folder and passes every .osu from changed folders to visit.
// shortcut: a file edited without changing its folder (the map editor) is only noticed after a restart.
func (s *Scanner) scanSongs(ctx context.Context, dir string, visit func(path, name string, mtime int64) bool) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	st, err := os.Stat(dir)
	if err != nil {
		return nil // the folder has just been deleted
	}
	d, seen := s.songDirs[dir]
	if !seen || d.mtime != st.ModTime().UnixNano() {
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		d = songDir{mtime: st.ModTime().UnixNano()}
		for _, f := range files {
			p := filepath.Join(dir, f.Name())
			if f.IsDir() {
				d.subs = append(d.subs, p)
				continue
			}
			if !strings.HasSuffix(f.Name(), ".osu") {
				continue
			}
			fi, err := f.Info()
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(s.songs, p)
			if err != nil {
				return err
			}
			if !visit(p, filepath.ToSlash(rel), fi.ModTime().UnixNano()) {
				d.mtime = 0 // a file is not fully read yet: come back here again
			}
		}
		s.songDirs[dir] = d
	}
	for _, sub := range d.subs {
		if err := s.scanSongs(ctx, sub, visit); err != nil {
			return err
		}
	}
	return nil
}
