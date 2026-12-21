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
