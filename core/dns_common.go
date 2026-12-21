package core

import (
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// dnsStateFile records the DNS setup found before miro's first change, so
// unset can put it back. It lives in miro's config dir and is included in
// snapshots.
func dnsStateFile() string { return filepath.Join(CustomDir(), "dns-state.json") }

type dnsState struct {
	Original string              `json:"original"`             // pre-miro DNS servers (space separated; "" = none)
	Known    bool                `json:"known"`                // false when the original could not be read
	PerSvc   map[string][]string `json:"perService,omitempty"` // macOS: DNS per network service; Linux NM: per family ("ipv4"/"ipv6")
	// Backend is the kind of backend that applied the change (wsl, resolved,
	// networkmanager, netplan, resolvconf, or the macOS/Windows backends).
	// Unset only touches that backend: if detection now picks a different
	// one, the recorded original belongs to somewhere else and must not be
	// applied here (or the wrong files cleared).
	Backend string `json:"backend,omitempty"`
	// NMIgnoreV4/NMIgnoreV6 are the NetworkManager connection's
	// ipv4.ignore-auto-dns/ipv6.ignore-auto-dns before miro set both to yes
	// (nil = not recorded, e.g. state from an older version).
	NMIgnoreV4 *bool `json:"nmIgnoreV4,omitempty"`
	NMIgnoreV6 *bool `json:"nmIgnoreV6,omitempty"`
	// WSLGen is wsl.conf generateResolvConf before miro changed it (nil =
	// key was absent, which means the default true).
	WSLGen *bool `json:"wslGenerate,omitempty"`
	// WinV4/WinV6 are the statically configured Windows DNS servers per
	// family before miro's first change (empty = the family used DHCP).
	WinV4 []string `json:"winV4,omitempty"`
	WinV6 []string `json:"winV6,omitempty"`
	// ResolvConf/ResolvMode hold the plain /etc/resolv.conf backend's
	// pre-miro file: its exact contents and permission bits. ResolvMode is
	// -1 when there was no file.
	ResolvConf string `json:"resolvConf,omitempty"`
	ResolvMode int    `json:"resolvMode"`
}

// saveDNSState records the pre-miro DNS servers once: the first change wins,
// so later applies never overwrite the real original.
func saveDNSState(current string, known bool) {
	saveDNSStateFull(dnsState{Original: current, Known: known, ResolvMode: -1})
}

// saveDNSStateFull is saveDNSState with backend-specific extras (WSL
// generateResolvConf, per-service macOS servers, ...). First write wins.
func saveDNSStateFull(st dnsState) {
	if _, err := readFile(dnsStateFile()); err == nil {
		return
	}
	_ = writeJSON(dnsStateFile(), st)
}

// commitDNSState records the state captured before an apply, but only when
// the apply succeeded and no earlier original has been recorded yet. Calling
// it after the change is applied means a failed apply never leaves state
// behind.
func commitDNSState(st dnsState) {
	if _, err := readFile(dnsStateFile()); err == nil {
		cur, ok := loadDNSStateFull()
		if !ok {
			_ = writeJSON(dnsStateFile(), st)
			return
		}
		if cur.Backend != "" && st.Backend != "" && cur.Backend != st.Backend {
			// The backend changed between applies (e.g. resolved -> NM):
			// the old original can no longer be restored through the old
			// backend, so keep the state of the backend that applied now.
			// Otherwise unset would refuse forever with a backend mismatch.
			_ = writeJSON(dnsStateFile(), st)
			return
		}
		// Same backend: keep the recorded original, but fill in a backend
		// missing from state written by older builds.
		if cur.Backend == "" && st.Backend != "" {
			cur.Backend = st.Backend
			_ = writeJSON(dnsStateFile(), cur)
		}
		return
	}
	_ = writeJSON(dnsStateFile(), st)
}

// clearDNSState forgets the recorded original after a successful unset, so
// the next apply records fresh pre-miro servers.
func clearDNSState() {
	_ = os.Remove(dnsStateFile())
}

// loadDNSState returns the recorded pre-miro DNS servers.
func loadDNSState() (string, bool) {
	var s dnsState
	if err := readJSON(dnsStateFile(), &s); err != nil {
		return "", false
	}
	return s.Original, s.Known
}

// loadDNSStateFull returns the whole recorded state.
func loadDNSStateFull() (dnsState, bool) {
	var s dnsState
	if err := readJSON(dnsStateFile(), &s); err != nil {
		return dnsState{}, false
	}
	return s, true
}

// dnsServers are the built-in DNS resolvers: Iranian public resolvers first,
// then well-known global ones. URL holds the server address.
func dnsServers() []Mirror {
	return []Mirror{
		{Name: "Shecan (Iran)", URL: "178.22.122.100"},
		{Name: "Shecan2 (Iran)", URL: "185.51.200.2"},
		{Name: "Radar (Iran)", URL: "10.202.10.202"},
		{Name: "Begzar (Iran)", URL: "185.55.226.26"},
		{Name: "Electro (Iran)", URL: "78.157.42.100"},
		{Name: "Google", URL: "8.8.8.8"},
		{Name: "Cloudflare", URL: "1.1.1.1"},
		{Name: "Quad9", URL: "9.9.9.9"},
		{Name: "OpenDNS", URL: "208.67.222.222"},
		{Name: "AdGuard", URL: "94.140.14.14"},
	}
}

// dnsTool builds the dns tool. The per-OS files (dns_linux.go,
// dns_darwin.go, dns_windows.go) provide the backend glue: dnsBackendName,
// dnsFiles, dnsCurrent, dnsApply, dnsUnset, dnsNeedsRoot.
func dnsTool() Tool {
	return Tool{
		Name:      "dns",
		Desc:      "System DNS servers (" + dnsBackendName() + ")",
		NeedsRoot: dnsNeedsRoot(),
		NoProxy:   true,
		Mirrors:   dnsServers(),
		Files:     dnsFiles(),
		Current:   dnsCurrent,
		Apply:     dnsApply,
		Unset:     dnsUnset,
		Reload:    dnsReload,
		// Snapshot rollback only restores files; for backends whose DNS
		// lives outside them (NetworkManager, macOS, Windows) it would restore
		// dns-state.json and report success without touching DNS. Those roll
		// back from the recorded state (restore the pre-miro DNS and clear
		// the state); file-backed backends keep the snapshot rollback.
		RollbackState: dnsRollbackState,
		RollbackAllow: dnsRollbackAllowed,
		// Latency is the response time of a real DNS query sent to the
		// server, not an HTTP request to its address.
		Ping: func(m Mirror) (time.Duration, error) { return PingDNS(m.URL) },
	}
}

const (
	dnsNetplanRollbackDir  = "/etc/netplan"
	dnsResolvedRollbackDir = "/etc/systemd/resolved.conf.d"
)

// dnsRollbackAllowed permits restoring only clean absolute paths directly
// inside the dns drop-in directories: *.yaml under /etc/netplan and *.conf
// under /etc/systemd/resolved.conf.d. Everything else, including .. paths
// and paths outside those directories (such as symlink targets), is rejected.
func dnsRollbackAllowed(p string) bool {
	return dnsRollbackAllowedIn(p, dnsNetplanRollbackDir, dnsResolvedRollbackDir)
}

func dnsRollbackAllowedIn(p, netplanDir, resolvedDir string) bool {
	if p == "" || !strings.HasPrefix(p, "/") || path.Clean(p) != p {
		return false
	}
	dir, base := path.Dir(p), path.Base(p)
	switch dir {
	case netplanDir:
		return strings.HasSuffix(base, ".yaml")
	case resolvedDir:
		return strings.HasSuffix(base, ".conf")
	}
	return false
}

// winStaticRegPath is the registry key holding the interface's static DNS
// list for one family (IPv4 -> Tcpip, IPv6 -> Tcpip6).
func winStaticRegPath(guid, family string) string {
	service := "Tcpip"
	if family == "IPv6" {
		service = "Tcpip6"
	}
	return `HKLM:\SYSTEM\CurrentControlSet\Services\` + service + `\Parameters\Interfaces\` + guid
}

// parseWinStaticDNS splits a registry NameServer value into addresses. The
// value is a space-separated list (commas tolerated); empty means DHCP.
func parseWinStaticDNS(v string) []string {
	return strings.Fields(strings.NewReplacer(",", " ", ";", " ").Replace(v))
}

// winNetshGuard appends a PowerShell exit-code check after one native command.
// PowerShell 5.1 does not stop or fail the script on a non-zero native exit
// code, even with $ErrorActionPreference='Stop', so a failed netsh command
// could otherwise be followed by later commands and reported as success.
func winNetshGuard(cmd string) string {
	return cmd + "; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }"
}

// winNetshSet builds the netsh commands that put one family into the given
// static state: the first server with "set dnsservers", later entries with
// "add dnsservers". name='<idx>' selects the interface by index; validate=no
// skips the reachability check netsh otherwise does. Every command is
// followed by a $LASTEXITCODE check.
func winNetshSet(family string, idx string, servers []string) string {
	fam := winNetshFamily(family)
	pre := "netsh interface " + fam + " set dnsservers name='" + idx + "'"
	if len(servers) == 0 {
		return winNetshGuard(pre + " source=dhcp")
	}
	parts := []string{winNetshGuard(pre + " source=static address=" + servers[0] + " validate=no")}
	for _, s := range servers[1:] {
		parts = append(parts, winNetshGuard("netsh interface "+fam+" add dnsservers name='"+idx+"' address="+s+" validate=no"))
	}
	// PowerShell 5.1 rejects '&' between commands; ';' works in both
	// PowerShell and cmd.
	return strings.Join(parts, "; ")
}

// winNetshStaticNone is the command that gives a family an empty static list
// (source=static address=none): static configuration with no servers, so
// DHCP/RA-provided resolvers are ignored for that family.
func winNetshStaticNone(family string, idx string) string {
	return winNetshGuard("netsh interface " + winNetshFamily(family) + " set dnsservers name='" + idx + "' source=static address=none validate=no")
}

// winNetshScript builds the netsh command(s) that put one family into the
// requested state: DHCP when dhcp is true, an empty static list when servers
// is empty, otherwise a static list with those servers.
func winNetshScript(family, idx string, servers []string, dhcp bool) string {
	switch {
	case dhcp:
		return winNetshSet(family, idx, nil)
	case len(servers) == 0:
		return winNetshStaticNone(family, idx)
	default:
		return winNetshSet(family, idx, servers)
	}
}

func winNetshFamily(family string) string {
	if family == "IPv6" {
		return "ipv6"
	}
	return "ipv4"
}

// wslPreState builds the state recorded before applyWSL changes anything. The
// original servers come from the resolv.conf seen before miro's write (never
// from the file after it has been rewritten).
func wslPreState(preGenVal string, preGenPresent bool, preResolv string, rerr error) dnsState {
	var preServers []string
	if rerr == nil {
		preServers = parseResolvConfServers(preResolv)
	}
	st := dnsState{
		Original:   strings.Join(preServers, " "),
		Known:      len(preServers) > 0,
		ResolvMode: -1,
		Backend:    "wsl",
	}
	if rerr == nil && preResolv != "" {
		st.ResolvConf = preResolv
	}
	if preGenPresent {
		v := !strings.EqualFold(strings.TrimSpace(preGenVal), "false")
		st.WSLGen = &v
	}
	return st
}

// normalizeDNS validates a user-entered DNS server and returns the address
// as written (trimmed). It must be a bare IP: resolv.conf, netplan, nmcli,
// networksetup and netsh only accept addresses, and a hostname would need
// DNS to resolve in the first place. Port suffixes (1.1.1.1:5353) are only
// meaningful for systemd-resolved, so they are rejected everywhere to keep
// one consistent rule. Bracketed IPv6 ([::1]) is accepted and unbracketed.
func normalizeDNS(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty DNS server")
	}
	if _, _, err := net.SplitHostPort(s); err == nil {
		return "", fmt.Errorf("%q includes a port; enter a plain IP address (e.g. 1.1.1.1)", s)
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	if net.ParseIP(s) == nil {
		return "", fmt.Errorf("%q is not an IP address (use e.g. 1.1.1.1)", s)
	}
	return s, nil
}

// isIPv6 reports whether an address is IPv6.
func isIPv6(server string) bool {
	ip := net.ParseIP(strings.Trim(server, "[]"))
	return ip != nil && ip.To4() == nil
}

// iniGetInSection reads key from a specific INI section.
func iniGetInSection(data, section, key string) string {
	in := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			in = strings.EqualFold(strings.Trim(ls, "[] "), section)
			continue
		}
		if !in {
			continue
		}
		if k, v, ok := strings.Cut(ls, "="); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// iniGetInSectionExists is iniGetInSection plus whether the key was present
// at all (an empty "key =" still counts as present).
func iniGetInSectionExists(data, section, key string) (string, bool) {
	in := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			in = strings.EqualFold(strings.Trim(ls, "[] "), section)
			continue
		}
		if !in {
			continue
		}
		if k, v, ok := strings.Cut(ls, "="); ok && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// setIniValue sets key=value under section in INI data, preserving the rest.
// Existing key lines in the section are updated in place (all of them); a
// missing key is appended at the end of the existing section; a missing
// section is appended at the end of the file. Section and key names are
// matched case-insensitively (as WSL and systemd do).
func setIniValue(data, section, key, value string) string {
	lines := strings.Split(data, "\n")
	in, seen, found := false, false, false
	var out []string
	for _, line := range lines {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			in = strings.EqualFold(strings.Trim(ls, "[] "), section)
			if in {
				seen = true
			}
			out = append(out, line)
			continue
		}
		if in {
			if k, _, ok := strings.Cut(ls, "="); ok && strings.EqualFold(strings.TrimSpace(k), key) {
				out = append(out, key+" = "+value)
				found = true
				continue
			}
		}
		out = append(out, line)
	}
	if !found {
		if !seen {
			for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
				out = out[:len(out)-1]
			}
			out = append(out, "["+section+"]", key+" = "+value, "")
		} else {
			in = false
			var res []string
			inserted := false
			for _, line := range out {
				ls := strings.TrimSpace(line)
				if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
					if in && !inserted {
						res = append(res, key+" = "+value)
						inserted = true
					}
					in = strings.EqualFold(strings.Trim(ls, "[] "), section)
				}
				res = append(res, line)
			}
			if in && !inserted {
				res = append(res, key+" = "+value)
			}
			out = res
		}
	}
	res := strings.Join(out, "\n")
	if !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res
}

// removeIniKey deletes every key=value line for key in section, preserving
// the rest of the file. If the file is empty the result is empty too.
func removeIniKey(data, section, key string) string {
	if strings.TrimSpace(data) == "" {
		return ""
	}
	lines := strings.Split(data, "\n")
	in := false
	var out []string
	for _, line := range lines {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
			in = strings.EqualFold(strings.Trim(ls, "[] "), section)
			out = append(out, line)
			continue
		}
		if in {
			if k, _, ok := strings.Cut(ls, "="); ok && strings.EqualFold(strings.TrimSpace(k), key) {
				continue
			}
		}
		out = append(out, line)
	}
	res := strings.Join(out, "\n")
	if res != "" && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res
}

// splitNMList splits the values nmcli prints for list properties. With -g
// (terse mode) nmcli joins list items with " | " and escapes ':' and '\' with
// a backslash (utils.c escape/unescape), so "2001\:4860\:\:8888 | 1.1.1.1"
// becomes two addresses; older nmcli or other fields print comma or newline
// separated values. ':' is never a delimiter: IPv6 addresses contain it.
func splitNMList(out string) []string {
	out = strings.ReplaceAll(out, `\:`, ":")
	out = strings.ReplaceAll(out, `\\`, `\`)
	var res []string
	for _, part := range strings.FieldsFunc(out, func(r rune) bool {
		return r == '|' || r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		if part != "" {
			res = append(res, part)
		}
	}
	return res
}

// resolvectlTokenToIP turns one resolvectl server token into a bare IP
// address: "1.1.1.1", "1.1.1.1#dns.example" (SNI name), "1.1.1.1:853" (port),
// "[2606:4700::1111]:853", "fe80::1%2" (interface). It returns "" when the
// first part is not an IP address (e.g. a DNS-over-TLS hostname).
func resolvectlTokenToIP(tok string) string {
	tok = strings.TrimSpace(tok)
	if i := strings.IndexAny(tok, "#%"); i >= 0 {
		tok = tok[:i]
	}
	if strings.HasPrefix(tok, "[") {
		if j := strings.Index(tok, "]"); j > 0 {
			tok = tok[1:j]
		}
	} else if host, _, err := net.SplitHostPort(tok); err == nil {
		tok = host
	} else if i := strings.LastIndex(tok, ":"); i > 0 && strings.Count(tok, ":") == 1 {
		// "1.1.1.1:853": IPv4 with port (SplitHostPort is happy with this
		// too, but keep the fallback for safety)
		tok = tok[:i]
	}
	if net.ParseIP(strings.Trim(tok, "[]")) == nil {
		return ""
	}
	return strings.Trim(tok, "[]")
}

// parseResolvectlGlobalDNS parses `resolvectl dns`, returning only the
// Global scope's servers as bare IPs. Output looks like:
//
//	Global: 178.22.122.100 185.51.200.2 2606:4700:4700::1111
//	        fe80::1%2
//	Link 2 (eth0): 10.0.0.1
//
// Continuation lines of the Global block are indented; each link line ends
// the block. Non-IP tokens (DoT hostnames) are skipped.
func parseResolvectlGlobalDNS(out string) []string {
	var servers []string
	inGlobal := false
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		indented := len(trimmed) != len(line)
		if strings.HasPrefix(trimmed, "Global:") {
			inGlobal = true
			trimmed = strings.TrimPrefix(trimmed, "Global:")
		} else if strings.HasPrefix(trimmed, "Link ") {
			inGlobal = false
			continue
		} else if !inGlobal || !indented {
			continue
		}
		for _, f := range strings.Fields(trimmed) {
			if ip := resolvectlTokenToIP(f); ip != "" {
				servers = append(servers, ip)
			}
		}
	}
	return servers
}

// resolvedManagedFiles are the files systemd-resolved can write as
// /etc/resolv.conf (uplink, stub, static); resolvedStubAddrs are the stub
// listener addresses.
var (
	resolvedManagedFiles = []string{
		"/run/systemd/resolve/resolv.conf",
		"/run/systemd/resolve/stub-resolv.conf",
		"/usr/lib/systemd/resolv.conf",
	}
	resolvedStubAddrs = []string{"127.0.0.53", "127.0.0.54"}
)

// fileInfoSameOnDisk reports whether path exists and has the same device and
// inode as target (stat follows symlinks, like systemd's resolv_conf_mode).
func fileInfoSameOnDisk(path, target string) bool {
	ps, err := os.Stat(path)
	if err != nil {
		return false
	}
	ts, err := os.Stat(target)
	if err != nil {
		return false
	}
	return os.SameFile(ps, ts)
}

// resolvedDirs are the unit/drop-in search directories (CONF_PATHS) in
// systemd's order of preference. Within a directory, files sort by name;
// config_parse_config_file reads drop-ins from all of them in one sorted
// list, so a file name that exists in several directories is taken only
// from the most specific one.
var resolvedDirs = []string{"/etc", "/run", "/usr/local/lib", "/usr/lib"}

// confFilesInDirs lists <prefix>/<dir>/<name> and <prefix>/<dir>/<name>.d/*.conf
// the way systemd's config_parse_config_file does: the main file (if it
// exists) first, then the drop-ins sorted by base name, earlier directories
// winning on duplicate names.
func confFilesInDirs(prefix, confName string, dirs []string) []string {
	seen := map[string]bool{}
	type dropin struct{ name, path string }
	var drops []dropin
	for _, d := range dirs {
		entries, err := os.ReadDir(filepath.Join(prefix, d, "systemd", confName+".d"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".conf") || seen[name] {
				continue
			}
			seen[name] = true
			drops = append(drops, dropin{name, filepath.Join(prefix, d, "systemd", confName+".d", name)})
		}
	}
	sort.Slice(drops, func(i, j int) bool { return drops[i].name < drops[j].name })
	var out []string
	for _, d := range dirs {
		p := filepath.Join(prefix, d, "systemd", confName)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
			break
		}
	}
	for _, d := range drops {
		out = append(out, d.path)
	}
	return out
}

// resolvedConfFiles returns the resolved.conf files systemd actually reads
// on this machine, in order (main file first, then drop-ins).
func resolvedConfFiles() []string {
	f := confFilesInDirs("/", "resolved.conf", resolvedDirs)
	// /etc//systemd/... has a double slash; clean them for snapshots/reads
	for i := range f {
		f[i] = filepath.Clean(f[i])
	}
	return f
}

// resolvedProvidesResolvConf reports whether systemd-resolved is in charge of
// /etc/resolv.conf. resolved only uses its own stub/uplink file when
// /etc/resolv.conf is the same inode as one of the files it writes (or, on
// some setups, a symlink to them); a foreign file (WSL, a manual file, a
// different manager) means resolved reads /etc/resolv.conf as plain
// configuration instead (resolv_conf_mode() in resolved-resolv-conf.c). As a
// fallback, a resolv.conf pointing to the stub addresses also counts.
func resolvedProvidesResolvConf(path string) bool {
	for _, f := range resolvedManagedFiles {
		if fileInfoSameOnDisk(path, f) {
			return true
		}
	}
	data, err := readFile(path)
	if err != nil {
		return false
	}
	for _, s := range parseResolvConfServers(data) {
		for _, stub := range resolvedStubAddrs {
			if s == stub {
				return true
			}
		}
	}
	return false
}

// resolvConfServersIn returns the nameserver addresses in path, in order.
func resolvConfServersIn(path string) []string {
	data, err := readFile(path)
	if err != nil {
		return nil
	}
	return parseResolvConfServers(data)
}

// parseResolvConfServers extracts nameserver addresses from resolv.conf data.
func parseResolvConfServers(data string) []string {
	var out []string
	for _, line := range strings.Split(data, "\n") {
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = line[:i]
		}
		fs := strings.Fields(line)
		if len(fs) >= 2 && fs[0] == "nameserver" {
			out = append(out, fs[1])
		}
	}
	return out
}

// isLocalStub reports whether an address is a loopback stub resolver
// (127.0.0.53/54 and anything else in 127.0.0.0/8, or ::1), i.e. a local
// forwarder rather than a real upstream server.
func isLocalStub(s string) bool {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(strings.Trim(s, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	if i := strings.Index(s, "#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ":"); i > 0 && strings.Count(s, ":") == 1 {
		s = s[:i]
	}
	if ip := net.ParseIP(s); ip != nil {
		return ip.IsLoopback()
	}
	return strings.HasPrefix(s, "127.")
}

// effectiveResolvedDNS computes the global DNS list from the main
// resolved.conf and drop-in contents (in the order systemd reads them:
// usr, local, etc, sorted by file name). An empty DNS= clears the list; a
// non-empty one appends. Entries that are not IP addresses (DoT hostnames)
// and loopback stubs are skipped. Files that cannot be read are ignored.
func effectiveResolvedDNS(files []string) []string {
	var cur []string
	for _, f := range files {
		inResolve := false
		for _, line := range strings.Split(f, "\n") {
			ls := strings.TrimSpace(line)
			if ls == "" || ls[0] == '#' || ls[0] == ';' {
				continue
			}
			if strings.HasPrefix(ls, "[") && strings.HasSuffix(ls, "]") {
				inResolve = strings.EqualFold(strings.Trim(ls, "[] "), "Resolve")
				continue
			}
			if !inResolve {
				continue
			}
			k, v, ok := strings.Cut(ls, "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(k), "DNS") {
				continue
			}
			v = strings.TrimSpace(v)
			if v == "" {
				cur = nil
				continue
			}
			for _, tok := range strings.Fields(v) {
				if ip := resolvectlTokenToIP(tok); ip != "" && !isLocalStub(ip) {
					cur = append(cur, ip)
				}
			}
		}
	}
	return cur
}

// firstYamlNameserver returns the first address under nameservers: in YAML.
func firstYamlNameserver(data string) string {
	inNS := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "nameservers:") {
			inNS = true
			continue
		}
		if !inNS {
			continue
		}
		if strings.HasPrefix(ls, "addresses:") {
			rest := strings.Trim(strings.TrimSpace(strings.TrimPrefix(ls, "addresses:")), "[]")
			if fs := strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == ' ' }); len(fs) > 0 {
				return strings.Trim(strings.TrimSpace(fs[0]), `"'`)
			}
			continue
		}
		if ls == "" || !strings.HasPrefix(line, " ") {
			inNS = false
			continue
		}
		if strings.HasPrefix(ls, "- ") {
			return strings.Trim(strings.TrimSpace(ls[2:]), `"'`)
		}
	}
	return ""
}

