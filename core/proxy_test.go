package core

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProxySaveLoadDelete(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIRO_CONFIG_DIR", dir)

	if err := SaveProxy(Mirror{Name: "Local", URL: "http://127.0.0.1:2080"}); err != nil {
		t.Fatal(err)
	}
	got := LoadProxies()
	if len(got) != 1 || got[0].Name != "Local" || !got[0].Proxy {
		t.Fatalf("bad proxies: %+v", got)
	}

	// proxies appear in every tool's mirror list (except tools that opt out,
	// like dns), marked Custom+Proxy
	for _, tl := range Tools() {
		if tl.NoProxy {
			for _, mr := range tl.Mirrors {
				if mr.Proxy {
					t.Fatalf("tool %s opts out of proxies but lists one", tl.Name)
				}
			}
			continue
		}
		found := false
		for _, mr := range tl.Mirrors {
			if mr.Proxy && mr.Name == "Local" {
				found = true
				if !mr.Custom {
					t.Fatalf("tool %s: proxy entry not marked Custom", tl.Name)
				}
			}
		}
		if !found {
			t.Fatalf("tool %s: proxy missing from list", tl.Name)
		}
	}

	if err := DeleteCustomMirror("pypi", got[0]); err != nil {
		t.Fatal(err)
	}
	if len(LoadProxies()) != 0 {
		t.Fatalf("proxy not deleted: %+v", LoadProxies())
	}
}

func TestLegacyCustomFormat(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIRO_CONFIG_DIR", dir)
	legacy := `{"pypi":[{"Name":"Old","URL":"https://old.example.com"}]}`
	path := filepath.Join(dir, "custom.json")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	m := LoadCustomMirrors()
	if len(m["pypi"]) != 1 || m["pypi"][0].Name != "Old" {
		t.Fatalf("legacy format not read: %+v", m)
	}
	// saving a proxy migrates the file without losing the legacy mirror
	if err := SaveProxy(Mirror{Name: "P", URL: "http://127.0.0.1:8080"}); err != nil {
		t.Fatal(err)
	}
	m = LoadCustomMirrors()
	if len(m["pypi"]) != 1 {
		t.Fatalf("legacy mirror lost after migration: %+v", m)
	}
	if len(LoadProxies()) != 1 {
		t.Fatalf("proxy not saved after migration: %+v", LoadProxies())
	}
}

func TestCargoProxyMerge(t *testing.T) {
	orig := "[source.crates-io]\nreplace-with = \"mirror\"\n\n[http]\ntimeout = 30\n"
	out := setTomlKeyInSection(orig, "[http]", "proxy", `"http://127.0.0.1:2080"`)
	if !strings.Contains(out, "timeout = 30") {
		t.Fatalf("[http] timeout lost:\n%s", out)
	}
	if !strings.Contains(out, `proxy = "http://127.0.0.1:2080"`) {
		t.Fatalf("proxy key missing:\n%s", out)
	}
	// replacing again keeps a single proxy line
	out2 := setTomlKeyInSection(out, "[http]", "proxy", `"http://127.0.0.1:3128"`)
	if strings.Count(out2, "proxy =") != 1 || !strings.Contains(out2, "3128") {
		t.Fatalf("proxy replace failed:\n%s", out2)
	}
	// removal drops only the key
	out3 := removeTomlKey(out2, "[http]", "proxy")
	if strings.Contains(out3, "proxy =") || !strings.Contains(out3, "timeout = 30") {
		t.Fatalf("proxy remove failed:\n%s", out3)
	}
}

func TestCondaProxyServers(t *testing.T) {
	data := "channels:\n  - https://example.com/main\nproxy_servers:\n  http: http://old:8080\n  ftp: ftp://ftphost:21\n"
	out := setProxyServers(data, "http://127.0.0.1:2080")
	m := readProxyServers(out)
	if m["http"] != "http://127.0.0.1:2080" || m["https"] != "http://127.0.0.1:2080" {
		t.Fatalf("proxy_servers not set: %+v\n%s", m, out)
	}
	if m["ftp"] != "ftp://ftphost:21" {
		t.Fatalf("ftp entry clobbered: %+v", m)
	}

	out2 := removeProxyServers(out)
	m2 := readProxyServers(out2)
	if m2["http"] != "" || m2["ftp"] != "ftp://ftphost:21" {
		t.Fatalf("remove failed: %+v\n%s", m2, out2)
	}

	// block disappears when nothing remains
	out3 := removeProxyServers("proxy_servers:\n  http: http://x:1\n")
	if strings.Contains(out3, "proxy_servers") {
		t.Fatalf("empty block not removed:\n%s", out3)
	}
}

func TestToolsProxyMechanisms(t *testing.T) {
	withProxy := []string{"pypi", "npm", "npx", "cargo", "docker", "uv", "conda", "mamba", "micromamba"}
	// apt exists only in the unix tool list (see baseTools); on Windows it
	// is not compiled in at all, so only require it when present.
	for _, tl := range Tools() {
		if tl.Name == "apt" {
			withProxy = append(withProxy, "apt")
		}
	}
	envOnly := []string{"bun", "composer", "go", "dns"}
	for _, tl := range Tools() {
		has := false
		for _, n := range withProxy {
			if tl.Name == n {
				has = true
			}
		}
		if has && tl.ApplyProxy == nil {
			t.Fatalf("tool %s should have ApplyProxy", tl.Name)
		}
		for _, n := range envOnly {
			if tl.Name == n && tl.ApplyProxy != nil && !tl.NoProxy {
				t.Fatalf("tool %s is env-only, ApplyProxy must be nil", tl.Name)
			}
		}
		if tl.NoProxy {
			for _, mr := range tl.Mirrors {
				if mr.Proxy {
					t.Fatalf("tool %s opts out of proxies but lists one", tl.Name)
				}
			}
		}
		// every file a proxy write touches must be snapshotted
		if tl.ApplyProxy != nil && len(tl.Files) == 0 {
			t.Fatalf("tool %s has proxy support but no Files", tl.Name)
		}
	}
}

func TestPingViaProxy(t *testing.T) {
	// destination server (the "main repository" stand-in)
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer dest.Close()

	// start a real HTTP proxy in front of it: forward absolute-form requests
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "" {
			http.Error(w, "not a proxy request", 400)
			return
		}
		req, _ := http.NewRequest(r.Method, r.URL.String(), nil)
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxy.Close()

	d, err := PingViaProxy(proxy.URL, dest.URL)
	if err != nil {
		t.Fatalf("ping via live proxy failed: %v", err)
	}
	if d < 0 || d > 10*time.Second {
		t.Fatalf("implausible latency: %v", d)
	}

	// closed proxy port: must fail
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		t.Fatal(lerr)
	}
	closedAddr := ln.Addr().String()
	ln.Close()
	if _, err := PingViaProxy("http://"+closedAddr, dest.URL); err == nil {
		t.Fatal("expected error via unreachable proxy")
	}
	// garbage proxy url: must fail
	if _, err := PingViaProxy("::not a url", dest.URL); err == nil {
		t.Fatal("expected error for invalid proxy url")
	}
	// garbage target: must fail
	if _, err := PingViaProxy(proxy.URL, "::bad"); err == nil {
		t.Fatal("expected error for invalid target url")
	}
}

func TestBestMirrorSkipsProxies(t *testing.T) {
	tl := pypiTool()
	tl.Mirrors = []Mirror{
		{Name: "PX", URL: "http://127.0.0.1:1", Proxy: true},
	}
	if _, err := tl.bestMirror(); err == nil {
		t.Fatal("expected error when only proxy entries exist")
	}
}
