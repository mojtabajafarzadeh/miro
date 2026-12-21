// Package core holds mirror definitions and per-tool apply/read logic.
package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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
	// RollbackState, when non-nil, replaces the file-snapshot rollback with a
	// state-based restore. Tools whose change lives outside the snapshot
	// files (dns on NetworkManager, macOS and Windows) set it: rolling back
	// means undoing miro's change from the recorded state, since restoring
	// the snapshot alone would only restore dns-state.json and leave the
	// system DNS untouched.
	RollbackState func() (string, error)
	// RollbackAllow, when non-nil, permits restoring additional snapshot
	// paths besides the exact t.Files entries. It is for files that were in
	// the snapshot but later dropped out of a glob (e.g. a deleted netplan or
	// resolved drop-in). Paths it rejects are skipped and listed in the
	// rollback message. A symlink is not followed for tools that set it.
	RollbackAllow func(path string) bool
	// Ping measures the latency of one entry. nil means the default HTTP
	// ping of the entry's URL; tools like dns override it with a real DNS
	// query so the number reflects query response time.
	Ping func(m Mirror) (time.Duration, error)
}

// IsRoot is defined per-platform in platform_unix.go / platform_windows.go.

// home returns the current user's home directory. Under sudo it is the
// invoking user's home, not root's: miro run as `miro` and as `sudo miro`
// must read and write the same tool configs (~/.npmrc, ~/.cargo/config.toml,
// ...) and the same miro config dir (see homeFor).
func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		h = "."
	}
	return homeFor(h, sudoUser())
}

// sudoIdentity is the user that invoked sudo (nil when not under sudo).
type sudoIdentity struct {
	name string
	home string
	uid  int
	gid  int
	// xdg is the invoking user's XDG_CONFIG_HOME, when sudo preserved it
	// ("" = not set or root's value, i.e. the user's ~/.config applies).
	xdg string
}

// readPasswd returns the contents of /etc/passwd ("" on Windows or when
// unreadable).
func readPasswd() string {
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return ""
	}
	return string(b)
}

// lookupSudoUser resolves a sudo-invoked user from /etc/passwd contents and
// the SUDO_UID/SUDO_GID environment values. Numeric ids come from the
// environment when valid, else from the passwd entry.
func lookupSudoUser(name, sudoUID, sudoGID, passwd string) *sudoIdentity {
	fields := passwdFields(passwd, name)
	if fields == nil {
		return nil
	}
	id := &sudoIdentity{name: name, home: fields[5]}
	if uid, err := strconv.Atoi(sudoUID); err == nil && uid > 0 {
		id.uid = uid
	} else if uid, err := strconv.Atoi(fields[2]); err == nil {
		id.uid = uid
	}
	if gid, err := strconv.Atoi(sudoGID); err == nil && gid > 0 {
		id.gid = gid
	} else if gid, err := strconv.Atoi(fields[3]); err == nil {
		id.gid = gid
	}
	if id.home == "" {
		return nil
	}
	return id
}

// passwdFields returns the ':'-separated fields of name's /etc/passwd entry.
func passwdFields(passwd, name string) []string {
	for _, line := range strings.Split(passwd, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, ":")
		if len(f) >= 6 && f[0] == name {
			return f
		}
	}
	return nil
}

// homeFor returns the home directory to use given the process's home and the
// invoking sudo user (nil when not under sudo).
func homeFor(procHome string, sudo *sudoIdentity) string {
	if sudo != nil && sudo.home != "" {
		return sudo.home
	}
	return procHome
}

// sh runs a command and returns combined output. Platform-specific launching
// (Windows .cmd shims) lives in runCmd.
func sh(name string, args ...string) (string, error) {
	out, err := runCmdEnv(sudoUser(), name, args...)
	return strings.TrimSpace(string(out)), err
}

