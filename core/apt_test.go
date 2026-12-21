//go:build linux

package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAptDeb822(t *testing.T) {
	out := aptDeb822("https://mirrors.aliyun.com/ubuntu", "noble noble-updates noble-security noble-backports", "main restricted universe multiverse", "/usr/share/keyrings/ubuntu-archive-keyring.gpg")
	for _, want := range []string{
		"Types: deb",
		"URIs: https://mirrors.aliyun.com/ubuntu",
		"Suites: noble noble-updates noble-security noble-backports",
		"Components: main restricted universe multiverse",
		"Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg",
		"Enabled: yes",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "deb-src") {
		t.Fatal("deb822 must not include deb-src (mirrors often omit it)")
	}
	// Empty Signed-By is omitted entirely (not written as an empty field).
	if out := aptDeb822("https://x/ubuntu", "noble", "main", ""); strings.Contains(out, "Signed-By") {
		t.Fatalf("empty Signed-By should be omitted:\n%s", out)
	}
}

// TestAptSignedBy covers keeping the original entries' keyring, which is what
// silences apt's "N: Missing Signed-By in the sources.list(5) entry" notice
// after miro rewrites the sources file.
func TestAptSignedBy(t *testing.T) {
	orig := "Types: deb\nURIs: http://archive.ubuntu.com/ubuntu/\nSuites: noble\nComponents: main\nSigned-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg\n"
	if got := deb822SignedBy(orig); got != "/usr/share/keyrings/ubuntu-archive-keyring.gpg" {
		t.Fatalf("deb822SignedBy = %q", got)
	}
	if got := deb822SignedBy("Types: deb\nURIs: http://x/\n"); got != "" {
		t.Fatalf("missing Signed-By should be empty, got %q", got)
	}
	// embedded keys span lines: only the first line is returned, which apt
	// treats as a key beginning; miro never rewrites that case into one line
	// (it copies the value verbatim, first line only)
	if got := aptDefaultSignedBy("ubuntu"); got != "/usr/share/keyrings/ubuntu-archive-keyring.gpg" {
		t.Fatalf("ubuntu default = %q", got)
	}
	if got := aptDefaultSignedBy("debian"); got != "/usr/share/keyrings/debian-archive-keyring.gpg" {
		t.Fatalf("debian default = %q", got)
	}
}

func TestAptSecurityMirror(t *testing.T) {
	// same-host mirrors: security == main
	if got := aptSecurityMirror("https://mirrors.aliyun.com/ubuntu", "ubuntu"); got != "https://mirrors.aliyun.com/ubuntu" {
		t.Fatalf("expected same-host security, got %q", got)
	}
	// official ubuntu -> separate security host
	if got := aptSecurityMirror("https://archive.ubuntu.com/ubuntu", "ubuntu"); got != "https://security.ubuntu.com/ubuntu" {
		t.Fatalf("expected official security, got %q", got)
	}
	// Shatel override
	if got := aptSecurityMirror("http://mirror.shatel.ir/ubuntu", "ubuntu"); got != "http://mirror.shatel.ir/ubuntu-security" {
		t.Fatalf("expected Shatel override, got %q", got)
	}
	// Liara override
	if got := aptSecurityMirror("https://linux-mirror.liara.ir/repository/ubuntu", "ubuntu"); got != "https://linux-mirror.liara.ir/repository/ubuntu-security" {
		t.Fatalf("expected Liara override, got %q", got)
	}
	// debian official
	if got := aptSecurityMirror("https://deb.debian.org/debian", "debian"); got != "https://security.debian.org/debian-security" {
		t.Fatalf("expected debian security, got %q", got)
	}
}

