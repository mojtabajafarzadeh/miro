//go:build !windows

package core

import (
	"strings"
	"testing"
)

func TestAptDeb822(t *testing.T) {
	out := aptDeb822("https://mirrors.aliyun.com/ubuntu", "noble noble-updates noble-security noble-backports", "main restricted universe multiverse")
	for _, want := range []string{
		"Types: deb",
		"URIs: https://mirrors.aliyun.com/ubuntu",
		"Suites: noble noble-updates noble-security noble-backports",
		"Components: main restricted universe multiverse",
		"Enabled: yes",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "deb-src") {
		t.Fatal("deb822 must not include deb-src (mirrors often omit it)")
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
