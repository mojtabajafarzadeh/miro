package core

import (
	"fmt"
	"io"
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

// Ping measures the round-trip latency to a mirror by making an HTTP HEAD
// request (GET fallback) to its URL. net/http honors HTTP(S)_PROXY, so this
// also works behind a proxy. Returns the elapsed time.
func Ping(mirrorURL string) (time.Duration, error) {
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
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		resp.Body.Close()
		return time.Since(start), nil
	}
	return 0, lastErr
}
