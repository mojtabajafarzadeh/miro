package core

import (
	"os"
	"path/filepath"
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
