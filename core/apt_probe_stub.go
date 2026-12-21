//go:build !linux

package core

// aptProbeURL is Linux-only with the apt tool; this stub keeps toolProbeURL
// compiling on macOS and Windows.
func aptProbeURL(mirrorURL string) string { return mirrorURL }