func TestAptSecurityMirrorOverrideMatching(t *testing.T) {
	liaraMain := "https://linux-mirror.liara.ir/repository/ubuntu"
	liaraSec := "https://linux-mirror.liara.ir/repository/ubuntu-security"
	shatelMain := "http://mirror.shatel.ir/ubuntu"
	shatelSec := "http://mirror.shatel.ir/ubuntu-security"

	for _, tc := range []struct{ main, sec string }{
		{liaraMain, liaraSec},
		{shatelMain, shatelSec},
	} {
		called := 0
		probe := func(string, string, string) bool { called++; return false }
		// Exact base and paths below it (base + "/") match the override.
		if got := aptSecurityMirrorFor(tc.main, "ubuntu", "noble", "amd64", probe); got != tc.sec {
			t.Fatalf("exact %s = %q, want %q", tc.main, got, tc.sec)
		}
		if got := aptSecurityMirrorFor(tc.main+"/extra", "ubuntu", "noble", "amd64", probe); got != tc.sec {
			t.Fatalf("subpath %s = %q, want %q", tc.main, got, tc.sec)
		}
		if called != 0 {
			t.Fatalf("plain/base-path override must not probe, called %d times", called)
		}
		// A prefix such as ubuntu-other is not the override base.
		if got := aptSecurityMirrorFor(tc.main+"-other", "ubuntu", "noble", "amd64", probe); got != tc.main+"-other" {
			t.Fatalf("sibling prefix %s = %q", tc.main, got)
		}
	}
}

func TestAptSecurityMirrorPortsProbe(t *testing.T) {
	liaraMain := "https://linux-mirror.liara.ir/repository/ubuntu"
	liaraSec := "https://linux-mirror.liara.ir/repository/ubuntu-security"
	shatelMain := "http://mirror.shatel.ir/ubuntu"
	shatelSec := "http://mirror.shatel.ir/ubuntu-security"

	for _, tc := range []struct{ main, sec string }{
		{liaraMain, liaraSec},
		{shatelMain, shatelSec},
	} {
		ports := tc.main + "-ports"
		arm64Candidate := ports + "-security"
		var calls []string
		probe := func(base, codename, arch string) bool {
			calls = append(calls, base)
			if codename != "noble" || arch != "arm64" {
				t.Fatalf("probe arguments = %q %q", codename, arch)
			}
			return false
		}
		// Neither candidate lists arm64: keep the previous security base.
		if got := aptSecurityMirrorFor(ports, "ubuntu", "noble", "arm64", probe); got != tc.sec {
			t.Fatalf("ports fallback = %q, want %q", got, tc.sec)
		}
		if len(calls) != 2 || calls[0] != arm64Candidate || calls[1] != tc.sec {
			t.Fatalf("probe candidates = %v", calls)
		}

		// The ports-specific path lists arm64: use it.
		if got := aptSecurityMirrorFor(ports, "ubuntu", "noble", "arm64", func(base, _, _ string) bool {
			return base == arm64Candidate
		}); got != arm64Candidate {
			t.Fatalf("ports-specific candidate = %q, want %q", got, arm64Candidate)
		}

		// Only the legacy security path lists arm64: use it.
		if got := aptSecurityMirrorFor(ports, "ubuntu", "noble", "arm64", func(base, _, _ string) bool {
			return base == tc.sec
		}); got != tc.sec {
			t.Fatalf("legacy security candidate = %q, want %q", got, tc.sec)
		}

		// amd64 uses the exact main override and does not probe.
		probed := false
		if got := aptSecurityMirrorFor(tc.main, "ubuntu", "noble", "amd64", func(string, string, string) bool {
			probed = true
			return true
		}); got != tc.sec || probed {
			t.Fatalf("amd64 base = %q, probed=%v", got, probed)
		}
	}
}