// runCmdEnv runs a command with the invoking sudo user's HOME and
// XDG_CONFIG_HOME in its environment when under sudo, so tools like npm, pip
// and go write the same files miro snapshots (runCmd alone inherits root's
// HOME, whose value depends on the sudoers env settings).
func runCmdEnv(u *sudoIdentity, name string, args ...string) ([]byte, error) {
	if u == nil {
		return runCmd(name, args...)
	}
	return runCmdWithEnv(name, sudoEnv(os.Environ(), u.home, u.xdg), args...)
}

// sudoEnv returns env with HOME (and XDG_CONFIG_HOME, when the invoking user
// set one) replaced by the invoking user's values.
func sudoEnv(env []string, homeDir, xdg string) []string {
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		// HOME and XDG_CONFIG_HOME always come from the invoking user:
		// inherited values are root's (or unset, depending on sudoers) and
		// would make tools write files miro does not snapshot.
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "HOME="+homeDir)
	if xdg != "" {
		out = append(out, "XDG_CONFIG_HOME="+xdg)
	}
	return out
}

func ensureParent(p string) error {
	return os.MkdirAll(filepath.Dir(p), 0o755)
}

// writeFile writes content to path, creating parent dirs.
func writeFile(path, content string) error {
	if err := ensureParent(path); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return err
	}
	chownIfSudo(path)
	return nil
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
	if err := os.Chmod(path, perm); err != nil {
		return err
	}
	chownIfSudo(path)
	return nil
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

// tomlHeader recognises a TOML table header line ([name] or [[name]]),
// ignoring a trailing comment, and returns it trimmed.
func tomlHeader(ls string) (string, bool) {
	if !strings.HasPrefix(ls, "[") {
		return "", false
	}
	if i := strings.Index(ls, "#"); i >= 0 {
		ls = strings.TrimSpace(ls[:i])
	}
	if strings.HasSuffix(ls, "]") {
		return ls, true
	}
	return "", false
}

// tomlSectionValue returns the value of key in the exact section header
// (e.g. "[install]"), parsing quoted strings and dropping inline comments.
func tomlSectionValue(data, header, key string) (string, bool) {
	inSection := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if h, ok := tomlHeader(ls); ok {
			inSection = h == header
			continue
		}
		if !inSection {
			continue
		}
		if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
			return tomlValue(ls[i+1:]), true
		}
	}
	return "", false
}

// tomlValue parses the right-hand side of a TOML key = value line: basic and
// literal strings are unquoted, anything else loses its trailing comment.
func tomlValue(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	switch s[0] {
	case '"':
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				continue
			}
			if s[i] == '"' {
				if v, err := strconv.Unquote(s[:i+1]); err == nil {
					return v
				}
				return s[1:i]
			}
		}
		return ""
	case '\'':
		if i := strings.IndexByte(s[1:], '\''); i >= 0 {
			return s[1 : 1+i]
		}
		return ""
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// tomlSectionState reports whether header exists and whether its body has no
// non-blank lines at all (comments count as content, so user comments are
// never dropped by a cleanup that removes empty tables).
func tomlSectionState(data, header string) (exists, blank bool) {
	blank = true
	in := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if h, ok := tomlHeader(ls); ok {
			if in {
				break
			}
			if h == header {
				in, exists = true, true
			}
			continue
		}
		if in && ls != "" {
			blank = false
		}
	}
	if !exists {
		return false, false
	}
	return true, blank
}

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
		if h, ok := tomlHeader(ls); ok {
			if h == header {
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
		if h, ok := tomlHeader(ls); ok {
			inSection = h == header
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

// readJSONMap reads a JSON object from path. A missing file yields an empty
// map; an unreadable or invalid file is an error, so callers never silently
// replace existing content with {}.
func readJSONMap(path string) (map[string]any, error) {
	m := map[string]any{}
	if err := readJSON(path, &m); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if m == nil { // a file containing "null"
		m = map[string]any{}
	}
	return m, nil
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
