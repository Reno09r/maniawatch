// Package store keeps the index of osu! files and the score analyses in SQLite.
package store

import (
	"bytes"
	"database/sql"
	"encoding/gob"
	"encoding/json"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/prism"
)

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS files (
  name TEXT PRIMARY KEY,   -- hash in lazer, path inside Songs or replay name in stable
  kind TEXT NOT NULL,      -- osu, osr, other, bad
  md5  TEXT,
  mode INTEGER
);
CREATE INDEX IF NOT EXISTS files_md5 ON files(md5);
CREATE TABLE IF NOT EXISTS scores (
  id TEXT PRIMARY KEY,     -- replay file name, as in files
  player TEXT, played_at INTEGER, beatmap_md5 TEXT, mods INTEGER, score INTEGER, combo INTEGER,
  score_url TEXT, status TEXT, err TEXT,
  title TEXT, artist TEXT, version TEXT, keys INTEGER, od REAL, notes INTEGER,
  acc REAL, miss INTEGER, mean REAL, ur REAL, max300 REAL, duration REAL,
  analysis_version INTEGER, result BLOB
);
CREATE INDEX IF NOT EXISTS scores_played ON scores(played_at);
CREATE TABLE IF NOT EXISTS maps (
  name TEXT PRIMARY KEY,   -- mania map file name, as in files
  md5 TEXT, title TEXT, artist TEXT, version TEXT, keys INTEGER, od REAL, notes INTEGER,
  analysis_version INTEGER, profile BLOB
);
CREATE INDEX IF NOT EXISTS maps_md5 ON maps(md5);
CREATE TABLE IF NOT EXISTS offsets (
  at INTEGER,              -- when the audio offset of lazer became this, 0 for the first one seen
  ms REAL
);
`

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	for _, c := range []struct{ table, col, typ string }{ // columns that old databases do not have
		{"scores", "stars", "REAL"}, {"scores", "pp", "REAL"}, {"maps", "ranked", "INTEGER"},
		{"files", "mtime", "INTEGER NOT NULL DEFAULT 0"}, {"scores", "modtext", "TEXT"}, {"scores", "nopp", "INTEGER"}, {"scores", "course", "REAL"}, {"scores", "prism", "TEXT"}, // mods is the bits from old versions, no longer written
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, c.table, c.col).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			if _, err := db.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.col + ` ` + c.typ); err != nil {
				return nil, err
			}
		}
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// KnownFiles is the files already seen and their modification times.
func (s *Store) KnownFiles() (map[string]int64, error) {
	rows, err := s.db.Query(`SELECT name, mtime FROM files WHERE kind != 'retry'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var n string
		var t int64
		if err := rows.Scan(&n, &t); err != nil {
			return nil, err
		}
		m[n] = t
	}
	return m, rows.Err()
}

func (s *Store) PutFile(name, kind, md5 string, mode int, mtime int64) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO files(name,kind,md5,mode,mtime) VALUES(?,?,?,?,?)`, name, kind, md5, mode, mtime)
	return err
}

// HaveCopy is whether this is a new file with a score already known.
func (s *Store) HaveCopy(sc Score) (dup bool, err error) {
	err = s.db.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM scores WHERE id=?) AND EXISTS(SELECT 1 FROM scores WHERE player=? AND played_at=? AND beatmap_md5=? AND score=?)`,
		sc.ID, sc.Player, sc.Played.UnixMilli(), sc.BeatmapMD5, sc.ScoreValue).Scan(&dup)
	return dup, err
}

// Offset is the last change of the audio offset of lazer. At is zero if it has not been changed since the program first saw it.
type Offset struct {
	Was, Now float64
	At       time.Time
}

func (s *Store) Offset() (o Offset, err error) {
	rows, err := s.db.Query(`SELECT at, ms FROM offsets ORDER BY rowid DESC LIMIT 2`)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	var at int64
	if rows.Next() {
		if err := rows.Scan(&at, &o.Now); err != nil {
			return o, err
		}
	}
	if at > 0 && rows.Next() {
		o.At = time.UnixMilli(at)
		return o, rows.Scan(&at, &o.Was)
	}
	return o, rows.Err()
}

// PutOffset remembers the offset if it is not the one already known.
func (s *Store) PutOffset(ms float64, at time.Time) error {
	_, err := s.db.Exec(`INSERT INTO offsets(at,ms) SELECT CASE WHEN EXISTS(SELECT 1 FROM offsets) THEN ? ELSE 0 END, ?
	  WHERE ? IS NOT (SELECT ms FROM offsets ORDER BY rowid DESC LIMIT 1)`, at.UnixMilli(), ms, ms)
	return err
}

