package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tmp(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	return p
}

func TestIniSetNew(t *testing.T) {
	p := tmp(t, "pip.conf")
	if err := iniSet(p, "global", "index-url", "https://x/simple"); err != nil {
		t.Fatal(err)
	}
	v, err := iniGet(p, "global", "index-url")
	if err != nil || v != "https://x/simple" {
		t.Fatalf("got %q err %v", v, err)
	}
}

func TestIniSetPreserve(t *testing.T) {
	p := tmp(t, "pip.conf")
	os.WriteFile(p, []byte("[global]\ntrusted-host = foo\n"), 0o644)
	if err := iniSet(p, "global", "index-url", "https://y/simple"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	s := string(data)
	if !strings.Contains(s, "trusted-host = foo") || !strings.Contains(s, "index-url = https://y/simple") {
		t.Fatalf("bad merge:\n%s", s)
	}
	// set again replaces
	iniSet(p, "global", "index-url", "https://z/simple")
	data, _ = os.ReadFile(p)
	if strings.Count(string(data), "index-url") != 1 {
		t.Fatalf("duplicate index-url:\n%s", data)
	}
}

func TestReplaceToml(t *testing.T) {
	orig := "[build]\njobs = 2\n[source.crates-io]\nreplace-with = \"old\"\n"
	repl := map[string]string{
		"[source.crates-io]": "replace-with = \"mirror\"",
		"[source.mirror]":    "registry = \"sparse+https://x/\"",
	}
	out := replaceTomlSections(orig, repl)
	if !strings.Contains(out, "[build]") || !strings.Contains(out, "jobs = 2") {
		t.Fatalf("lost build section:\n%s", out)
	}
	if !strings.Contains(out, "replace-with = \"mirror\"") || !strings.Contains(out, "registry = \"sparse+https://x/\"") {
		t.Fatalf("missing mirror sections:\n%s", out)
	}
	if strings.Contains(out, "\"old\"") {
		t.Fatalf("old value not replaced:\n%s", out)
	}
}

func TestDockerJSON(t *testing.T) {
	p := tmp(t, "daemon.json")
	os.WriteFile(p, []byte(`{"registry-mirrors":["https://old"]}`), 0o644)
	var m map[string]any
	if err := readJSON(p, &m); err != nil {
		t.Fatal(err)
	}
	m["registry-mirrors"] = []string{"https://new"}
	if err := writeJSON(p, m); err != nil {
		t.Fatal(err)
	}
	var m2 map[string]any
	readJSON(p, &m2)
	arr := m2["registry-mirrors"].([]any)
	if arr[0].(string) != "https://new" {
		t.Fatalf("unexpected %v", arr)
	}
}

func TestDistroInfo(t *testing.T) {
	id, cn := distroInfo()
	_ = id
	_ = cn
}
