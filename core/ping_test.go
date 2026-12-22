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

func TestToolProbeURLs(t *testing.T) {
	cases := []struct {
		name    string
		tool    string
		path    string
		status  int
		mirror  func(string) string
		body    string
		wantErr bool
	}{
		{name: "pypi", tool: "pypi", path: "/pip/", status: 200},
		{name: "uv", tool: "uv", path: "/pip/", status: 200},
		{name: "npm", tool: "npm", path: "/is-number", status: 200},
		{name: "npx", tool: "npx", path: "/is-number", status: 200},
		{name: "bun", tool: "bun", path: "/is-number", status: 200},
		{name: "composer", tool: "composer", path: "/packages.json", status: 200},
		{name: "conda", tool: "conda", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200,
			mirror: func(u string) string { return u + "/anaconda/pkgs/main" }, body: `{"packages":{}}`},
		{name: "mamba", tool: "mamba", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200,
			mirror: func(u string) string { return u + "/anaconda/pkgs/main" }, body: `{"packages":{}}`},
		{name: "micromamba", tool: "micromamba", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200,
			mirror: func(u string) string { return u + "/anaconda/pkgs/main" }, body: `{"packages":{}}`},
		{name: "conda-html", tool: "conda", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200,
			mirror: func(u string) string { return u + "/anaconda/pkgs/main" }, body: `<html>not repodata</html>`, wantErr: true},
		{name: "mamba-html", tool: "mamba", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200,
			mirror: func(u string) string { return u + "/anaconda/pkgs/main" }, body: `<html>not repodata</html>`, wantErr: true},
		{name: "micromamba-html", tool: "micromamba", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200,
			mirror: func(u string) string { return u + "/anaconda/pkgs/main" }, body: `<html>not repodata</html>`, wantErr: true},
		{name: "cargo-json-dl", tool: "cargo", path: "/config.json", status: 200,
			mirror: func(u string) string { return "sparse+" + u }, body: `{"dl":"https://example"}`},
		{name: "cargo-html", tool: "cargo", path: "/config.json", status: 200,
			mirror: func(u string) string { return u }, body: `<html>not json</html>`, wantErr: true},
		{name: "cargo-json-no-dl", tool: "cargo", path: "/config.json", status: 200,
			mirror: func(u string) string { return u }, body: `{"api":"https://example"}`, wantErr: true},
		{name: "go-comma", tool: "go", path: "/golang.org/x/text/@v/list", status: 200,
			mirror: func(u string) string { return u + ",direct" }},
		{name: "go-pipe", tool: "go", path: "/golang.org/x/text/@v/list", status: 200,
			mirror: func(u string) string { return u + "|direct" }},
		{name: "docker-401", tool: "docker", path: "/v2/", status: 401},
		{name: "docker-200", tool: "docker", path: "/v2/", status: 200},
		{name: "docker-503", tool: "docker", path: "/v2/", status: 503, wantErr: true},
		{name: "pypi-404", tool: "pypi", path: "/pip/", status: 404, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(chan string, 4)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case seen <- r.URL.Path:
				default:
				}
				w.WriteHeader(tc.status)
				if tc.body != "" {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer srv.Close()
			mirrorURL := srv.URL
			if tc.mirror != nil {
				mirrorURL = tc.mirror(srv.URL)
			}
			_, err := probePinger(tc.tool)(Mirror{URL: mirrorURL})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			select {
			case got := <-seen:
				if got != tc.path {
					t.Fatalf("requested path = %q, want %q", got, tc.path)
				}
			default:
				t.Fatal("probe sent no request")
			}
		})
	}
}

// TestPingViaProxyUsesProbeURL: a proxied ping must request the same probe
// path and use the same health rule as the direct tool ping.
func TestPingViaProxyUsesProbeURL(t *testing.T) {
	for _, tc := range []struct {
		tool    string
		mirror  string
		path    string
		status  int
		body    string
		wantErr bool
	}{
		{tool: "npm", path: "/is-number", status: 200},
		{tool: "docker", path: "/v2/", status: 401},
		{tool: "cargo", path: "/config.json", status: 200, body: `{"dl":"https://example"}`},
		{tool: "cargo", path: "/config.json", status: 200, body: `<html>not json</html>`, wantErr: true},
		{tool: "conda", mirror: "http://mirror.example/anaconda/pkgs/main", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200, body: `{"packages":{}}`},
		{tool: "conda", mirror: "http://mirror.example/anaconda/pkgs/main", path: "/anaconda/pkgs/main/noarch/repodata.json", status: 200, body: `<html>not repodata</html>`, wantErr: true},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			seen := make(chan string, 4)
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case seen <- r.URL.Path:
				default:
				}
				w.WriteHeader(tc.status)
				if tc.body != "" {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer proxy.Close()
			mirrorURL := tc.mirror
			if mirrorURL == "" {
				mirrorURL = "http://mirror.example"
			}
			_, err := PingViaProxyFor(tc.tool, proxy.URL, mirrorURL)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ping via proxy err = %v, wantErr %v", err, tc.wantErr)
			}
			select {
			case got := <-seen:
				if got != tc.path {
					t.Fatalf("proxy requested %q, want %q", got, tc.path)
				}
			default:
				t.Fatal("proxy received no request")
			}
		})
	}
}