func TestAptReleaseHasArch(t *testing.T) {
	seen := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case seen <- r.URL.Path:
		default:
		}
		if strings.Contains(r.URL.Path, "missing") {
			w.WriteHeader(404)
			return
		}
		if strings.Contains(r.URL.Path, "other") {
			w.Write([]byte("Architectures: amd64 i386\n"))
			return
		}
		w.Write([]byte("Origin: Ubuntu\nArchitectures: amd64 arm64\nComponents: main\n"))
	}))
	defer srv.Close()
	if !aptReleaseHasArch(srv.URL+"/ubuntu", "noble", "arm64") {
		t.Fatal("Release listing arm64 should be healthy")
	}
	select {
	case got := <-seen:
		if got != "/ubuntu/dists/noble-security/Release" {
			t.Fatalf("Release path = %q", got)
		}
	default:
		t.Fatal("no Release request")
	}
	if aptReleaseHasArch(srv.URL+"/ubuntu", "noble", "riscv64") {
		t.Fatal("missing architecture must be false")
	}
	if aptReleaseHasArch(srv.URL+"/other", "noble", "arm64") {
		t.Fatal("Release without arm64 must be false")
	}
	if aptReleaseHasArch(srv.URL+"/missing", "noble", "arm64") {
		t.Fatal("HTTP 404 Release must be false")
	}
}

