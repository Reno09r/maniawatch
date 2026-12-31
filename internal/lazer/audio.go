package lazer

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Reno09r/maniawatch/internal/beatmap"
)

// AudioTypes is the song formats the game knows. Nothing else is ever given to the browser.
var AudioTypes = map[string]string{".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav"}

// songs is the files of the lazer map sets as they were at the last look into client.realm.
type songs struct {
	sync.Mutex
	path  string
	mtime time.Time
	sets  map[string]map[string]string // hash of an .osu → the files of its set
}

func (c *songs) of(dir, osu string) (map[string]string, error) {
	c.Lock()
	defer c.Unlock()
	path := filepath.Join(dir, "client.realm")
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if c.path != path || !c.mtime.Equal(st.ModTime()) {
		sets, err := mapSets(path)
		if err != nil {
			return nil, err
		}
		c.path, c.mtime, c.sets = path, st.ModTime(), map[string]map[string]string{}
		for _, m := range sets {
			for name, hash := range m {
				if strings.HasSuffix(name, ".osu") {
					c.sets[hash] = m
				}
			}
		}
	}
	return c.sets[osu], nil
}

// hashPath is where lazer keeps a file.
func hashPath(files, hash string) string {
	return filepath.Join(files, hash[:1], hash[:2], hash)
}

// Audio finds the song of a map: its file and type. An empty path means that the map has none.
func (s *Scanner) Audio(beatmapMD5 string) (path, typ string, err error) {
	name, ok, err := s.Store.MapByMD5(beatmapMD5)
	if err != nil || !ok || len(name) < 2 {
		return "", "", err
	}
	st := s.Status()
	inStable := strings.HasSuffix(name, ".osu")
	osu := hashPath(st.Loc.FilesDir(), name)
	if inStable {
		osu = filepath.Join(songsDir(st.Stable), filepath.FromSlash(name))
	}
	b, err := os.ReadFile(osu)
	if err != nil {
		return "", "", err
	}
	audio := strings.ReplaceAll(beatmap.Parse(string(b)).Audio, `\`, "/")
	typ, ok = AudioTypes[strings.ToLower(filepath.Ext(audio))]
	if !ok || !filepath.IsLocal(filepath.FromSlash(audio)) { // the name comes from the map, it must not lead out of its folder
		return "", "", nil
	}
	if inStable {
		return filepath.Join(filepath.Dir(osu), filepath.FromSlash(audio)), typ, nil
	}
	files, err := s.audio.of(st.Loc.Dir, name)
	if hash := files[strings.ToLower(audio)]; hash != "" {
		return hashPath(st.Loc.FilesDir(), hash), typ, nil
	}
	return "", "", err
}
