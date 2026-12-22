package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// envGet returns the first non-empty value for the given env keys.
func envGet(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// noProxyMatches reports whether host matches a token in the NO_PROXY list
// (exact host, or a subdomain of a domain token; "*" matches everything).
func noProxyMatches(host, noProxy string) bool {
	if noProxy == "" {
		return false
	}
	for _, tok := range strings.Split(noProxy, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if tok == "*" {
			return true
		}
		if i := strings.Index(tok, "://"); i >= 0 {
			tok = tok[i+3:]
		}
		if i := strings.Index(tok, ":"); i >= 0 {
			tok = tok[:i]
		}
		tok = strings.TrimPrefix(tok, ".")
		if host == tok || strings.HasSuffix(host, "."+tok) {
			return true
		}
	}
	return false
}

// loopbackHost reports whether host is localhost or a loopback IP.
func loopbackHost(host string) bool {
	if host == "localhost" || host == "::1" {
		return true
	}
	return strings.HasPrefix(host, "127.")
}

// probeHealthy reports whether an HTTP status means the tool's probe works.
// Docker's registry API answers 401 at /v2/ until a token is requested; that
// is healthy. Every other listed tool is healthy below 400.
func probeHealthy(tool string, status int) bool {
	if tool == "docker" {
		return status == http.StatusOK || status == http.StatusUnauthorized
	}
	return status < 400
}

// probeBodyOK validates the response body where the status alone is not
// enough: a cargo /config.json must be valid JSON with a dl field, and a
// conda-family /noarch/repodata.json must start with { (not an HTML page).
// The conda probe therefore needs a GET; an empty HEAD body is not success.
func probeBodyOK(tool string, body []byte) bool {
	switch tool {
	case "cargo":
		var cfg map[string]json.RawMessage
		if json.Unmarshal(body, &cfg) != nil {
			return false
		}
		_, ok := cfg["dl"]
		return ok
	case "conda", "mamba", "micromamba":
		for _, b := range body {
			switch b {
			case ' ', '\t', '\r', '\n':
				continue
			}
			return b == '{'
		}
		return false
	default:
		return true
	}
}

// probeAccept combines the status and body rules for one probe response.
func probeAccept(tool string, status int, body []byte) bool {
	return probeHealthy(tool, status) && probeBodyOK(tool, body)
}

// toolProbeURL maps a mirror URL to the endpoint that proves the protocol
// works, following the per-tool table (README: Mirror health checks).
func toolProbeURL(tool, mirrorURL string) string {
	base := strings.TrimSpace(mirrorURL)
	switch tool {
	case "go":
		if i := strings.IndexAny(base, ",|"); i >= 0 {
			base = base[:i]
		}
		base = strings.TrimSpace(base)
		return strings.TrimRight(base, "/") + "/golang.org/x/text/@v/list"
	case "docker":
		return strings.TrimRight(base, "/") + "/v2/"
	case "cargo":
		base = strings.TrimPrefix(base, "sparse+")
		return strings.TrimRight(base, "/") + "/config.json"
	case "pypi", "uv":
		return strings.TrimRight(base, "/") + "/pip/"
	case "npm", "npx", "bun":
		return strings.TrimRight(base, "/") + "/is-number"
	case "composer":
		return strings.TrimRight(base, "/") + "/packages.json"
	case "apt":
		return aptProbeURL(base)
	case "conda", "mamba", "micromamba":
		return strings.TrimRight(base, "/") + "/noarch/repodata.json"
	}
	return mirrorURL
}

// probePinger returns the Tool.Ping hook for a listed tool: it measures the
// tool-specific probe URL, not the mirror's root.
func probePinger(tool string) func(Mirror) (time.Duration, error) {
	return func(m Mirror) (time.Duration, error) {
		return pingURL(toolProbeURL(tool, m.URL), func(status int, body []byte) bool {
			return probeAccept(tool, status, body)
		})
	}
}

// bestMirror pings all mirrors of the tool and returns the fastest one.
func (t Tool) bestMirror() (Mirror, error) {
	if t.NeedsRoot && !IsRoot() {
		return Mirror{}, fmt.Errorf("%s needs root — %s", t.Name, elevationHint())
	}
	// Proxy entries are not mirrors: never ping/apply them as one.
	var candidates []Mirror
	for _, mr := range t.Mirrors {
		if !mr.Proxy {
			candidates = append(candidates, mr)
		}
	}
	if len(candidates) == 0 {
		return Mirror{}, fmt.Errorf("%s has no mirrors", t.Name)
	}
	type r struct {
		idx int
		d   time.Duration
		err error
	}
	ch := make(chan r, len(candidates))
	for i, mr := range candidates {
		go func(i int, mr Mirror) {
			var d time.Duration
			var err error
			if t.Ping != nil {
				d, err = t.Ping(mr)
			} else {
				d, err = Ping(mr.URL)
			}
			ch <- r{i, d, err}
		}(i, mr)
	}
	best := -1
	var bestD time.Duration
	for range candidates {
		rr := <-ch
		if rr.err != nil {
			continue
		}
		if best == -1 || rr.d < bestD {
			best, bestD = rr.idx, rr.d
		}
	}
	if best == -1 {
		return Mirror{}, fmt.Errorf("no mirror reachable for %s", t.Name)
	}
	return candidates[best], nil
}

// BestMirror pings every mirror of the named tool in parallel and returns the
// one with the lowest latency. Use ToolByName for the tool lookup.
func BestMirror(toolName string) (Mirror, error) {
	t, err := ToolByName(toolName)
	if err != nil {
		return Mirror{}, err
	}
	return t.bestMirror()
}

// ToolByName returns the tool with the given name (including custom mirrors).
func ToolByName(name string) (Tool, error) {
	for _, t := range Tools() {
		if t.Name == name {
			return t, nil
		}
	}
	return Tool{}, fmt.Errorf("tool %q not found", name)
}

// ActiveProxy returns the proxy URL that net/http semantics would use for the
// given mirror URL per HTTP(S)_PROXY / NO_PROXY environment variables, or ""
// if the request would go direct.
func ActiveProxy(mirrorURL string) string {
	u, err := url.Parse(mirrorURL)
	if err != nil {
		return ""
	}
	if loopbackHost(u.Hostname()) {
		return ""
	}
	proxy := ""
	if u.Scheme == "https" {
		proxy = envGet("HTTPS_PROXY", "https_proxy")
	}
	if proxy == "" {
		proxy = envGet("HTTP_PROXY", "http_proxy")
	}
	if proxy == "" || noProxyMatches(u.Hostname(), envGet("NO_PROXY", "no_proxy")) {
		return ""
	}
	return proxy
}

// PingViaProxy measures round-trip latency to targetURL routed through
// proxyURL (an HTTP request sent via that proxy). The benchmark is the real
// destination reachable through the proxy, not the proxy's own address.
func PingViaProxy(proxyURL, targetURL string) (time.Duration, error) {
	return pingViaProxyURL(proxyURL, targetURL, func(status int, _ []byte) bool {
		return status < 400
	})
}

// PingViaProxyFor pings a mirror through a proxy using the tool's own probe
// URL and health rule, so a proxied ping measures the same endpoint as a
// direct Tool.Ping.
func PingViaProxyFor(toolName, proxyURL, mirrorURL string) (time.Duration, error) {
	return pingViaProxyURL(proxyURL, toolProbeURL(toolName, mirrorURL), func(status int, body []byte) bool {
		return probeAccept(toolName, status, body)
	})
}

func pingViaProxyURL(proxyURL, targetURL string, healthy func(int, []byte) bool) (time.Duration, error) {
	pu, err := url.Parse(proxyURL)
	if err != nil || pu.Host == "" {
		return 0, fmt.Errorf("invalid proxy url")
	}
	if _, err := url.Parse(targetURL); err != nil {
		return 0, fmt.Errorf("invalid url")
	}
	tr := &http.Transport{Proxy: http.ProxyURL(pu)}
	defer tr.CloseIdleConnections()
	client := &http.Client{Timeout: 10 * time.Second, Transport: tr}
	var lastErr error
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := http.NewRequest(method, targetURL, nil)
		if err != nil {
			return 0, err
		}
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		if !healthy(resp.StatusCode, body) {
			lastErr = fmt.Errorf("%s: HTTP %d", targetURL, resp.StatusCode)
			continue
		}
		return time.Since(start), nil
	}
	return 0, lastErr
}

