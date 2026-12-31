package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/Reno09r/maniawatch/internal/analysis"
)

func exec(t *testing.T, path string, q ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, x := range q {
		if _, err := db.Exec(x); err != nil {
			t.Fatal(err)
		}
	}
}

// A database of the previous version gets the new columns and loses no scores; ranked is read from a copy of the lazer list.
func TestMigrationAndRanked(t *testing.T) {
	dir, lazer := t.TempDir(), t.TempDir()
	path, online := filepath.Join(dir, "db.sqlite"), filepath.Join(lazer, "online.db")
	exec(t, path, schema, `INSERT INTO scores(id,player,status,beatmap_md5,mods,score,combo,analysis_version) VALUES('a','p','ok','m1',0,1,1,3)`)
	exec(t, online, `CREATE TABLE osu_beatmaps(checksum TEXT, approved INTEGER)`, `INSERT INTO osu_beatmaps VALUES('m1',1),('m2',0)`)

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if ids, err := st.ScoresNeeding(4); err != nil || len(ids) != 1 {
		t.Fatalf("the old score will not be recounted: %v %v", ids, err)
	}
	for _, md5 := range []string{"m1", "m2"} {
		if err := st.PutMap(Map{Name: md5, MD5: md5, Keys: 7, Profile: analysis.MapProfile{}}, 4); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...Ranked) {
		t.Helper()
		ms, err := st.Maps(7)
		if err != nil || len(ms) != 2 || ms[0].Ranked != want[0] || ms[1].Ranked != want[1] {
			t.Fatalf("ranked %+v %v, want %v", ms, err, want)
		}
	}
	check(RankedUnknown, RankedUnknown)
	if err := st.RefreshRanked(online); err != nil {
		t.Fatal(err)
	}
	check(RankedYes, RankedNo)
	if fs, _ := os.ReadDir(lazer); len(fs) != 1 {
		t.Fatalf("files appeared next to online.db: %v", fs)
	}
}

// A Windows path to online.db must become a correct SQLite address.
func TestReadOnlyURI(t *testing.T) {
	for in, want := range map[string]string{
		"C:/Users/Имя/osu/online.db": "file:///C:/Users/%D0%98%D0%BC%D1%8F/osu/online.db?mode=ro&immutable=1",
		"/Volumes/a b/online.db":     "file:///Volumes/a%20b/online.db?mode=ro&immutable=1",
	} {
		if got := readOnlyURI(in); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}
