package main

import (
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// pageURL is the address for a browser on this computer: ":50500" and "0.0.0.0:50500" listen everywhere but cannot be opened.
func pageURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run()
	case "darwin":
		return exec.Command("open", url).Run()
	}
	return exec.Command("xdg-open", url).Run()
}

// running is whether the address is taken by another maniawatch and not by some other program.
func running(url string) bool {
	c := http.Client{Timeout: 5 * time.Second}
	r, err := c.Get(url + "/patterns")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	return r.StatusCode == http.StatusOK && strings.Contains(string(b), "maniawatch")
}
