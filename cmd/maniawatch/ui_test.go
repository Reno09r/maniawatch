package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPageURL(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:50500": "http://127.0.0.1:50500",
		":50500":          "http://127.0.0.1:50500",
		"0.0.0.0:80":      "http://127.0.0.1:80",
		"[::]:50500":      "http://127.0.0.1:50500",
		"localhost:1":     "http://localhost:1",
	} {
		if got := pageURL(addr); got != want {
			t.Errorf("%s: %s, want %s", addr, got, want)
		}
	}
}

func TestRunning(t *testing.T) {
	for body, want := range map[string]bool{"<title>Patterns — maniawatch</title>": true, "another program": false} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }))
		if got := running(s.URL); got != want {
			t.Errorf("%q: %v", body, got)
		}
		s.Close()
		if running(s.URL) {
			t.Error("a closed port is taken for a running program")
		}
	}
}
