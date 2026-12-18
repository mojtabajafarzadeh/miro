// Package core holds mirror definitions and per-tool apply/read logic.
package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Mirror is a single mirror option.
type Mirror struct {
	Name   string // display name
	URL    string // base URL
	Custom bool   // true for user-added mirrors (deletable)
	Proxy  bool   // true when this entry is a proxy address, not a mirror
}

// Tool describes a package manager and how to read/set/unset its registry.
type Tool struct {
	Name         string
	Desc         string
	Mirrors      []Mirror
	Current      func() (string, error)
	Apply        func(url string) (string, error)
	Unset        func() (string, error) // restore the tool's default registry
	CurrentProxy func() (string, error)
	ApplyProxy   func(url string) (string, error) // nil when the tool has no config-file proxy setting
	UnsetProxy   func() (string, error)
	Files        []string // config files snapshotted before any change (for rollback)
	NeedsRoot    bool     // writes system files and requires root privileges
	NoProxy      bool     // HTTP proxies are meaningless here (dns): don't list them
	// Reload is called after Rollback restores the files, so daemons that
	// cache their config (systemd-resolved, netplan, NetworkManager, ...)
	// pick up the restored file. nil when files take effect by themselves.
	Reload func() error
	// Ping measures the latency of one entry. nil means the default HTTP
	// ping of the entry's URL; tools like dns override it with a real DNS
	// query so the number reflects query response time.
	Ping func(m Mirror) (time.Duration, error)
}

// IsRoot is defined per-platform in platform_unix.go / platform_windows.go.

// home returns the current user's home directory.
func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

// sh runs a command and returns combined output. Platform-specific launching
// (Windows .cmd shims) lives in runCmd.
func sh(name string, args ...string) (string, error) {
	out, err := runCmd(name, args...)
	return strings.TrimSpace(string(out)), err
}

func ensureParent(p string) error {
	return os.MkdirAll(filepath.Dir(p), 0o755)
}

// writeFile writes content to path, creating parent dirs.
func writeFile(path, content string) error {
	if err := ensureParent(path); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// writeFileMode writes content to path with an exact permission mode
// (unaffected by umask and applied even when the file already exists).
func writeFileMode(path string, data []byte, perm os.FileMode) error {
	if err := ensureParent(path); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, perm); err != nil {
		return err
	}
	return os.Chmod(path, perm)
}

// readFile returns trimmed file contents or error.
func readFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ---- minimal INI (pip.conf, .npmrc not ini but works for sections) ----

// iniGet returns the value of key under section, or "" if absent.
func iniGet(path, section, key string) (string, error) {
	data, err := readFile(path)
	if err != nil {
		return "", err
	}
	cur := ""
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = strings.Trim(line, "[]")
			continue
		}
		if cur != section && !(section == "" && cur == "") {
			continue
		}
		if i := strings.Index(line, "="); i >= 0 {
			k := strings.TrimSpace(line[:i])
			if k == key {
				return strings.TrimSpace(line[i+1:]), nil
			}
		}
	}
	return "", nil
}

// iniSet sets key under section, preserving the rest of the file.
func iniSet(path, section, key, value string) error {
	data, _ := readFile(path)
	lines := strings.Split(data, "\n")
	foundSection := false
	replaced := false
	out := make([]string, 0, len(lines)+3)
	for _, line := range lines {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			cur := strings.Trim(ls, "[]")
			if cur == section {
				foundSection = true
			} else if foundSection && !replaced {
				// section ended without the key: append before this section
				out = append(out, key+" = "+value)
				replaced = true
			}
		}
		if foundSection && !replaced && strings.HasPrefix(ls, key+" ") {
			out = append(out, key+" = "+value)
			replaced = true
			continue
		}
		out = append(out, line)
	}
	if !foundSection {
		if len(strings.TrimSpace(data)) > 0 {
			out = append(out, "")
		}
		out = append(out, "["+section+"]", key+" = "+value)
	} else if !replaced {
		out = append(out, key+" = "+value)
	}
	return writeFile(path, strings.Join(out, "\n"))
}

