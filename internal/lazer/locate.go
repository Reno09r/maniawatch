// Package lazer finds the osu!lazer and osu!stable data and analyses new replays and maps.
package lazer

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Reno09r/maniawatch/internal/lang"
)

// DefaultDir is the standard lazer folder for this system.
func DefaultDir() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "osu")
	case "windows":
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, "osu")
		}
		return filepath.Join(home, "AppData", "Roaming", "osu")
	default:
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return filepath.Join(x, "osu")
		}
		return filepath.Join(home, ".local", "share", "osu")
	}
}

// ReadStorageIni returns FullPath from storage.ini if lazer was moved elsewhere.
func ReadStorageIni(dir string) string {
	return iniValue(filepath.Join(dir, "storage.ini"), "FullPath")
}

// iniValue is a setting from a lazer .ini file, empty if it is not there.
func iniValue(path, key string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(l, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Location is where to look for the data and how that is known.
type Location struct {
	Dir    string    // the folder that holds files/
	Source lang.Text // how it was found, for the page
}

func inIni(dir string) lang.Text {
	return lang.Text{EN: "storage.ini in " + dir, RU: "storage.ini в " + dir}
}

// Resolve finds the data folder. explicit is the path from the flag or OSU_DATA; it may point
// either to the data folder itself or to the standard folder with storage.ini.
func Resolve(explicit string) Location {
	if explicit != "" {
		if fp := ReadStorageIni(explicit); fp != "" && !exists(filepath.Join(explicit, "files")) {
			return Location{fp, inIni(explicit)}
		}
		return Location{explicit, lang.Text{EN: "set by hand", RU: "указана вручную"}}
	}
	def := DefaultDir()
	if fp := ReadStorageIni(def); fp != "" {
		return Location{fp, inIni(def)}
	}
	return Location{def, lang.Text{EN: "the standard lazer folder", RU: "стандартная папка lazer"}}
}

// Check makes sure the files/ folder is in place.
func (l Location) Check() error {
	fd := filepath.Join(l.Dir, "files")
	if exists(fd) {
		return nil
	}
	if !exists(l.Dir) {
		return lang.Text{EN: fmt.Sprintf("the lazer data folder %q is not available. If it is on an external drive, connect the drive and the program will pick it up by itself", l.Dir),
			RU: fmt.Sprintf("папка с данными lazer %q недоступна. Если она на внешнем диске, подключи его; программа подхватит его сама", l.Dir)}
	}
	return lang.Text{EN: fmt.Sprintf("there is no files folder in %q. Check the path to the lazer data (the -data flag or OSU_DATA)", l.Dir),
		RU: fmt.Sprintf("в %q нет папки files. Проверь путь к данным lazer (флаг -data или OSU_DATA)", l.Dir)}
}

func (l Location) FilesDir() string { return filepath.Join(l.Dir, "files") }

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
