package core

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestIniUnset(t *testing.T) {
	if _, err := iniUnset(filepath.Join(t.TempDir(), "does-not-exist.ini"), "global", "index-url"); err == nil {
		t.Fatal("expected error for missing file")
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "pip.conf")
	writeFile(p, "[global]\nindex-url = https://x\nother = 1\n[install]\nindex-url = https://y\n")
	out, err := iniUnset(p, "global", "index-url")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "https://x") {
		t.Fatalf("key not removed:\n%s", out)
	}
	if !strings.Contains(out, "other = 1") || !strings.Contains(out, "https://y") {
		t.Fatalf("unrelated lines lost:\n%s", out)
	}

	// persist, then the key is gone
	writeFile(p, out)
	if _, err := iniUnset(p, "global", "index-url"); err == nil {
		t.Fatal("expected error when key already gone")
	}
}

func TestRemoveTomlSections(t *testing.T) {
	data := "[source.crates-io]\nreplace-with = \"mirror\"\n\n[source.mirror]\nregistry = \"sparse+https://x\"\n\n[build]\njobs = 4\n"
	out := removeTomlSections(data, "[source.crates-io]", "[source.mirror]")
	if strings.Contains(out, "mirror") {
		t.Fatalf("sections not removed:\n%s", out)
	}
	if !strings.Contains(out, "jobs = 4") {
		t.Fatalf("unrelated section lost:\n%s", out)
	}
}

func TestToolsHaveUnset(t *testing.T) {
	for _, tl := range Tools() {
		if tl.Unset == nil {
			t.Fatalf("tool %s has no Unset", tl.Name)
		}
	}
}
