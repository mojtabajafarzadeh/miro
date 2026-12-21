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

// distroInfo now lives with the apt code (apt_linux.go, linux only).

// TestTomlSectionValue covers reading a quoted key with a trailing comment.
func TestTomlSectionValue(t *testing.T) {
	data := "[install]\nregistry = \"https://r.example\" # corp\nother = 1\n[tool]\nregistry = \"https://wrong\"\n"
	if v, ok := tomlSectionValue(data, "[install]", "registry"); !ok || v != "https://r.example" {
		t.Fatalf("got %q, %v", v, ok)
	}
	if _, ok := tomlSectionValue(data, "[install]", "missing"); ok {
		t.Fatal("missing key should not be found")
	}
	if _, ok := tomlSectionValue(data, "[nope]", "registry"); ok {
		t.Fatal("wrong section should not match")
	}
	if v := tomlValue("'literal'"); v != "literal" {
		t.Fatalf("literal = %q", v)
	}
	if v := tomlValue("42 # answer"); v != "42" {
		t.Fatalf("bare with comment = %q", v)
	}
}

// TestTomlHelpersHandleArrayTables: [[index]] headers are section boundaries,
// not part of the preceding [install] body.
func TestTomlHelpersHandleArrayTables(t *testing.T) {
	data := "[install]\nexact = true\n\n[[index]]\nname = \"a\"\n"
	out := setTomlKeyInSection(data, "[install]", "registry", `"https://r"`)
	if !strings.Contains(out, "[[index]]\nname = \"a\"") {
		t.Fatalf("array table body lost:\n%s", out)
	}
	i := strings.Index(out, "[install]")
	j := strings.Index(out, "[[index]]")
	if !strings.Contains(out[i:j], `registry = "https://r"`) {
		t.Fatalf("registry not inside [install]:\n%s", out)
	}
	if _, blank := tomlSectionState("[install]\n# only a comment\n", "[install]"); blank {
		t.Fatal("comment-only section must count as content (comments are kept)")
	}
	if _, blank := tomlSectionState("[install]\n\n", "[install]"); !blank {
		t.Fatal("section with only blank lines should be blank")
	}
	if _, empty := tomlSectionState("[install]\nregistry = \"x\"\n", "[install]"); empty {
		t.Fatal("section with a key is not empty")
	}
}

// TestUvSetKeepsTail: inserting a missing top-level key before the first
// section must not drop the sections after it.
func TestUvSetKeepsTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "uv.toml")
	in := "[pip]\nindex-url = \"https://pip\"\n\n[[index]]\nname = \"a\"\nurl = \"https://a\"\n"
	if err := os.WriteFile(p, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := uvTomlSet(p, "index-url", "https://new"); err != nil {
		t.Fatal(err)
	}
	data, _ := readFile(p)
	if !strings.HasPrefix(data, `index-url = "https://new"`) {
		t.Fatalf("key not at top:\n%s", data)
	}
	for _, want := range []string{"[pip]", `index-url = "https://pip"`, "[[index]]", `url = "https://a"`} {
		if !strings.Contains(data, want) {
			t.Fatalf("lost %q:\n%s", want, data)
		}
	}
	if strings.Count(data, `index-url = "https://new"`) != 1 {
		t.Fatalf("duplicate line:\n%s", data)
	}
}

// TestCargoKeepsForeignReplaceWith: a user's replace-with (vendoring) must
// not be overwritten, and unset must not remove it.
func TestCargoKeepsForeignReplaceWith(t *testing.T) {
	data := "[source.crates-io]\nreplace-with = \"vendored-sources\"\n\n[source.vendored-sources]\ndirectory = \"vendor\"\n"
	if _, err := cargoApplyConfig(data, "sparse+https://r/"); err == nil || !strings.Contains(err.Error(), "vendored-sources") {
		t.Fatalf("expected guard error, got %v", err)
	}
	// miro's own value: replaced in place, other keys kept
	data = "[source.crates-io]\nreplace-with = \"mirror\"\n# keep\n\n[source.mirror]\nregistry = \"sparse+https://old/\"\n"
	out, err := cargoApplyConfig(data, "sparse+https://new/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `registry = "sparse+https://new/"`) || !strings.Contains(out, "# keep") {
		t.Fatalf("apply lost content:\n%s", out)
	}
	// unset removes only miro's keys and empty tables
	back := cargoUnsetConfig(out)
	if strings.Contains(back, "replace-with") || strings.Contains(back, "[source.mirror]") || !strings.Contains(back, "# keep") {
		t.Fatalf("unset wrong:\n%s", back)
	}
	// a table with someone else's key is kept
	foreign := "[source.mirror]\nregistry = \"sparse+https://mine/\"\nfoo = 1\n"
	if out := cargoUnsetConfig(foreign); !strings.Contains(out, "foo = 1") {
		t.Fatalf("foreign key lost:\n%s", out)
	}
}

// TestReadJSONMap: only a missing file starts from {}; invalid JSON is an
// error so Apply never replaces existing content (tokens, data-root, ...).
func TestReadJSONMap(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "none.json")
	m, err := readJSONMap(missing)
	if err != nil || len(m) != 0 {
		t.Fatalf("missing file: %v, %v", m, err)
	}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte(`{"a": 1,}`), 0o644)
	if _, err := readJSONMap(bad); err == nil {
		t.Fatal("invalid JSON must be an error")
	}
	good := filepath.Join(dir, "good.json")
	os.WriteFile(good, []byte(`{"data-root": "/srv/docker"}`), 0o644)
	m, err = readJSONMap(good)
	if err != nil || m["data-root"] != "/srv/docker" {
		t.Fatalf("good file: %v, %v", m, err)
	}
	null := filepath.Join(dir, "null.json")
	os.WriteFile(null, []byte("null"), 0o644)
	if m, err := readJSONMap(null); err != nil || len(m) != 0 {
		t.Fatalf("null file: %v, %v", m, err)
	}
}

func TestCargoMirrorURL(t *testing.T) {
	if got := cargoMirrorURL("sparse+https://cargo.devneeds.ir/"); got != "https://cargo.devneeds.ir/" {
		t.Fatalf("got %q", got)
	}
	if got := cargoMirrorURL("https://x/"); got != "https://x/" {
		t.Fatalf("got %q", got)
	}
}

// TestDockerProxyMerge: ApplyProxy must not drop keys miro does not manage.
func TestDockerProxyMerge(t *testing.T) {
	m := map[string]any{"proxies": map[string]any{"no-proxy": "localhost,10.0.0.0/8", "http-proxy": "http://old:1"}}
	setDockerProxy(m, "http://127.0.0.1:2080")
	px := m["proxies"].(map[string]any)
	if px["no-proxy"] != "localhost,10.0.0.0/8" {
		t.Fatalf("no-proxy lost: %v", px)
	}
	if px["http-proxy"] != "http://127.0.0.1:2080" || px["https-proxy"] != "http://127.0.0.1:2080" {
		t.Fatalf("proxy not set: %v", px)
	}
	// no proxies key at all: created
	m = map[string]any{"data-root": "/srv"}
	setDockerProxy(m, "http://p:1")
	if m["data-root"] != "/srv" || m["proxies"] == nil {
		t.Fatalf("bad merge: %v", m)
	}
}