// MapByMD5 is the name of a map file by its MD5.
func (s *Store) MapByMD5(md5 string) (string, bool, error) {
	var n string
	err := s.db.QueryRow(`SELECT name FROM files WHERE kind='osu' AND md5=? LIMIT 1`, md5).Scan(&n)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return n, err == nil, err
}

// Score is a row of the score list.
type Score struct {
	ID, Player, BeatmapMD5, ScoreURL, Status, Err string
	Played                                        time.Time
	Mods                                          string // how to show them, with settings
	NoPP                                          bool   // with these mods PP does not count towards the profile
	ScoreValue, Combo                             int
	Title, Artist, Version                        string
	Keys, Notes, Miss                             int
	OD, Acc, Mean, UR, Max300, Duration           float64
	Stars, PP                                     float64
	Course                                        float64       // accuracy by dan course rules
	Prism                                         *prism.Rating // nil if Prism does not rate the play
	Ranked                                        Ranked
	AnalysisVersion                               int
}

func nf(x float64) any {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return x
}

func (s *Store) PutScore(sc Score, res *analysis.Result) error {
	var blob []byte
	if res != nil {
		var b bytes.Buffer
		if err := gob.NewEncoder(&b).Encode(res); err != nil {
			return err
		}
		blob = b.Bytes()
	}
	var pr any
	if sc.Prism != nil {
		b, err := json.Marshal(sc.Prism)
		if err != nil {
			return err
		}
		pr = string(b)
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO scores(id,player,played_at,beatmap_md5,modtext,nopp,score,combo,score_url,status,err,
	  title,artist,version,keys,od,notes,acc,miss,mean,ur,max300,duration,stars,pp,course,prism,analysis_version,result)
	  VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sc.ID, sc.Player, sc.Played.UnixMilli(), sc.BeatmapMD5, sc.Mods, sc.NoPP, sc.ScoreValue, sc.Combo, sc.ScoreURL, sc.Status, sc.Err,
		sc.Title, sc.Artist, sc.Version, sc.Keys, nf(sc.OD), sc.Notes, nf(sc.Acc), sc.Miss, nf(sc.Mean), nf(sc.UR), nf(sc.Max300), nf(sc.Duration), nf(sc.Stars), nf(sc.PP), nf(sc.Course), pr,
		sc.AnalysisVersion, blob)
	return err
}

const cols = `id,player,played_at,beatmap_md5,modtext,nopp,score,combo,score_url,status,err,title,artist,version,keys,od,notes,acc,miss,mean,ur,max300,duration,stars,pp,course,prism,
  (SELECT ranked FROM maps WHERE md5=beatmap_md5 LIMIT 1),analysis_version`

func scan(r interface{ Scan(...any) error }) (Score, error) {
	var sc Score
	var played int64
	var od, acc, mean, ur, m3, dur, stars, pp, course sql.NullFloat64
	var ranked, nopp sql.NullBool
	var mods, url, e, title, artist, ver, pr sql.NullString
	err := r.Scan(&sc.ID, &sc.Player, &played, &sc.BeatmapMD5, &mods, &nopp, &sc.ScoreValue, &sc.Combo, &url, &sc.Status, &e,
		&title, &artist, &ver, &sc.Keys, &od, &sc.Notes, &acc, &sc.Miss, &mean, &ur, &m3, &dur, &stars, &pp, &course, &pr, &ranked, &sc.AnalysisVersion)
	sc.Played = time.UnixMilli(played)
	g := func(n sql.NullFloat64) float64 {
		if n.Valid {
			return n.Float64
		}
		return math.NaN()
	}
	sc.OD, sc.Acc, sc.Mean, sc.UR, sc.Max300, sc.Duration = g(od), g(acc), g(mean), g(ur), g(m3), g(dur)
	sc.Stars, sc.PP, sc.Course, sc.Ranked = g(stars), g(pp), g(course), rankedOf(ranked)
	sc.Mods, sc.NoPP = mods.String, nopp.Bool
	sc.ScoreURL, sc.Err, sc.Title, sc.Artist, sc.Version = url.String, e.String, title.String, artist.String, ver.String
	if err == nil && pr.Valid {
		err = json.Unmarshal([]byte(pr.String), &sc.Prism)
	}
	return sc, err
}