func TestDeb822FirstURI(t *testing.T) {
	data := "Types: deb\nURIs: https://mirror.arvancloud.ir/ubuntu/\nSuites: noble\n"
	if got := deb822FirstURI(data); got != "https://mirror.arvancloud.ir/ubuntu/" {
		t.Fatalf("expected first URI, got %q", got)
	}
	if got := deb822FirstURI("no uri here\n"); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestAptHasIranianMirrors(t *testing.T) {
	found := map[string]bool{}
	for _, m := range aptTool().Mirrors {
		found[m.Name] = true
	}
	for _, want := range []string{"ArvanCloud (Iran)", "IranServer (Iran)", "Liara-Qom (Iran)", "IUT (Iran)"} {
		if !found[want] {
			t.Fatalf("missing apt mirror %s", want)
		}
	}
}

// TestAptUnsetRestoresOriginal covers the archive/restore helpers: a
// pre-existing sources file (the distro default) must be restored, a file
// miro created from scratch must be removed, and an unmanaged file untouched.
func TestAptUnsetRestoresOriginal(t *testing.T) {
	oldDir := aptOrigDir
	aptOrigDir = t.TempDir()
	defer func() { aptOrigDir = oldDir }()

	work := t.TempDir()
	target := filepath.Join(work, "ubuntu.sources")
	original := "Types: deb\nURIs: http://archive.ubuntu.com/ubuntu\nSuites: noble noble-updates\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	// first apply archives the original once
	if err := aptArchiveOriginal(target); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(target, aptMarkerLine+"\n"+aptDeb822("https://mirrors.aliyun.com/ubuntu", "noble", "main", "")); err != nil {
		t.Fatal(err)
	}
	// second apply must not overwrite the archive with miro's own output
	if err := aptArchiveOriginal(target); err != nil {
		t.Fatal(err)
	}
	origData, err := os.ReadFile(aptOrigFile(target))
	if err != nil || string(origData) != original {
		t.Fatalf("archive wrong: %q, %v", origData, err)
	}

	msg, err := aptRestoreOriginal(target)
	if err != nil || msg == "" {
		t.Fatalf("restore failed: %q, %v", msg, err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != original {
		t.Fatalf("original not restored:\n%s", got)
	}
	if _, err := os.Stat(aptOrigFile(target)); !os.IsNotExist(err) {
		t.Fatal("archive should be cleared after restore")
	}
	// nothing left to unset
	if msg, err := aptRestoreOriginal(target); err != nil || msg != "" {
		t.Fatalf("second restore should be a no-op: %q, %v", msg, err)
	}

	// file absent before miro wrote it: unset removes it and leaves no trace
	absentTarget := filepath.Join(work, "debian.sources")
	if err := aptArchiveOriginal(absentTarget); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(absentTarget, aptMarkerLine+"\n"+aptDeb822("https://mirrors.aliyun.com/debian", "bookworm", "main", "")); err != nil {
		t.Fatal(err)
	}
	if msg, err := aptRestoreOriginal(absentTarget); err != nil || msg == "" {
		t.Fatalf("remove failed: %q, %v", msg, err)
	}
	if _, err := os.Stat(absentTarget); !os.IsNotExist(err) {
		t.Fatal("miro-created file should be removed on unset")
	}
	if _, err := os.Stat(aptAbsentFile(absentTarget)); !os.IsNotExist(err) {
		t.Fatal("absent marker should be cleared")
	}

	// unmanaged file without archive: left alone
	unmanaged := filepath.Join(work, "custom.sources")
	if err := os.WriteFile(unmanaged, []byte("Types: deb\nURIs: http://example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := aptRestoreOriginal(unmanaged); err != nil || msg != "" {
		t.Fatalf("unmanaged file must be left alone: %q, %v", msg, err)
	}
	if _, err := os.Stat(unmanaged); err != nil {
		t.Fatal("unmanaged file was touched")
	}

	// cloud-init replaced miro's file with a real one: unset must NOT clobber
	// it with the stale archive; the stale archive is dropped instead
	replaced := filepath.Join(work, "replaced.sources")
	if err := os.WriteFile(replaced, []byte("old-default\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := aptArchiveOriginal(replaced); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(replaced, aptMarkerLine+"\nmiro-content\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replaced, []byte("cloud-init generated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := aptRestoreOriginal(replaced); err != nil || msg != "" {
		t.Fatalf("must not clobber a non-miro file: %q, %v", msg, err)
	}
	if got, _ := os.ReadFile(replaced); string(got) != "cloud-init generated\n" {
		t.Fatalf("non-miro file clobbered: %q", got)
	}
	if _, err := os.Stat(aptOrigFile(replaced)); !os.IsNotExist(err) {
		t.Fatal("stale archive should have been dropped")
	}

	// after cloud-init replaced the file, the next apply archives the new file
	// (not the stale original) and unset restores it
	if err := aptArchiveOriginal(replaced); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(aptOrigFile(replaced)); string(got) != "cloud-init generated\n" {
		t.Fatalf("new original not archived: %q", got)
	}
	if err := writeFile(replaced, aptMarkerLine+"\nmiro2\n"); err != nil {
		t.Fatal(err)
	}
	if msg, err := aptRestoreOriginal(replaced); err != nil || msg == "" {
		t.Fatalf("restore failed: %q, %v", msg, err)
	}
	if got, _ := os.ReadFile(replaced); string(got) != "cloud-init generated\n" {
		t.Fatalf("restored wrong content: %q", got)
	}
}

func TestCommentDistroEntries(t *testing.T) {
	in := "deb http://archive.ubuntu.com/ubuntu noble main\n" +
		"deb http://archive.ubuntu.com/ubuntu noble-updates main\n" +
		"deb http://archive.ubuntu.com/ubuntu noble-security main # sec\n" +
		"deb [arch=amd64 signed-by=/k.gpg] http://x/ubuntu jammy main\n" +
		"deb https://deb.nodesource.com/node_24.x nodistro main\n" +
		"# deb http://already/commented noble main\n"
	out, changed := commentDistroEntries(in, "noble")
	if !changed {
		t.Fatal("expected changes")
	}
	for _, want := range []string{
		"# deb http://archive.ubuntu.com/ubuntu noble main",
		"# deb http://archive.ubuntu.com/ubuntu noble-updates main",
		"# deb http://archive.ubuntu.com/ubuntu noble-security main # sec",
		"deb https://deb.nodesource.com/node_24.x nodistro main",
	} {
		if !strings.Contains(out, want+"\n") && !strings.HasSuffix(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// other codename: options bracket skipped, suite "jammy" does not match
	out, changed = commentDistroEntries(in, "jammy")
	if !changed || !strings.Contains(out, "# deb [arch=amd64 signed-by=/k.gpg] http://x/ubuntu jammy main") {
		t.Fatalf("options bracket not handled:\n%s", out)
	}
	if !strings.Contains(out, "deb http://archive.ubuntu.com/ubuntu noble main") {
		t.Fatalf("noble entries should stay for codename jammy:\n%s", out)
	}
}

func TestCommentDistroEntriesThirdParty(t *testing.T) {
	in := "deb https://download.docker.com/linux/ubuntu jammy stable\n" +
		"deb http://apt.postgresql.org/pub/repos/apt jammy-pgdg main\n" +
		"deb http://archive.ubuntu.com/ubuntu jammy main\n" +
		"deb [arch=amd64] http://security.ubuntu.com/ubuntu jammy-security main universe\n"
	out, changed := commentDistroEntries(in, "jammy")
	if !changed {
		t.Fatal("expected the distro lines to change")
	}
	lines := strings.Split(out, "\n")
	for i, want := range []string{
		"deb https://download.docker.com/linux/ubuntu jammy stable",
		"deb http://apt.postgresql.org/pub/repos/apt jammy-pgdg main",
		"# deb http://archive.ubuntu.com/ubuntu jammy main",
		"# deb [arch=amd64] http://security.ubuntu.com/ubuntu jammy-security main universe",
	} {
		if lines[i] != want {
			t.Fatalf("line %d = %q, want %q", i, lines[i], want)
		}
	}

	cases := []struct {
		line     string
		codename string
		want     bool
	}{
		{"deb http://archive.ubuntu.com/ubuntu jammy main", "jammy", true},
		{"deb http://archive.ubuntu.com/ubuntu/jammy main", "jammy", false},
		{"deb http://archive.ubuntu.com/ubuntu/ jammy main", "jammy", true},
		{"deb HTTP://ARCHIVE.UBUNTU.COM/UBUNTU/ jammy main", "jammy", true},
		{"deb http://archive.ubuntu.com/ubuntu JAMMY main", "jammy", false}, // suite is case-sensitive
		{"deb http://archive.ubuntu.com/ubuntu-ports jammy main restricted universe multiverse", "jammy", true},
		{"deb http://archive.ubuntu.com/ubuntu jammy/updates main", "jammy", true},
		{"deb http://archive.ubuntu.com/ubuntu jammy-proposed main", "jammy", true},
		{"deb http://archive.ubuntu.com/ubuntu jammy-other main", "jammy", false},
		{"deb http://archive.ubuntu.com/ubuntu jammy custom", "jammy", false},
		{"deb http://archive.ubuntu.com/ubuntu jammy main custom", "jammy", false},
		{"deb http://deb.debian.org/debian bookworm main contrib non-free non-free-firmware", "bookworm", true},
		{"deb http://deb.debian.org/debian bookworm main non-free-firmware", "bookworm", true},
		{"deb http://deb.debian.org/debian bookworm main universe", "bookworm", false},
		{"deb http://deb.debian.org/debian-security bookworm-security main", "bookworm", true},
		{"deb http://example.com/ubuntu jammy main", "jammy", true},
		{"deb http://example.com/ubuntu-foo jammy main", "jammy", false},
		{"deb-src http://archive.ubuntu.com/ubuntu jammy main", "jammy", true},
		{"deb http://archive.ubuntu.com/ubuntu jammy", "jammy", false},
	}
	for _, tc := range cases {
		_, got := commentDistroEntries(tc.line, tc.codename)
		if got != tc.want {
			t.Errorf("commentDistroEntries(%q, %q) = %v, want %v", tc.line, tc.codename, got, tc.want)
		}
	}
}

func TestAptDisableOldSourcesRoundTrip(t *testing.T) {
	oldDir, oldList := aptOrigDir, aptSourcesList
	aptOrigDir = t.TempDir()
	aptSourcesList = filepath.Join(t.TempDir(), "sources.list")
	defer func() { aptOrigDir, aptSourcesList = oldDir, oldList }()

	original := "deb https://download.docker.com/linux/ubuntu jammy stable\n" +
		"deb http://apt.postgresql.org/pub/repos/apt jammy-pgdg main\n" +
		"deb http://archive.ubuntu.com/ubuntu jammy main\n" +
		"deb [arch=amd64] http://security.ubuntu.com/ubuntu jammy-security main universe\n"
	if err := os.WriteFile(aptSourcesList, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := aptDisableOldSources("jammy")
	if err != nil || !changed {
		t.Fatalf("disable: %v, changed=%v", err, changed)
	}
	data, err := os.ReadFile(aptSourcesList)
	if err != nil {
		t.Fatal(err)
	}
	want := aptMarkerLine + "\n" +
		"deb https://download.docker.com/linux/ubuntu jammy stable\n" +
		"deb http://apt.postgresql.org/pub/repos/apt jammy-pgdg main\n" +
		"# deb http://archive.ubuntu.com/ubuntu jammy main\n" +
		"# deb [arch=amd64] http://security.ubuntu.com/ubuntu jammy-security main universe\n"
	if string(data) != want {
		t.Fatalf("disabled file:\n%s\nwant:\n%s", data, want)
	}
	msg, err := aptRestoreOriginal(aptSourcesList)
	if err != nil || msg == "" {
		t.Fatalf("restore: %q, %v", msg, err)
	}
	got, _ := os.ReadFile(aptSourcesList)
	if string(got) != original {
		t.Fatalf("restored file is not byte-for-byte the original:\n%q", got)
	}
}

func TestAptProbeURL(t *testing.T) {
	if got := aptProbeURLFor("https://mirror.example/ubuntu/", "ubuntu", "noble", "amd64"); got != "https://mirror.example/ubuntu/dists/noble/Release" {
		t.Fatalf("amd64 probe = %q", got)
	}
	if got := aptProbeURLFor("https://mirror.example/ubuntu/", "ubuntu", "noble", "arm64"); got != "https://mirror.example/ubuntu-ports/dists/noble/Release" {
		t.Fatalf("arm64 probe = %q", got)
	}
	if got := aptProbeURLFor("https://mirror.example/ubuntu", "debian", "bookworm", "arm64"); got != "https://mirror.example/debian/dists/bookworm/Release" {
		t.Fatalf("debian probe = %q", got)
	}

	seen := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case seen <- r.URL.Path:
		default:
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	probe := aptProbeURLFor(srv.URL+"/ubuntu", "ubuntu", "noble", "arm64")
	if _, err := pingURL(probe, func(status int, _ []byte) bool { return probeHealthy("apt", status) }); err != nil {
		t.Fatalf("apt probe failed: %v", err)
	}
	select {
	case got := <-seen:
		if got != "/ubuntu-ports/dists/noble/Release" {
			t.Fatalf("apt probe path = %q", got)
		}
	default:
		t.Fatal("apt probe sent no request")
	}
}

func TestAptArchBase(t *testing.T) {
	base := "https://mirror.example/ubuntu"
	got := aptArchBase(base)
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "386" {
		if got != base {
			t.Fatalf("x86 should keep %q, got %q", base, got)
		}
		return
	}
	if got != base+"-ports" {
		t.Fatalf("non-x86 should use ports, got %q", got)
	}
}

func TestKnownMirrorLabel(t *testing.T) {
	// most specific pattern wins, deterministically
	if got := knownMirrorLabel("http://mirrors.aliyun.com/ubuntu/"); got != "https://mirrors.aliyun.com/ubuntu/" {
		t.Fatalf("got %q", got)
	}
	if got := knownMirrorLabel("http://mirrors.aliyun.com/pypi/"); got != "https://mirrors.aliyun.com" {
		t.Fatalf("got %q", got)
	}
	if got := knownMirrorLabel("http://unknown.example/x"); got != "" {
		t.Fatalf("unknown should be empty, got %q", got)
	}
}
