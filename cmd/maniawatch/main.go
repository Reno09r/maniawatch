// maniawatch watches the osu!lazer and osu!stable files and analyses new osu!mania scores by itself.
//
//	maniawatch                         — watch the folders and serve the page at http://127.0.0.1:50500, opened in the browser
//	maniawatch scan                    — one pass over the folders, then exit
//	maniawatch analyze replay.osr map.osu — analyse one pair of files and print the result
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Reno09r/maniawatch/internal/analysis"
	"github.com/Reno09r/maniawatch/internal/beatmap"
	"github.com/Reno09r/maniawatch/internal/lang"
	"github.com/Reno09r/maniawatch/internal/lazer"
	"github.com/Reno09r/maniawatch/internal/osr"
	"github.com/Reno09r/maniawatch/internal/store"
	"github.com/Reno09r/maniawatch/internal/web"
)

// version is the number of the next release; the release build stops if the tag says another one.
const version = "0.0.2"

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func defaultDB() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "maniawatch.db"
	}
	return filepath.Join(dir, "osu-mania-analyzer", "maniawatch.db")
}

func main() {
	fs := flag.NewFlagSet("maniawatch", flag.ExitOnError)
	data := fs.String("data", os.Getenv("OSU_DATA"), "lazer data folder (the one with files/); by default taken from storage.ini in the standard folder")
	stable := fs.String("stable", os.Getenv("OSU_STABLE"), "osu!stable folder (the one with Songs and Data); found by itself on Windows")
	dbPath := fs.String("db", env("MANIAWATCH_DB", defaultDB()), "SQLite database file")
	addr := fs.String("addr", env("MANIAWATCH_ADDR", "127.0.0.1:50500"), "page address")
	every := fs.Duration("interval", 30*time.Second, "how often to check the folders")
	player := fs.String("player", os.Getenv("OSU_PLAYER"), "player shown first on the page (otherwise the one with the most scores)")
	ru := fs.String("lang", env("MANIAWATCH_LANG", "en"), "en or ru: language of analyze, and of the page until it is switched there")
	showVersion := fs.Bool("version", false, "print the version and exit")
	noBrowser := fs.Bool("no-browser", false, "do not open the page in the browser at start")

	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && (args[0] == "serve" || args[0] == "scan" || args[0] == "analyze") {
		cmd, args = args[0], args[1:]
	}
	fs.Parse(args)
	if *showVersion {
		fmt.Println("maniawatch " + version)
		return
	}
	logger := log.New(os.Stderr, "", log.LstdFlags)

	if cmd == "analyze" {
		if fs.NArg() != 2 {
			fmt.Fprintln(os.Stderr, "usage: maniawatch analyze replay.osr map.osu")
			os.Exit(2)
		}
		if err := analyzePair(lang.Parse(*ru), fs.Arg(0), fs.Arg(1)); err != nil {
			logger.Fatal(err)
		}
		return
	}

	fail := func(err error) { logger.Fatal(err) }
	if err := os.MkdirAll(filepath.Dir(*dbPath), 0o755); err != nil {
		fail(err)
	}
	if cmd == "serve" {
		logPath := filepath.Join(filepath.Dir(*dbPath), "maniawatch.log")
		f, err := detach(logPath)
		if err != nil {
			logger.Printf("log file, staying in the console: %v", err)
		}
		if f != nil {
			logger.SetOutput(f)
			fail = func(err error) { // nobody sees the log without a console
				logger.Print(err)
				alert(fmt.Sprintf("%v\n\n%s", err, logPath))
				os.Exit(1)
			}
		}
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		fail(fmt.Errorf("database %s: %w", *dbPath, err))
	}
	defer st.Close()
	sc := &lazer.Scanner{Explicit: *data, Stable: *stable, Store: st, Log: logger}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Printf("maniawatch %s", version)
	loc := lazer.Resolve(*data)
	dir, _ := lazer.FindStable(*stable)
	if dir != "" {
		logger.Printf("osu!stable data: %s", dir)
	}
	if dir == "" || loc.Check() == nil {
		logger.Printf("lazer data: %s (%s)", loc.Dir, loc.Source.EN)
	}
	logger.Printf("database: %s", *dbPath)

	if cmd == "scan" {
		if err := sc.Scan(ctx); err != nil {
			logger.Fatal(err)
		}
		f, m, n := st.Counts()
		logger.Printf("done: %d files, %d maps, %d scores", f, m, n)
		return
	}

	browse := func(url string) {
		if *noBrowser {
			return
		}
		if err := openBrowser(url); err != nil {
			logger.Printf("browser: %v", err)
		}
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		if url := pageURL(*addr); running(url) {
			logger.Printf("already running: %s", url)
			browse(url)
			return
		}
		fail(err)
	}
	url := pageURL(ln.Addr().String())
	logger.Printf("page: %s", url)

	l := lang.Parse(*ru)
	trigger := make(chan struct{}, 1)
	go sc.Run(ctx, *every, trigger)
	srv := &http.Server{Handler: (&web.Server{Store: st, Scanner: sc, Trigger: trigger, DefaultPlayer: *player, Lang: l, Version: version, Log: logger}).Handler()}
	served := make(chan error, 1)
	go func() {
		served <- srv.Serve(ln)
		stop()
	}()
	go browse(url)
	tray(ctx, stop, l, url)

	c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(c)
	if err := <-served; err != http.ErrServerClosed {
		fail(err)
	}
}

func analyzePair(l lang.Lang, osrPath, osuPath string) error {
	b, err := os.ReadFile(osrPath)
	if err != nil {
		return err
	}
	rp, err := osr.Parse(b)
	if err != nil {
		return err
	}
	mb, err := os.ReadFile(osuPath)
	if err != nil {
		return err
	}
	m := beatmap.Parse(string(mb))
	if m.Mode != 3 {
		return fmt.Errorf("this is not an osu!mania map")
	}
	r := analysis.Analyze(m, rp)
	fmt.Printf("%s — %s [%s], %dK\n", m.Artist, m.Title, m.Version, m.Keys)
	fmt.Println(l.T("Recount: MAX %d / 300 %d / 200 %d / 100 %d / 50 %d / miss %d (in game %v)", "Пересчёт: MAX %d / 300 %d / 200 %d / 100 %d / 50 %d / miss %d (в игре %v)",
		r.SimCounts[0], r.SimCounts[1], r.SimCounts[2], r.SimCounts[3], r.SimCounts[4], r.SimCounts[5], r.ReplayCounts))
	fmt.Println(l.T("Accuracy %s%%, average error %+.1f ms, UR %.0f\n", "Точность %s%%, средняя ошибка %+.1f мс, UR %.0f\n", l.Num(r.All.Acc), r.All.Mean, r.All.UR))
	for _, s := range r.Summary(l) {
		fmt.Println("• " + s)
	}
	return nil
}
