package main

import (
	"context"
	_ "embed"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"

	"github.com/Reno09r/maniawatch/internal/lang"
)

//go:embed tray.ico
var trayIcon []byte

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// detach closes the console window that Windows opened only for this program (a double click) and returns the log file
// used instead. Started from a terminal, the program shares its console with the shell and stays in it: nil.
func detach(logPath string) (*os.File, error) {
	var pids [2]uint32
	if n, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids))); n > 1 {
		return nil, nil
	}
	mode := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 1<<20 {
		mode |= os.O_TRUNC
	}
	f, err := os.OpenFile(logPath, mode, 0o644)
	if err != nil {
		return nil, err
	}
	kernel32.NewProc("FreeConsole").Call()
	os.Stdout, os.Stderr = f, f
	log.SetOutput(f) // the tray library writes here
	debug.SetCrashOutput(f, debug.CrashOptions{})
	return f, nil
}

func alert(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	title, _ := windows.UTF16PtrFromString("maniawatch")
	windows.MessageBox(0, t, title, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}

// tray keeps the icon next to the clock until ctx ends; Quit there calls stop.
func tray(ctx context.Context, stop func(), l lang.Lang, url string) {
	open := func() {
		if err := openBrowser(url); err != nil {
			log.Printf("browser: %v", err)
		}
	}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread() // the window and its message loop must live on one thread
		systray.SetOnTapped(func() { go open() })
		systray.Run(func() {
			systray.SetIcon(trayIcon)
			systray.SetTooltip("maniawatch")
			show, quit := systray.AddMenuItem(l.T("Open", "Открыть"), ""), systray.AddMenuItem(l.T("Quit", "Выйти"), "")
			close(ready)
			go func() {
				for {
					select {
					case <-show.ClickedCh:
						go open()
					case <-quit.ClickedCh:
						stop()
					}
				}
			}()
		}, stop)
	}()
	<-ctx.Done()
	select {
	case <-ready:
		systray.Quit() // otherwise a dead icon stays until the mouse passes over it
	default:
	}
}