// Scores is the scores of a player (of everyone if player is empty), newest first.
func (s *Store) Scores(player string, limit int) ([]Score, error) {
	q := `SELECT ` + cols + ` FROM scores WHERE (?='' OR player=?) ORDER BY played_at DESC LIMIT ?`
	rows, err := s.db.Query(q, player, player, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Score
	for rows.Next() {
		sc, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// ScoresNeeding is scores without a map or with an outdated analysis.
func (s *Store) ScoresNeeding(version int) ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM scores WHERE (status='no_map' AND beatmap_md5 IN (SELECT md5 FROM files WHERE kind='osu')) OR (status='ok' AND analysis_version<?)`, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) Score(id string) (Score, *analysis.Result, error) {
	sc, err := scan(s.db.QueryRow(`SELECT `+cols+` FROM scores WHERE id=?`, id))
	if err != nil {
		return sc, nil, err
	}
	var blob []byte
	if err := s.db.QueryRow(`SELECT result FROM scores WHERE id=?`, id).Scan(&blob); err != nil || len(blob) == 0 {
		return sc, nil, err
	}
	var res analysis.Result
	if err := gob.NewDecoder(bytes.NewReader(blob)).Decode(&res); err != nil {
		return sc, nil, err
	}
	return sc, &res, nil
}

// Players is the players by number of scores, most first.
func (s *Store) Players() ([]string, error) {
	rows, err := s.db.Query(`SELECT player FROM scores GROUP BY player ORDER BY COUNT(*) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Results is the analyses of the player's last limit scores, newest first. keys=0 means any.
func (s *Store) Results(player string, keys, limit int) ([]*analysis.Result, error) {
	rows, err := s.db.Query(`SELECT result FROM scores WHERE (?='' OR player=?) AND (?=0 OR keys=?) AND status='ok' AND result IS NOT NULL
	  ORDER BY played_at DESC LIMIT ?`, player, player, keys, keys, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*analysis.Result
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return nil, err
		}
		res := &analysis.Result{}
		if err := gob.NewDecoder(bytes.NewReader(blob)).Decode(res); err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, rows.Err()
}

// Map is a mania map from the game's library.
type Map struct {
	Name, MD5, Title, Artist, Version string
	Keys, Notes                       int
	OD                                float64
	Ranked                            Ranked
	Profile                           analysis.MapProfile
}

// MapsNeeding is mania map files without a profile or with one of an old version.
func (s *Store) MapsNeeding(version int) ([]string, error) {
	rows, err := s.db.Query(`SELECT f.name FROM files f LEFT JOIN maps m ON m.name=f.name
	  WHERE f.kind='osu' AND f.mode=3 AND (m.name IS NULL OR m.md5<>f.md5 OR m.analysis_version<?)`, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Ranked is whether the map is in the ranked list that lazer keeps (online.db).
type Ranked int

const (
	RankedUnknown Ranked = iota
	RankedNo
	RankedYes
)

func rankedOf(b sql.NullBool) Ranked {
	switch {
	case !b.Valid:
		return RankedUnknown
	case b.Bool:
		return RankedYes
	}
	return RankedNo
}

// RefreshRanked checks the maps against the list in online.db. The lazer file is opened read-only
// and without locks (immutable), nothing is created next to it.
func (s *Store) RefreshRanked(path string) error {
	if _, err := s.db.Exec(`ATTACH ? AS online`, readOnlyURI(filepath.ToSlash(path))); err != nil {
		return err
	}
	defer s.db.Exec(`DETACH online`)
	_, err := s.db.Exec(`UPDATE maps SET ranked=EXISTS(SELECT 1 FROM online.osu_beatmaps WHERE checksum=maps.md5 AND approved>0)`)
	return err
}

// readOnlyURI is a file address for SQLite. A Windows path starts with a drive letter and needs a slash before it.
func readOnlyURI(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}).String()
}

func (s *Store) PutMap(m Map, version int) error {
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(m.Profile); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO maps(name,md5,title,artist,version,keys,od,notes,analysis_version,profile) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		m.Name, m.MD5, m.Title, m.Artist, m.Version, m.Keys, m.OD, m.Notes, version, b.Bytes())
	return err
}

// Maps is the library maps with this number of keys. A map found in both lazer and stable appears once.
func (s *Store) Maps(keys int) ([]Map, error) {
	rows, err := s.db.Query(`SELECT name,md5,title,artist,version,keys,od,notes,MAX(ranked),profile FROM maps WHERE keys=? GROUP BY md5`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Map
	for rows.Next() {
		var m Map
		var blob []byte
		var ranked sql.NullBool
		if err := rows.Scan(&m.Name, &m.MD5, &m.Title, &m.Artist, &m.Version, &m.Keys, &m.OD, &m.Notes, &ranked, &blob); err != nil {
			return nil, err
		}
		m.Ranked = rankedOf(ranked)
		if err := gob.NewDecoder(bytes.NewReader(blob)).Decode(&m.Profile); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Counts() (files, maps, scores int) {
	s.db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&files)
	s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE kind='osu'`).Scan(&maps)
	s.db.QueryRow(`SELECT COUNT(*) FROM scores`).Scan(&scores)
	return
}
