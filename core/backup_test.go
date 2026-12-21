package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fakeTool(dir string) Tool {
	cfg := filepath.Join(dir, "cfg.toml")
	return Tool{Name: "fake", Files: []string{
		cfg,
		filepath.Join(dir, "absent.toml"), // never exists
	}}
}

func TestSnapshotAndRollback(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	tool := fakeTool(dir)
	cfg := tool.Files[0]
	if err := writeFile(cfg, "orig\n"); err != nil {
		t.Fatal(err)
	}

	info, err := Snapshot(tool)
	if err != nil {
		t.Fatal(err)
	}
	if info.Tool != "fake" || !strings.HasSuffix(info.Created, "Z") {
		t.Fatalf("bad info: %+v", info)
	}
	if !HasBackups("fake") {
		t.Fatal("expected a backup to exist")
	}

	// mutate: change cfg, create the previously absent file
	writeFile(cfg, "changed\n")
	absent := tool.Files[1]
	writeFile(absent, "new\n")

	log, err := Rollback(tool)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "rolled back fake") {
		t.Fatalf("unexpected log: %s", log)
	}
	data, _ := readFile(cfg)
	if data != "orig\n" {
		t.Fatalf("cfg not restored, got %q", data)
	}
	if _, err := os.Stat(absent); !os.IsNotExist(err) {
		t.Fatal("absent file should have been removed by rollback")
	}

	// rollback is undoable: a pre-rollback snapshot must exist
	list, _ := ListBackups("fake")
	if len(list) < 2 {
		t.Fatalf("expected >=2 snapshots (orig + pre-rollback), got %d", len(list))
	}
}

func TestRollbackNoBackup(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	if _, err := Rollback(fakeTool(t.TempDir())); err == nil {
		t.Fatal("expected error rolling back with no backup")
	}
}

func TestToolsHaveFiles(t *testing.T) {
	for _, tl := range Tools() {
		if len(tl.Files) == 0 {
			t.Fatalf("tool %s declares no Files (cannot snapshot)", tl.Name)
		}
	}
}

// TestSnapshotPreservesMode: a 0600 config file (.npmrc may hold tokens) must
// stay 0600 in the snapshot copy and after rollback, even when rollback has
// to recreate it.
func TestSnapshotPreservesMode(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	tool := fakeTool(dir)
	cfg := tool.Files[0]
	if err := os.WriteFile(cfg, []byte("//registry/_authToken=secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Snapshot(tool); err != nil {
		t.Fatal(err)
	}
	list, err := ListBackups("fake")
	if err != nil || len(list) == 0 {
		t.Fatalf("no snapshot: %v", err)
	}
	snapCopy := filepath.Join(list[0].Dir, "f0")
	checkMode := func(path string) {
		if runtime.GOOS == "windows" {
			return // unix permission bits are not meaningful on Windows
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v, %v (want 0600)", path, info.Mode().Perm(), err)
		}
	}
	checkMode(snapCopy)

	// change the file (and its mode), then rollback
	if err := os.WriteFile(cfg, []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cfg, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(tool); err != nil {
		t.Fatal(err)
	}
	checkMode(cfg)
	data, _ := os.ReadFile(cfg)
	if string(data) != "//registry/_authToken=secret\n" {
		t.Fatalf("content not restored: %q", data)
	}

	// file deleted after the snapshot: rollback has to recreate it, and the
	// recreated file must carry the recorded mode too
	t2 := fakeTool(t.TempDir())
	cfg2 := t2.Files[0]
	if err := os.WriteFile(cfg2, []byte("token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cfg2, 0o600); err != nil {
		t.Fatal(err)
	}
	t2.Name = "fake2"
	if _, err := Snapshot(t2); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cfg2); err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(t2); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(cfg2)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("recreated file mode = %v, %v (want 0600)", info.Mode().Perm(), err)
		}
	}
}