// iniUnset removes key from section, preserving the rest of the file. Returns
// an error if the key was not found.
func iniUnset(path, section, key string) (string, error) {
	data, err := readFile(path)
	if err != nil {
		return "", err
	}
	var out []string
	cur := ""
	removed := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			cur = strings.Trim(ls, "[]")
			out = append(out, line)
			continue
		}
		if cur == section {
			if i := strings.Index(line, "="); i >= 0 {
				if strings.TrimSpace(line[:i]) == key {
					removed = true
					continue
				}
			}
		}
		out = append(out, line)
	}
	if !removed {
		return "", fmt.Errorf("key %q not found in section %q", key, section)
	}
	return strings.Join(out, "\n"), nil
}

// ---- minimal TOML section replace (cargo config.toml) ----

// replaceTomlSections replaces the section bodies keyed by exact section header
// (e.g. "[source.crates-io]") with new content; returns the combined file.
func replaceTomlSections(data string, replace map[string]string) string {
	type sec struct {
		header string
		body   []string
	}
	var secs []sec
	var cur *sec
	emit := func() {
		if cur != nil {
			secs = append(secs, *cur)
		}
	}
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			emit()
			cur = &sec{header: ls}
			continue
		}
		if cur != nil {
			cur.body = append(cur.body, line)
		}
	}
	emit()

	var out []string
	for _, s := range secs {
		if body, ok := replace[s.header]; ok {
			out = append(out, s.header)
			for _, l := range strings.Split(body, "\n") {
				out = append(out, strings.TrimSuffix(l, ""))
			}
			delete(replace, s.header)
			continue
		}
		out = append(out, s.header)
		out = append(out, s.body...)
	}
	// append any remaining new sections, ordered by header
	var left []string
	for h := range replace {
		left = append(left, h)
	}
	sort.Strings(left)
	for _, h := range left {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, h)
		for _, l := range strings.Split(replace[h], "\n") {
			out = append(out, strings.TrimSuffix(l, ""))
		}
	}
	return strings.Join(out, "\n")
}

// setTomlKeyInSection sets key = value inside the named section (exact
// header, e.g. "[http]"), creating the section at the end if missing and
// replacing an existing key line. Other sections/keys are untouched.
func setTomlKeyInSection(data, header, key, value string) string {
	var out []string
	inSection := false
	done := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			if ls == header {
				inSection = true
			} else if inSection && !done {
				out = append(out, key+" = "+value)
				done = true
				inSection = false
			} else {
				inSection = false
			}
		}
		if inSection && !done {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
				out = append(out, key+" = "+value)
				done = true
				continue
			}
		}
		out = append(out, line)
	}
	if inSection && !done {
		out = append(out, key+" = "+value)
	} else if !done {
		// section missing entirely: append it
		hasHeader := false
		for _, l := range out {
			if strings.TrimSpace(l) == header {
				hasHeader = true
				break
			}
		}
		if !hasHeader {
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			out = append(out, header, key+" = "+value)
		}
	}
	return strings.Join(out, "\n")
}

// removeTomlKey deletes the key line from the named section if present.
func removeTomlKey(data, header, key string) string {
	var out []string
	inSection := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			inSection = ls == header
		}
		if inSection {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
				continue
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// removeTomlSections drops whole sections whose exact header is in headers.
func removeTomlSections(data string, headers ...string) string {
	wanted := map[string]bool{}
	for _, h := range headers {
		wanted[h] = true
	}
	var out []string
	skip := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			skip = wanted[ls]
			if skip {
				continue
			}
		}
		if skip {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// ---- helpers for json configs (docker, composer) ----

func readJSON(path string, v any) error {
	data, err := readFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(data), v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, string(b)+"\n")
}

// normalizeSimplify trims trailing slash except root and returns cleaned URL.
func urlTrimSlash(u string) string {
	return strings.TrimSuffix(u, "/")
}

var _ = fmt.Sprintf