// yamlListItems parses a simple `netplan get` list output ("- 1.1.1.1" lines)
// into its trimmed values; "null" and empty output yield nil.
func yamlListItems(out string) []string {
	var items []string
	for _, line := range strings.Split(out, "\n") {
		ls := strings.TrimSpace(line)
		if ls == "" || ls == "null" {
			continue
		}
		if strings.HasPrefix(ls, "- ") || ls == "-" {
			v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(ls, "-")), `"'`)
			if v != "" {
				items = append(items, v)
			}
		}
	}
	return items
}

// unquoteYAML strips matching single or double quotes from a YAML scalar.
func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

// netplanSSIDKeys parses the keys of `netplan get wifis.<iface>.access-points`
// (a YAML mapping whose keys are the SSIDs), returning the bare SSID names in
// order. Keys look like `"My WiFi":`, `"OtherNet": {}` or `MyNet:`; nested
// keys of an access point entry (auth, password, ...) are skipped. Both the
// header-less output of `netplan get <interface>.access-points` and a full
// interface block (with "access-points:" nested under the interface) are
// accepted.
func netplanSSIDKeys(out string) []string {
	lines := strings.Split(out, "\n")
	apIndent := -1
	startAt := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "access-points:" {
			apIndent = len(line) - len(strings.TrimLeft(line, " \t"))
			startAt = i + 1
			break
		}
	}
	var keys []string
	childIndent := -1
	for _, line := range lines[startAt:] {
		ls := strings.TrimSpace(line)
		if ls == "" || ls[0] == '#' {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if apIndent >= 0 && indent <= apIndent {
			break // left the access-points block
		}
		if childIndent < 0 {
			if apIndent < 0 {
				// Header-less output: the first key's indent is the child
				// indent and everything shallower/equal ends the block.
				apIndent = indent - 1
			}
			childIndent = indent
		}
		if indent != childIndent {
			continue // nested value of an access point entry
		}
		key := ls
		if i := strings.LastIndex(ls, ":"); i >= 0 {
			key = ls[:i]
		}
		key = unquoteYAML(key)
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// yamlQuote renders a string as a YAML double-quoted scalar.
func yamlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