func TestRollbackCallsReload(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	cfg := filepath.Join(dir, "cfg.toml")
	if err := writeFile(cfg, "orig\n"); err != nil {
		t.Fatal(err)
	}
	reloaded := 0
	tool := Tool{Name: "fake", Files: []string{cfg}, Reload: func() error {
		reloaded++
		return nil
	}}
	if _, err := Snapshot(tool); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(cfg, "changed\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(tool); err != nil {
		t.Fatal(err)
	}
	if reloaded != 1 {
		t.Fatalf("Reload called %d times, want 1", reloaded)
	}
	if got, _ := readFile(cfg); got != "orig\n" {
		t.Fatalf("cfg = %q", got)
	}
	// a failing reload is reported, not swallowed
	tool2 := Tool{Name: "fake2", Files: []string{cfg}, Reload: func() error { return errors.New("boom") }}
	if _, err := Snapshot(tool2); err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(tool2); err == nil || !strings.Contains(err.Error(), "reload failed") {
		t.Fatalf("expected reload error, got %v", err)
	}
}

func TestDNSRollbackAllowed(t *testing.T) {
	for _, p := range []string{
		"/etc/netplan/00-miro-dns.yaml",
		"/etc/netplan/a.yaml",
		"/etc/systemd/resolved.conf.d/99miro.conf",
	} {
		if !dnsRollbackAllowed(p) {
			t.Errorf("dnsRollbackAllowed(%q) = false, want true", p)
		}
	}
	for _, p := range []string{
		"/etc/passwd",
		"/etc/netplan/../passwd",
		"/etc/netplan/../00-miro.yaml",
		"/etc/netplan/sub/00.yaml",
		"/etc/netplan/00.yml",
		"/etc/netplan//00.yaml",
		"/etc/netplan/00.yaml/",
		"/etc/netplan",
		"relative.yaml",
		"/etc/systemd/resolved.conf.d/a.yaml",
		"/etc/systemd/resolved.conf.d/99miro.txt",
		"/etc/systemd/resolved.conf.d/sub/99miro.conf",
	} {
		if dnsRollbackAllowed(p) {
			t.Errorf("dnsRollbackAllowed(%q) = true, want false", p)
		}
	}
}

