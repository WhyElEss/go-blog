package main

import (
	"net/http/httptest"
	"testing"
)

// The standby's own hostname (any host but BASE_URL's) is not indexed;
// BASE_URL's host is.
func TestOtherHostsNotIndexed(t *testing.T) {
	h := testApp(t).routes()
	for host, want := range map[string]string{
		"blog.example.com":     "",
		"BLOG.example.com":     "",
		"blog-nas.example.com": "noindex",
		"192.168.2.200:2368":   "noindex",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := w.Header().Get("X-Robots-Tag"); got != want {
			t.Errorf("host %s: X-Robots-Tag %q, want %q", host, got, want)
		}
	}
}

// Without BASE_URL there is no other host to tell apart.
func TestNoBaseURLIndexed(t *testing.T) {
	a := testApp(t)
	a.cfg.BaseURL = ""
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if got := w.Header().Get("X-Robots-Tag"); got != "" {
		t.Errorf("X-Robots-Tag %q without BASE_URL", got)
	}
}
