package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUvTopLevelKeys(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uvConfigFile on windows is fixed to APPDATA; covered by CI compile only")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := uvConfigFile()
	if want := filepath.Join(dir, "uv", "uv.toml"); cfg != want {
		t.Fatalf("uvConfigFile should follow XDG_CONFIG_HOME: got %q want %q", cfg, want)
	}

	tl := uvTool()
	if _, err := tl.Apply("https://mirrors.aliyun.com/pypi/simple/"); err != nil {
		t.Fatal(err)
	}
	data, _ := readFile(cfg)
	if strings.Contains(data, "[global]") {
		t.Fatalf("uv.toml must not contain [global] (uv rejects it):\n%s", data)
	}
	if !strings.HasPrefix(data, `index-url = "https://mirrors.aliyun.com/pypi/simple/"`) {
		t.Fatalf("index-url must be a top-level key:\n%s", data)
	}
	if cur, err := tl.Current(); err != nil || cur != "https://mirrors.aliyun.com/pypi/simple/" {
		t.Fatalf("Current = %q, %v", cur, err)
	}
	if _, err := tl.ApplyProxy("http://127.0.0.1:2080"); err != nil {
		t.Fatal(err)
	}
	data, _ = readFile(cfg)
	for _, want := range []string{`http-proxy = "http://127.0.0.1:2080"`, `https-proxy = "http://127.0.0.1:2080"`, `index-url = "`} {
		if !strings.Contains(data, want) {
			t.Fatalf("missing %q in uv.toml:\n%s", want, data)
		}
	}
	if cur, err := tl.CurrentProxy(); err != nil || cur != "http://127.0.0.1:2080" {
		t.Fatalf("CurrentProxy = %q, %v", cur, err)
	}
	if _, err := tl.UnsetProxy(); err != nil {
		t.Fatal(err)
	}
	if _, err := tl.Unset(); err != nil {
		t.Fatal(err)
	}
	data, _ = readFile(cfg)
	if strings.Contains(data, "index-url") || strings.Contains(data, "http-proxy") {
		t.Fatalf("keys not removed:\n%s", data)
	}
}

func TestUvRepairsLegacyGlobalTable(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "uv.toml")
	// exactly what older miro builds wrote and what uv 0.13 refuses to parse
	if err := os.WriteFile(cfg, []byte("\n[global]\nindex-url = \"https://old.example/simple\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UV_CONFIG_FILE", cfg)

	tl := uvTool()
	if cur, err := tl.Current(); err != nil || cur != "https://old.example/simple" {
		t.Fatalf("legacy [global] value not read: %q, %v", cur, err)
	}
	if err := uvTomlSet(cfg, "index-url", "https://new.example/simple"); err != nil {
		t.Fatal(err)
	}
	data, _ := readFile(cfg)
	if strings.Contains(data, "[global]") {
		t.Fatalf("[global] not flattened:\n%s", data)
	}
	if !strings.HasPrefix(data, `index-url = "https://new.example/simple"`) {
		t.Fatalf("key not lifted to top level:\n%s", data)
	}

	// a flatten keeps unrelated top-level keys and other sections intact
	in := "cache-dir = \"/tmp/c\"\n\n[global]\nindex-url = \"https://a\"\nhttp-proxy = \"http://p:1\"\n\n[tool.uv]\nkey = 1\n"
	merged := flattenUvGlobal(in)
	if !strings.Contains(merged, "cache-dir = \"/tmp/c\"") || !strings.Contains(merged, `index-url = "https://a"`) ||
		!strings.Contains(merged, `http-proxy = "http://p:1"`) || !strings.Contains(merged, "[tool.uv]\nkey = 1") {
		t.Fatalf("flatten lost content:\n%s", merged)
	}
	if strings.Index(merged, "http-proxy") > strings.Index(merged, "[tool.uv]") {
		t.Fatalf("lifted keys must precede the first section header:\n%s", merged)
	}

	// removing the last key from a flattened [global] still repairs the file
	if ok, err := uvTomlRemove(cfg, "index-url"); err != nil || !ok {
		t.Fatalf("uvTomlRemove = %v, %v", ok, err)
	}
	if data, _ := readFile(cfg); strings.Contains(data, "index-url") {
		t.Fatalf("key not removed:\n%s", data)
	}

	// [ global ] with a comment is still recognised as the legacy header
	variant := "[ global ] # legacy\nindex-url = \"https://v.example/simple\"\n"
	flat := flattenUvGlobal(variant)
	if strings.Contains(flat, "global") || !strings.Contains(flat, `index-url = "https://v.example/simple"`) {
		t.Fatalf("variant [ global ] not flattened:\n%s", flat)
	}
	// unknown [global] keys are dropped rather than lifted (uv would reject them)
	unknown := "[global]\nbogus-key = \"x\"\nindex-url = \"https://k.example/simple\"\n"
	flat = flattenUvGlobal(unknown)
	if strings.Contains(flat, "bogus-key") || !strings.Contains(flat, `index-url = "https://k.example/simple"`) {
		t.Fatalf("unknown key handling wrong:\n%s", flat)
	}
}
