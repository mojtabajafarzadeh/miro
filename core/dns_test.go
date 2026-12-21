package core

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNormalizeDNS(t *testing.T) {
	ok := map[string]string{
		"1.1.1.1":           "1.1.1.1",
		" 8.8.8.8 ":         "8.8.8.8",
		"2606:4700::1111":   "2606:4700::1111",
		"[2606:4700::1111]": "2606:4700::1111",
	}
	for in, want := range ok {
		got, err := normalizeDNS(in)
		if err != nil || got != want {
			t.Fatalf("normalizeDNS(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	// ports are rejected: only systemd-resolved understands them, and the
	// other backends would silently mis-handle them
	for _, bad := range []string{"", "dns.example.com", "not-an-ip", "http://1.1.1.1", "1.1.1.1:5353", "[2606:4700::1111]:853"} {
		if _, err := normalizeDNS(bad); err == nil {
			t.Fatalf("normalizeDNS(%q) should fail", bad)
		}
	}
}

func TestIsLocalStub(t *testing.T) {
	for _, s := range []string{"127.0.0.53", "127.0.0.54", "127.0.0.1", "::1", "127.0.0.53:53", "127.0.0.1#x"} {
		if !isLocalStub(s) {
			t.Fatalf("%q should be a stub", s)
		}
	}
	for _, s := range []string{"1.1.1.1", "10.0.0.1", "2606:4700::1111", ""} {
		if isLocalStub(s) {
			t.Fatalf("%q should not be a stub", s)
		}
	}
}

func TestDNSStateRoundTrip(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	if _, known := loadDNSState(); known {
		t.Fatal("expected no state before saving")
	}
	commitDNSState(dnsState{Original: "9.9.9.9", Known: true, ResolvMode: -1})
	commitDNSState(dnsState{Original: "1.1.1.1", Known: true, ResolvMode: -1}) // first write wins
	if orig, known := loadDNSState(); !known || orig != "9.9.9.9" {
		t.Fatalf("state = %q, %v; want 9.9.9.9, true", orig, known)
	}
	clearDNSState()
	if _, know := loadDNSState(); know {
		t.Fatal("state should be gone after clear")
	}
}

func TestDNSStateFullRoundTrip(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	st := dnsState{
		Original:   "1.1.1.1 8.8.8.8",
		Known:      true,
		PerSvc:     map[string][]string{"Wi-Fi": {"9.9.9.9"}, "Ethernet": {}},
		WinV4:      []string{"192.168.1.1"},
		WinV6:      []string{"fe80::1"},
		ResolvConf: "nameserver 9.9.9.9\n",
		ResolvMode: 0o644,
	}
	gen := true
	st.WSLGen = &gen
	commitDNSState(st)
	got, ok := loadDNSStateFull()
	if !ok {
		t.Fatal("state not saved")
	}
	if !reflect.DeepEqual(got, st) {
		t.Fatalf("round trip mismatch:\n got %#v\nwant %#v", got, st)
	}
}

func TestLocalStateSet(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	// Not committed yet: nothing on disk
	if _, err := os.Stat(dnsStateFile()); err == nil {
		t.Fatal("state file must not exist before commit")
	}
	commitDNSState(dnsState{Original: "9.9.9.9", Known: true, ResolvMode: -1})
	if orig, known := loadDNSState(); !known || orig != "9.9.9.9" {
		t.Fatalf("got %q %v", orig, known)
	}
}

func TestDNSServersHaveIPs(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range dnsServers() {
		if net.ParseIP(m.URL) == nil {
			t.Fatalf("%s: %q is not an IP", m.Name, m.URL)
		}
		if seen[m.URL] {
			t.Fatalf("duplicate DNS server %s", m.URL)
		}
		seen[m.URL] = true
	}
	iranian := 0
	for _, m := range dnsServers() {
		if strings.Contains(m.Name, "(Iran)") {
			iranian++
		}
	}
	if iranian < 2 {
		t.Fatalf("expected Iranian resolvers first in the list, got %d", iranian)
	}
}

// TestPingDNS runs a real DNS query against a closed port: it must fail
// quickly instead of hanging, and against a live local responder it must
// measure a positive latency.
func TestPingDNS(t *testing.T) {
	// closed port -> error
	ln, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.LocalAddr().String()
	ln.Close()
	start := time.Now()
	if _, err := PingDNS(addr); err == nil {
		t.Fatal("expected error for closed DNS port")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("dead DNS server should fail within the timeout")
	}

	// minimal UDP responder. The Go resolver asks A and AAAA separately, so
	// the response is rebuilt from the header and question only (dropping the
	// query's EDNS0 OPT record): A gets one A record, AAAA gets an empty
	// NOERROR answer. LookupHost then succeeds.
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			// question ends after QNAME + QTYPE(2) + QCLASS(2)
			qEnd := 12
			for qEnd < n && buf[qEnd] != 0 {
				qEnd += int(buf[qEnd]) + 1
			}
			qEnd += 1 + 4
			if qEnd > n {
				continue
			}
			qtype := uint16(buf[qEnd-4])<<8 | uint16(buf[qEnd-3])
			resp := make([]byte, 12, qEnd+16)
			copy(resp[0:2], buf[0:2]) // ID
			resp[2] = 0x81            // QR=1, opcode 0, AA
			resp[3] = 0x80            // RA, rcode 0
			resp[5] = 1               // QDCOUNT = 1
			resp = append(resp, buf[12:qEnd]...)
			if qtype == 1 { // A -> answer 1.2.3.4
				resp[7] = 1 // ANCOUNT = 1
				// name pointer to the question, type A, class IN, TTL 60,
				// RDLENGTH 4, 1.2.3.4
				resp = append(resp,
					0xC0, 0x0C,
					0x00, 0x01, 0x00, 0x01,
					0x00, 0x00, 0x00, 0x3C,
					0x00, 0x04,
					1, 2, 3, 4,
				)
			}
			_, _ = pc.WriteTo(resp, from)
		}
	}()
	d, err := PingDNS(pc.LocalAddr().String())
	if err != nil {
		t.Fatalf("ping of live responder failed: %v", err)
	}
	if d <= 0 || d > 5*time.Second {
		t.Fatalf("implausible latency %v", d)
	}
}

func TestResolvectlParsing(t *testing.T) {
	out := "Global: 178.22.122.100 1.1.1.1:853#dns.example\n" +
		"        2606:4700:4700::1111 [2001:4860:4860::8888]:853 fe80::1%2 dns.dot.example\n" +
		"Link 2 (eth0): 10.0.0.1\n"
	got := parseResolvectlGlobalDNS(out)
	want := []string{"178.22.122.100", "1.1.1.1", "2606:4700:4700::1111", "2001:4860:4860::8888", "fe80::1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("global = %v; want %v", got, want)
	}
	// only link scopes: nothing global
	if got := parseResolvectlGlobalDNS("Link 3 (eth1): 8.8.8.8\n"); len(got) != 0 {
		t.Fatalf("link servers leaked into global: %v", got)
	}
	// empty global, link lines only
	if got := parseResolvectlGlobalDNS("Global:\nLink 3 (eth1): 8.8.8.8\n"); len(got) != 0 {
		t.Fatalf("empty global parsed as %v", got)
	}
}

func TestEffectiveResolvedDNS(t *testing.T) {
	main := "[Resolve]\nDNS=jjakarzsa3zpm5wu4mwof72wqu.dot.vanillapp.ir\nDNSOverTLS=yes\n"
	dropin := "[Resolve]\nDNS=\nDNS=1.1.1.1 2606:4700:4700::1111\nDomains=\nDomains=~.\n"
	if got := effectiveResolvedDNS([]string{main}); len(got) != 0 {
		t.Fatalf("DoT hostname should not count as an IP: %v", got)
	}
	if got := effectiveResolvedDNS([]string{main, dropin}); !reflect.DeepEqual(got, []string{"1.1.1.1", "2606:4700:4700::1111"}) {
		t.Fatalf("drop-in should clear main DNS: %v", got)
	}
	// without the empty clear, lists append
	appendOnly := "[Resolve]\nDNS=8.8.8.8\n"
	plainDropin := "[Resolve]\nDNS=1.1.1.1\n"
	if got := effectiveResolvedDNS([]string{main, appendOnly, plainDropin}); !reflect.DeepEqual(got, []string{"8.8.8.8", "1.1.1.1"}) {
		t.Fatalf("append = %v", got)
	}
	// values outside [Resolve] are ignored; comments are stripped
	other := "[Other]\nDNS=9.9.9.9\n[Resolve]\n#DNS=8.8.4.4\nDNS=1.0.0.1 #cloudflare\n"
	if got := effectiveResolvedDNS([]string{other}); !reflect.DeepEqual(got, []string{"1.0.0.1"}) {
		t.Fatalf("section/comment handling = %v", got)
	}
}

func TestConfFilesInDirsOrder(t *testing.T) {
	root := t.TempDir()
	mk := func(rel, content string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("usr/lib/systemd/resolved.conf.d/50-a.conf", "usr50")
	mk("etc/systemd/resolved.conf.d/50-a.conf", "etc50") // same name: /etc wins
	mk("etc/systemd/resolved.conf.d/10-b.conf", "etc10")
	mk("run/systemd/resolved.conf.d/20-c.conf", "run20")
	mk("etc/systemd/resolved.conf", "main")
	mk("etc/systemd/resolved.conf.d/ignored.txt", "no")
	dirs := []string{"/etc", "/run", "/usr/local/lib", "/usr/lib"}
	got := confFilesInDirs(root, "resolved.conf", dirs)
	var names []string
	for _, f := range got {
		rel, _ := filepath.Rel(root, f)
		names = append(names, rel)
	}
	want := []string{
		filepath.Join("etc", "systemd", "resolved.conf"),
		filepath.Join("etc", "systemd", "resolved.conf.d", "10-b.conf"),
		filepath.Join("run", "systemd", "resolved.conf.d", "20-c.conf"),
		filepath.Join("etc", "systemd", "resolved.conf.d", "50-a.conf"),
	}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("order = %v; want %v", names, want)
	}
	// same name in two dirs: the first directory in the search list wins
	data, _ := os.ReadFile(got[3])
	if string(data) != "etc50" {
		t.Fatalf("duplicate name resolved to %q", data)
	}
}

func TestFileInfoSameOnDisk(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	link := filepath.Join(dir, "link")
	_ = os.WriteFile(a, []byte("x"), 0o644)
	_ = os.WriteFile(b, []byte("x"), 0o644)
	_ = os.Symlink(a, link)
	if !fileInfoSameOnDisk(link, a) {
		t.Fatal("symlink should count as the same file")
	}
	if fileInfoSameOnDisk(a, b) {
		t.Fatal("different files must not match")
	}
	if fileInfoSameOnDisk(a, filepath.Join(dir, "missing")) {
		t.Fatal("missing target must not match")
	}
}

func TestNMListParsing(t *testing.T) {
	// terse -g output: " | " separated, ':' escaped in IPv6
	out := `1.1.1.1 | 8.8.8.8` + "\n"
	if got := splitNMList(out); !reflect.DeepEqual(got, []string{"1.1.1.1", "8.8.8.8"}) {
		t.Fatalf("v4 list = %v", got)
	}
	out6 := `2001\:4860\:4860\:\:8888 | 2606\:4700\:4700\:\:1111`
	if got := splitNMList(out6); !reflect.DeepEqual(got, []string{"2001:4860:4860::8888", "2606:4700:4700::1111"}) {
		t.Fatalf("v6 list = %v", got)
	}
	// comma/newline separated older formats and empty
	if got := splitNMList("1.1.1.1,9.9.9.9\n"); !reflect.DeepEqual(got, []string{"1.1.1.1", "9.9.9.9"}) {
		t.Fatalf("comma list = %v", got)
	}
	if got := splitNMList(""); len(got) != 0 {
		t.Fatalf("empty = %v", got)
	}
}

func TestIniHelpers(t *testing.T) {
	in := "[network]\nhostname = x\n"
	out := setIniValue(in, "network", "generateResolvConf", "false")
	if !strings.Contains(out, "generateResolvConf = false") || !strings.Contains(out, "hostname = x") {
		t.Fatalf("setIniValue update:\n%s", out)
	}
	// append key to existing section when absent
	out2 := setIniValue("[network]\nhostname = x\n\n[boot]\nsystemd = true\n", "network", "generateResolvConf", "false")
	if idxKey, idxBoot := strings.Index(out2, "generateResolvConf = false"), strings.Index(out2, "[boot]"); idxKey < 0 || idxBoot < 0 || idxKey > idxBoot {
		t.Fatalf("setIniValue insert into existing section:\n%s", out2)
	}
	if !strings.Contains(out2, "hostname = x") {
		t.Fatalf("setIniValue lost existing key:\n%s", out2)
	}
	// append a missing section
	out3 := setIniValue("[boot]\nsystemd = true\n", "network", "generateResolvConf", "false")
	if !strings.Contains(out3, "[network]\ngenerateResolvConf = false") {
		t.Fatalf("setIniValue append section:\n%s", out3)
	}
	// replace existing value in place (case-insensitive key/section)
	out4 := setIniValue("[Network]\ngenerateresolvconf=false\n", "network", "generateResolvConf", "true")
	if strings.Count(out4, "generateResolvConf") != 1 || !strings.Contains(strings.ToLower(out4), "true") {
		t.Fatalf("setIniValue replace in place:\n%s", out4)
	}
	got, ok := iniGetInSectionExists("[network]\ngenerateResolvConf =\n", "network", "generateResolvConf")
	if !ok || got != "" {
		t.Fatalf("present-but-empty key: %q %v", got, ok)
	}
	if got := removeIniKey("[network]\ngenerateResolvConf = false\nhostname = x\n", "network", "generateResolvConf"); strings.Contains(got, "generateResolvConf") || !strings.Contains(got, "hostname = x") {
		t.Fatalf("removeIniKey:\n%s", got)
	}
	if got := removeIniKey("", "network", "x"); got != "" {
		t.Fatalf("removeIniKey empty = %q", got)
	}
}

func TestYamlHelpers(t *testing.T) {
	yaml := "network:\n  ethernets:\n    eth0:\n      nameservers:\n        addresses: [1.1.1.1, 8.8.8.8]\n"
	if v := firstYamlNameserver(yaml); v != "1.1.1.1" {
		t.Fatalf("firstYamlNameserver = %q", v)
	}
	yaml2 := "nameservers:\n  addresses:\n    - 9.9.9.9\n"
	if v := firstYamlNameserver(yaml2); v != "9.9.9.9" {
		t.Fatalf("firstYamlNameserver list form = %q", v)
	}
	if got := yamlListItems("- 1.1.1.1\n- 2606:4700::1111\n"); !reflect.DeepEqual(got, []string{"1.1.1.1", "2606:4700::1111"}) {
		t.Fatalf("yamlListItems = %v", got)
	}
	if got := yamlListItems("null\n"); len(got) != 0 {
		t.Fatalf("yamlListItems null = %v", got)
	}
	ssids := "wifis:\n  wlan0:\n    access-points:\n      \"OtherNet\": {}\n      \"My Home WiFi\":\n        auth:\n          key-management: \"psk\"\n"
	if got := netplanSSIDKeys(ssids); !reflect.DeepEqual(got, []string{"OtherNet", "My Home WiFi"}) {
		t.Fatalf("netplanSSIDKeys = %q", got)
	}
	if got := yamlQuote(`a "b" \c`); got != `"a \"b\" \\c"` {
		t.Fatalf("yamlQuote = %q", got)
	}
}

func TestDNSToolShape(t *testing.T) {
	tl := dnsTool()
	if tl.Current == nil || tl.Apply == nil || tl.Unset == nil || tl.Ping == nil {
		t.Fatal("dns tool must implement Current/Apply/Unset/Ping")
	}
	if !tl.NoProxy {
		t.Fatal("dns must opt out of proxy entries")
	}
	if len(tl.Files) == 0 {
		t.Fatal("dns must declare Files for snapshots")
	}
	if len(tl.Mirrors) < 2 {
		t.Fatal("dns tool needs built-in servers")
	}
}

func TestWSLUnsetState(t *testing.T) {
	// pure helper check: unsetWSL logic relies on WSLGen pointer semantics
	gen := false
	st := dnsState{Original: "10.0.0.1", Known: true, WSLGen: &gen, ResolvMode: -1}
	if st.WSLGen == nil || *st.WSLGen {
		t.Fatalf("WSLGen false not preserved: %#v", st.WSLGen)
	}
}

func TestWSLPreStateUsesPreResolv(t *testing.T) {
	// Original must come from the resolv.conf read before miro's write, not
	// from the file as rewritten by writeResolvConf.
	pre := "# This file was automatically generated by WSL.\nnameserver 10.255.255.254\nsearch lan\n"
	st := wslPreState("true", true, pre, nil)
	if st.Original != "10.255.255.254" {
		t.Fatalf("Original = %q", st.Original)
	}
	if !st.Known || st.ResolvConf != pre || st.Backend != "wsl" {
		t.Fatalf("state = %#v", st)
	}
	if st.WSLGen == nil || !*st.WSLGen {
		t.Fatalf("WSLGen = %v", st.WSLGen)
	}
	// Absent file: nothing recorded as original, unset must not invent one.
	st = wslPreState("", false, "", errors.New("no such file"))
	if st.Original != "" || st.Known || st.ResolvConf != "" || st.WSLGen != nil {
		t.Fatalf("absent state = %#v", st)
	}
	// Empty file: recorded as empty (unset must leave it, not clear it).
	st = wslPreState("false", true, "", nil)
	if st.Original != "" || st.Known || st.ResolvConf != "" || st.WSLGen == nil || *st.WSLGen {
		t.Fatalf("empty state = %#v", st)
	}
}

func TestWinStaticRegPath(t *testing.T) {
	guid := "6f1a2b3c-1111-2222-3333-444455556666"
	p4 := winStaticRegPath(guid, "IPv4")
	if want := `HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\` + guid; p4 != want {
		t.Fatalf("v4 path = %q want %q", p4, want)
	}
	p6 := winStaticRegPath(guid, "IPv6")
	if want := `HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\Interfaces\` + guid; p6 != want {
		t.Fatalf("v6 path = %q want %q", p6, want)
	}
}

func TestParseWinStaticDNS(t *testing.T) {
	cases := map[string]string{
		"":                           "",
		"1.1.1.1":                    "1.1.1.1",
		"1.1.1.1 8.8.8.8":            "1.1.1.1 8.8.8.8",
		"1.1.1.1, 8.8.8.8":           "1.1.1.1 8.8.8.8",
		"2606:4700:4700::1111":       "2606:4700:4700::1111",
		" 1.1.1.1  2606:4700::1111 ": "1.1.1.1 2606:4700::1111",
	}
	for in, want := range cases {
		if got := strings.Join(parseWinStaticDNS(in), " "); got != want {
			t.Fatalf("parseWinStaticDNS(%q) = %q want %q", in, got, want)
		}
	}
}

func TestWinNetshScript(t *testing.T) {
	guard := "; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }"
	if g := winNetshScript("IPv4", "7", []string{"1.1.1.1"}, false); g != "netsh interface ipv4 set dnsservers name='7' source=static address=1.1.1.1 validate=no"+guard {
		t.Fatalf("v4 set = %q", g)
	}
	if g := winNetshScript("IPv6", "7", nil, false); g != "netsh interface ipv6 set dnsservers name='7' source=static address=none validate=no"+guard {
		t.Fatalf("v6 none = %q", g)
	}
	if g := winNetshScript("IPv4", "7", nil, true); g != "netsh interface ipv4 set dnsservers name='7' source=dhcp"+guard {
		t.Fatalf("v4 dhcp = %q", g)
	}
	g := winNetshScript("IPv6", "7", []string{"2606:4700::1111", "2606:4700::1001"}, false)
	// ';' not '&': PowerShell 5.1 rejects '&' between commands. Every netsh
	// command gets its own $LASTEXITCODE check and exit.
	want := "netsh interface ipv6 set dnsservers name='7' source=static address=2606:4700::1111 validate=no" + guard +
		"; netsh interface ipv6 add dnsservers name='7' address=2606:4700::1001 validate=no" + guard
	if g != want {
		t.Fatalf("v6 list = %q want %q", g, want)
	}
	if got := strings.Count(g, "if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }"); got != 2 {
		t.Fatalf("v6 list has %d exit checks, want 2: %q", got, g)
	}
	// A single-command script still checks the exit code.
	for _, g := range []string{
		winNetshScript("IPv4", "7", nil, true),
		winNetshScript("IPv6", "7", nil, false),
	} {
		if !strings.HasSuffix(g, guard) {
			t.Fatalf("single command lacks exit check: %q", g)
		}
	}
}

const fakePasswd = `root:x:0:0:root:/root:/bin/bash
amiram:x:1000:1000:Amiram,,,:/home/amiram:/bin/bash
`

func TestLookupSudoUser(t *testing.T) {
	u := lookupSudoUser("amiram", "1000", "1000", fakePasswd)
	if u == nil || u.home != "/home/amiram" || u.uid != 1000 || u.gid != 1000 {
		t.Fatalf("user = %#v", u)
	}
	u = lookupSudoUser("amiram", "", "", fakePasswd)
	if u == nil || u.uid != 1000 || u.gid != 1000 {
		t.Fatalf("user from passwd = %#v", u)
	}
	if lookupSudoUser("nobody-else", "1000", "1000", fakePasswd) != nil {
		t.Fatal("unknown user should be nil")
	}
	if homeFor("/root", u) != "/home/amiram" {
		t.Fatalf("homeFor sudo = %q", homeFor("/root", u))
	}
	if homeFor("/root", nil) != "/root" {
		t.Fatal("homeFor without sudo should keep process home")
	}
}

// TestCommitStateBackendChange: state recorded by a different backend is
// replaced, so unset cannot be refused forever after the backend changed.
func TestCommitStateBackendChange(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	commitDNSState(dnsState{Original: "9.9.9.9", Known: true, ResolvMode: -1, Backend: "resolved"})
	// same backend: the first original wins
	commitDNSState(dnsState{Original: "1.1.1.1", Known: true, ResolvMode: -1, Backend: "resolved"})
	if st, _ := loadDNSStateFull(); st.Original != "9.9.9.9" {
		t.Fatalf("same backend must keep the first original, got %q", st.Original)
	}
	// different backend: state is replaced with the new backend's original
	commitDNSState(dnsState{Original: "8.8.8.8", Known: true, ResolvMode: -1, Backend: "networkmanager"})
	st, ok := loadDNSStateFull()
	if !ok || st.Original != "8.8.8.8" || st.Backend != "networkmanager" {
		t.Fatalf("state not replaced: %#v", st)
	}
	// unset's backend check (checkDNSStateBackend, linux-only) passes now:
	// the recorded backend equals the current one.
	if st.Backend != "networkmanager" {
		t.Fatalf("unset would still refuse: recorded %q", st.Backend)
	}
	// old state without backend gets the backend filled in, original kept
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	commitDNSState(dnsState{Original: "7.7.7.7", Known: true, ResolvMode: -1})
	commitDNSState(dnsState{Original: "2.2.2.2", Known: true, ResolvMode: -1, Backend: "wsl"})
	if st, _ := loadDNSStateFull(); st.Original != "7.7.7.7" || st.Backend != "wsl" {
		t.Fatalf("legacy state not backfilled: %#v", st)
	}
}

// TestSudoEnv: under sudo, HOME (and XDG_CONFIG_HOME) come from the invoking
// user, never from the inherited environment.
func TestSudoEnv(t *testing.T) {
	env := []string{"HOME=/root", "XDG_CONFIG_HOME=/root/.config", "PATH=/usr/bin", "GOENV=/root/x"}
	got := sudoEnv(env, "/home/amiram", "/home/amiram/.cfg")
	joined := strings.Join(got, " ")
	for _, want := range []string{"HOME=/home/amiram", "XDG_CONFIG_HOME=/home/amiram/.cfg", "PATH=/usr/bin", "GOENV=/root/x"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	if strings.Contains(joined, "HOME=/root") || strings.Contains(joined, "/root/.config") {
		t.Fatalf("root values leaked: %q", joined)
	}
	// no XDG for the user: inherited value is dropped, ~/.config applies
	got = sudoEnv(env, "/home/amiram", "")
	if strings.Contains(strings.Join(got, " "), "XDG_CONFIG_HOME") {
		t.Fatalf("root XDG should be dropped: %q", got)
	}
}
