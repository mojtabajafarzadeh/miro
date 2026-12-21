package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPingLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer srv.Close()

	d, err := Ping(srv.URL)
	if err != nil {
		t.Fatalf("ping err: %v", err)
	}
	if d <= 0 {
		t.Fatalf("expected positive duration, got %v", d)
	}
}

func TestActiveProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:3128")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("NO_PROXY", "")

	// https target falls back to HTTP_PROXY when HTTPS_PROXY is unset
	if got := ActiveProxy("https://example.com"); got != "http://127.0.0.1:3128" {
		t.Fatalf("expected fallback proxy, got %q", got)
	}

	// HTTPS_PROXY wins when set
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9999")
	if got := ActiveProxy("https://example.com"); got != "http://127.0.0.1:9999" {
		t.Fatalf("expected HTTPS_PROXY to win, got %q", got)
	}
	t.Setenv("HTTPS_PROXY", "")

	// NO_PROXY bypass
	t.Setenv("NO_PROXY", "example.com")
	if got := ActiveProxy("https://example.com"); got != "" {
		t.Fatalf("expected no proxy for NO_PROXY host, got %q", got)
	}
	if got := ActiveProxy("https://other.org"); got == "" {
		t.Fatal("expected proxy for non-NO_PROXY host")
	}
	t.Setenv("NO_PROXY", "")

	// loopback is never proxied
	if got := ActiveProxy("http://127.0.0.1:8080"); got != "" {
		t.Fatalf("expected no proxy for loopback, got %q", got)
	}

	// empty proxies -> direct
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	if got := ActiveProxy("https://example.com"); got != "" {
		t.Fatalf("expected direct with empty proxy, got %q", got)
	}
}

func TestPingBadURL(t *testing.T) {
	if _, err := Ping("://bad"); err == nil {
		t.Fatal("expected error for bad url")
	}
}

var _ = time.Second

func TestPingRejectsHTTPError(t *testing.T) {
	for _, code := range []int{403, 404, 503} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		if _, err := Ping(srv.URL); err == nil {
			srv.Close()
			t.Fatalf("HTTP %d must not count as a working mirror", code)
		}
		srv.Close()
	}
	// HEAD refused but GET fine: still succeeds
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(405)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	if _, err := Ping(srv.URL); err != nil {
		t.Fatalf("GET fallback failed: %v", err)
	}
}
