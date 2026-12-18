//go:build linux

package core

import (
	"strings"
	"testing"
)

func TestSplitTerseCols(t *testing.T) {
	cols := splitTerseCols(`1.1.1.1 | 8.8.8.8:2001\:4860\:4860\:\:8888`)
	if len(cols) != 2 || cols[0] != "1.1.1.1 | 8.8.8.8" || cols[1] != `2001\:4860\:4860\:\:8888` {
		t.Fatalf("cols = %q", cols)
	}
	if cols := splitTerseCols(""); len(cols) != 1 || cols[0] != "" {
		t.Fatalf("empty = %q", cols)
	}
}

func TestNetplanContent(t *testing.T) {
	c := netplanContent("eth0", "ethernets", []string{"1.1.1.1", "2606:4700::1111"})
	for _, want := range []string{
		"  ethernets:\n    eth0:\n",
		"nameservers:\n        addresses: 1.1.1.1 \"2606:4700::1111\"\n",
		"dhcp4-overrides:\n        use-dns: false\n",
		"dhcp6-overrides:\n        use-dns: false\n",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("missing %q in:\n%s", want, c)
		}
	}
	if strings.Contains(c, "access-points") {
		t.Fatalf("ethernet content has access-points:\n%s", c)
	}
}

func TestUnescapeNMTerse(t *testing.T) {
	if got := unescapeNMTerse(`Home\: 5GHz`); got != "Home: 5GHz" {
		t.Fatalf("got %q", got)
	}
	if got := unescapeNMTerse(`a\\b`); got != `a\b` {
		t.Fatalf("got %q", got)
	}
	if got := unescapeNMTerse("Wired connection 1"); got != "Wired connection 1" {
		t.Fatalf("got %q", got)
	}
}