// dnsProbeName is the name resolved when measuring DNS server latency.
const dnsProbeName = "example.com"

// PingDNS measures the response time of a real DNS query (A/AAAA lookup of
// dnsProbeName) sent directly to server (an IP, optionally with :port) and
// returns the elapsed time. It bypasses the system resolver entirely.
func PingDNS(server string) (time.Duration, error) {
	addr := server
	if _, _, err := net.SplitHostPort(addr); err != nil {
		// bare IP: strip IPv6 brackets before JoinHostPort so "[::1]" does
		// not become "[[::1]]:53"
		addr = net.JoinHostPort(strings.Trim(server, "[]"), "53")
	}
	res := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, network, addr)
		},
	}
	// 4s leaves headroom under the 5s "dead server" bound the tests check:
	// the resolver keeps retrying until the context deadline, so the call
	// returns just before it, not at it.
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	start := time.Now()
	_, err := res.LookupHost(ctx, dnsProbeName)
	elapsed := time.Since(start)
	if err != nil {
		return 0, err
	}
	return elapsed, nil
}

// Ping measures the round-trip latency to a mirror by making an HTTP HEAD
// request (GET fallback) to its URL. net/http honors HTTP(S)_PROXY, so this
// also works behind a proxy. Returns the elapsed time.
func Ping(mirrorURL string) (time.Duration, error) {
	return pingURL(mirrorURL, func(status int, _ []byte) bool { return status < 400 })
}

// pingURL measures one URL and accepts it when healthy(status, body) is true.
func pingURL(mirrorURL string, healthy func(int, []byte) bool) (time.Duration, error) {
	if _, err := url.Parse(mirrorURL); err != nil {
		return 0, fmt.Errorf("invalid url")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	var lastErr error
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := http.NewRequest(method, mirrorURL, nil)
		if err != nil {
			return 0, err
		}
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		// A reachable-but-broken mirror (403/404/503) must not win "fastest":
		// the server answered, but it cannot serve packages. Try the next
		// method once (HEAD may be refused where GET works), then fail.
		if !healthy(resp.StatusCode, body) {
			lastErr = fmt.Errorf("%s: HTTP %d", mirrorURL, resp.StatusCode)
			continue
		}
		return time.Since(start), nil
	}
	return 0, lastErr
}