// TestRollbackRestoresDeletedAllowedFiles: a drop-in that disappears from
// the current glob (and therefore t.Files) must still be restored from the
// snapshot when RollbackAllow permits it.
func TestRollbackRestoresDeletedAllowedFiles(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	netplan := filepath.Join(dir, "netplan")
	resolved := filepath.Join(dir, "resolved.conf.d")
	if err := os.MkdirAll(netplan, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := filepath.Join(netplan, "00-miro-dns.yaml")
	conf := filepath.Join(resolved, "99miro.conf")
	cfg := filepath.Join(dir, "dns-state.json")
	for p, body := range map[string]string{
		yaml: "yaml-orig\n",
		conf: "resolved-orig\n",
		cfg:  "state-orig\n",
	} {
		if err := writeFile(p, body); err != nil {
			t.Fatal(err)
		}
	}
	allow := func(p string) bool {
		return (filepath.Dir(p) == netplan && strings.HasSuffix(p, ".yaml")) ||
			(filepath.Dir(p) == resolved && strings.HasSuffix(p, ".conf"))
	}
	tool := Tool{Name: "dns", Files: []string{cfg, yaml, conf}, RollbackAllow: allow}
	if _, err := Snapshot(tool); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(yaml); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(conf); err != nil {
		t.Fatal(err)
	}
	// The current glob no longer finds the deleted files.
	current := Tool{Name: "dns", Files: []string{cfg}, RollbackAllow: allow}
	msg, err := Rollback(current)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := readFile(yaml); data != "yaml-orig\n" {
		t.Fatalf("deleted yaml not restored: %q", data)
	}
	if data, _ := readFile(conf); data != "resolved-orig\n" {
		t.Fatalf("deleted resolved conf not restored: %q", data)
	}
	if !strings.Contains(msg, "rolled back dns") {
		t.Fatalf("unexpected message: %s", msg)
	}
}

// TestRollbackRejectsUnsafeAllowedPaths: forged meta.json entries outside
// the allow function (/etc/passwd and a .. path) must be skipped and listed
// in the rollback message.
func TestRollbackRejectsUnsafeAllowedPaths(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	netplan := filepath.Join(dir, "netplan")
	if err := os.MkdirAll(netplan, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := filepath.Join(netplan, "00-miro-dns.yaml")
	cfg := filepath.Join(dir, "dns-state.json")
	if err := writeFile(yaml, "yaml-orig\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(cfg, "state-orig\n"); err != nil {
		t.Fatal(err)
	}
	allow := func(p string) bool {
		return filepath.Dir(p) == netplan && strings.HasSuffix(p, ".yaml") && filepath.Clean(p) == p
	}
	tool := Tool{Name: "dns", Files: []string{cfg, yaml}, RollbackAllow: allow}
	if _, err := Snapshot(tool); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(yaml); err != nil {
		t.Fatal(err)
	}
	list, err := ListBackups("dns")
	if err != nil || len(list) == 0 {
		t.Fatalf("no snapshot: %v", err)
	}
	metaPath := filepath.Join(list[0].Dir, "meta.json")
	var m snapshotMeta
	b, _ := os.ReadFile(metaPath)
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	dots := netplan + string(filepath.Separator) + ".." + string(filepath.Separator) + "escape.yaml"
	m.Files["/etc/passwd"] = "evil"
	m.Files[dots] = "evil"
	b, _ = json.Marshal(m)
	if err := os.WriteFile(metaPath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := Rollback(Tool{Name: "dns", Files: []string{cfg}, RollbackAllow: allow})
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := readFile(yaml); data != "yaml-orig\n" {
		t.Fatalf("allowed yaml not restored: %q", data)
	}
	if !strings.Contains(msg, "skipped: ") || !strings.Contains(msg, "/etc/passwd") || !strings.Contains(msg, dots) {
		t.Fatalf("skipped paths not reported: %s", msg)
	}
}

// TestRollbackSkipsSymlinkForAllowTools: a symlink under an allowed drop-in
// directory is skipped rather than followed into its target.
func TestRollbackSkipsSymlinkForAllowTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may need privileges on Windows")
	}
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	netplan := filepath.Join(dir, "netplan")
	if err := os.MkdirAll(netplan, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(netplan, "link.yaml")
	cfg := filepath.Join(dir, "dns-state.json")
	if err := writeFile(target, "old-target\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink failed: %v", err)
	}
	if err := writeFile(cfg, "state-orig\n"); err != nil {
		t.Fatal(err)
	}
	allow := func(p string) bool {
		return filepath.Dir(p) == netplan && strings.HasSuffix(p, ".yaml")
	}
	tool := Tool{Name: "dns", Files: []string{cfg, link}, RollbackAllow: allow}
	if _, err := Snapshot(tool); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(target, "new-target\n"); err != nil {
		t.Fatal(err)
	}
	msg, err := Rollback(Tool{Name: "dns", Files: []string{cfg}, RollbackAllow: allow})
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := readFile(target); data != "new-target\n" {
		t.Fatalf("rollback followed the symlink and changed its target: %q", data)
	}
	if !strings.Contains(msg, "skipped: ") || !strings.Contains(msg, link) {
		t.Fatalf("symlink skip not reported: %s", msg)
	}
}

// TestRollbackOnlyRestoresToolFiles: meta.json sits in a user-writable
// directory, so a forged path outside t.Files must never be written.
func TestRollbackOnlyRestoresToolFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod/ownership semantics differ on Windows")
	}
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	tool := fakeTool(dir)
	cfg := tool.Files[0]
	if err := writeFile(cfg, "orig\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := Snapshot(tool); err != nil {
		t.Fatal(err)
	}
	// forge an extra entry in the newest snapshot's meta.json
	list, err := ListBackups("fake")
	if err != nil || len(list) == 0 {
		t.Fatal(err)
	}
	metaPath := filepath.Join(list[0].Dir, "meta.json")
	var m snapshotMeta
	b, _ := os.ReadFile(metaPath)
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(dir, "victim")
	if err := writeFile(victim, "victim-orig\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(list[0].Dir, "evil"), "pwned\n"); err != nil {
		t.Fatal(err)
	}
	m.Files[victim] = "evil"
	b, _ = json.Marshal(m)
	if err := os.WriteFile(metaPath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(tool); err != nil {
		t.Fatal(err)
	}
	if data, _ := readFile(victim); data != "victim-orig\n" {
		t.Fatalf("rollback wrote a path outside t.Files: %q", data)
	}
	if data, _ := readFile(cfg); data != "orig\n" {
		t.Fatalf("declared file not restored: %q", data)
	}
}
