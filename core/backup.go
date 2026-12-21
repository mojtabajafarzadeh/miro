package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// backupDir returns the directory holding config snapshots.
func backupDir() string { return filepath.Join(CustomDir(), "backups") }

// BackupInfo describes one snapshot. Files lists the absolute config paths
// it covers; Created is the snapshot time.
type BackupInfo struct {
	Tool    string   `json:"tool"`
	Dir     string   `json:"dir"`
	Created string   `json:"created"`
	Files   []string `json:"files"`
}

type snapshotMeta struct {
	Tool    string            `json:"tool"`
	Created string            `json:"created"`
	Files   map[string]string `json:"files"`           // original path -> stored name ("__absent__" if missing)
	Modes   map[string]uint32 `json:"modes,omitempty"` // original path -> original permission bits
}

const absentMarker = "__absent__"

// snapshotDirName builds the snapshot directory name for a tool. The
// nanosecond suffix keeps names unique (and lexicographically sortable)
// even when two snapshots happen within the same millisecond.
func snapshotDirName(tool string, now time.Time) string {
	return fmt.Sprintf("%s-%s%09d", tool, now.Format("20060102T150405"), now.Nanosecond())
}

// Snapshot copies tool's config files (state before a change) into
// ~/.config/miro/backups/<tool>-<ts>/ and returns the snapshot info.
// Missing files are recorded as absent so rollback can delete them again.
func Snapshot(t Tool) (BackupInfo, error) {
	if len(t.Files) == 0 {
		return BackupInfo{Tool: t.Name}, nil
	}
	if err := os.MkdirAll(backupDir(), 0o755); err != nil {
		return BackupInfo{}, err
	}
	chownIfSudo(backupDir())
	// Create the snapshot directory with Mkdir (not MkdirAll): on the rare
	// name collision, retry with a fresh timestamp instead of overwriting
	// the existing snapshot's files.
	var dir string
	for attempts := 0; ; attempts++ {
		dir = filepath.Join(backupDir(), snapshotDirName(t.Name, time.Now().UTC()))
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			break
		}
		if !os.IsExist(err) || attempts >= 5 {
			return BackupInfo{}, err
		}
	}
	created := time.Now().UTC()
	meta := snapshotMeta{Tool: t.Name, Created: created.Format(time.RFC3339Nano), Files: map[string]string{}, Modes: map[string]uint32{}}
	for i, f := range t.Files {
		name := fmt.Sprintf("f%d", i)
		data, err := os.ReadFile(f)
		if err != nil {
			if os.IsNotExist(err) {
				meta.Files[f] = absentMarker
				continue
			}
			return BackupInfo{Tool: t.Name}, fmt.Errorf("snapshot %s: %w", f, err)
		}
		// Preserve the original permission bits both in the snapshot copy
		// (config files such as .npmrc may hold tokens and be 0600) and in
		// the metadata so rollback restores exactly the same mode.
		perm := os.FileMode(0o644)
		if info, serr := os.Stat(f); serr == nil {
			perm = info.Mode().Perm()
		}
		if err := writeFileMode(filepath.Join(dir, name), data, perm); err != nil {
			return BackupInfo{Tool: t.Name}, err
		}
		meta.Files[f] = name
		if perm != 0o644 {
			meta.Modes[f] = uint32(perm)
		}
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return BackupInfo{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), b, 0o644); err != nil {
		return BackupInfo{}, err
	}
	chownIfSudo(dir)
	chownIfSudo(filepath.Join(dir, "meta.json"))
	files := make([]string, 0, len(meta.Files))
	for f := range meta.Files {
		files = append(files, f)
	}
	sort.Strings(files)
	return BackupInfo{Tool: t.Name, Dir: dir, Created: meta.Created, Files: files}, nil
}

// ListBackups returns all snapshots for a tool, newest first.
func ListBackups(tool string) ([]BackupInfo, error) {
	root := backupDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []BackupInfo
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), tool+"-") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			continue
		}
		var m snapshotMeta
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		files := make([]string, 0, len(m.Files))
		for f := range m.Files {
			files = append(files, f)
		}
		sort.Strings(files)
		out = append(out, BackupInfo{Tool: m.Tool, Dir: dir, Created: m.Created, Files: files})
	}
	// Newest first: Created descending, breaking ties by directory name
	// descending (names embed a nanosecond timestamp, so they sort the
	// same way).
	sort.Slice(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created > out[j].Created
		}
		return out[i].Dir > out[j].Dir
	})
	return out, nil
}

// HasBackups reports whether any snapshot exists for the tool.
func HasBackups(tool string) bool {
	l, _ := ListBackups(tool)
	return len(l) > 0
}

// sortedKeys returns the keys of m in sorted order (deterministic restore
// order and log output).
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Rollback restores the newest snapshot for the tool byte-for-byte, deleting
// files that did not exist at snapshot time. Before restoring it takes a
// fresh snapshot named <tool>-pre-rollback-<ts> so the rollback itself is
// undoable (the old snapshot stays untouched in the stack).
func Rollback(t Tool) (string, error) {
	if t.RollbackState != nil {
		return t.RollbackState()
	}
	return rollbackSnapshot(t)
}

// rollbackSnapshot is Rollback's file-snapshot path, used directly by tools
// whose RollbackState hook delegates here for file-backed backends.
func rollbackSnapshot(t Tool) (string, error) {
	list, err := ListBackups(t.Name)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", fmt.Errorf("no backup for %s", t.Name)
	}
	target := list[0].Dir // capture BEFORE the safety snapshot below
	// safety snapshot of the current state (pre-rollback)
	if _, err := Snapshot(t); err != nil {
		return "", fmt.Errorf("pre-rollback snapshot: %w", err)
	}
	dir := target
	// safety snapshot taken above shares the same-second name and may sort
	// first; the target snapshot is the one captured before this rollback.
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return "", err
	}
	var m snapshotMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return "", err
	}
	// Only paths the tool declares are restored: meta.json lives in a
	// directory the (possibly unprivileged) user can write, so it must not
	// be able to make root write arbitrary files. RollbackAllow lets a tool
	// allow extra snapshot paths (e.g. a drop-in that dropped out of a glob).
	allowed := map[string]bool{}
	for _, f := range t.Files {
		allowed[f] = true
	}
	restored := []string{}
	skipped := []string{}
	for _, orig := range sortedKeys(m.Files) {
		stored := m.Files[orig]
		ok := allowed[orig] || (t.RollbackAllow != nil && t.RollbackAllow(orig))
		if ok && t.RollbackAllow != nil {
			// Never follow a symlink into a file outside the allowed area.
			if info, lerr := os.Lstat(orig); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
				ok = false
			}
		}
		if !ok {
			skipped = append(skipped, orig)
			continue
		}
		if stored == absentMarker {
			if err := os.Remove(orig); err != nil && !os.IsNotExist(err) {
				return "", fmt.Errorf("restore %s: %w", orig, err)
			}
		} else {
			data, err := os.ReadFile(filepath.Join(dir, stored))
			if err != nil {
				return "", err
			}
			if mode, ok := m.Modes[orig]; ok && mode != 0 {
				if err := writeFileMode(orig, data, os.FileMode(mode).Perm()); err != nil {
					return "", err
				}
			} else if err := writeFile(orig, string(data)); err != nil {
				// Old snapshot without recorded mode: plain write keeps an
				// existing file's mode and creates new files 0644.
				return "", err
			}
		}
		restored = append(restored, orig)
	}
	sort.Strings(restored)
	sort.Strings(skipped)
	msg := fmt.Sprintf("rolled back %s to %s (%s)", t.Name, m.Created, strings.Join(restored, ", "))
	if len(skipped) > 0 {
		msg += "; skipped: " + strings.Join(skipped, ", ")
	}
	if t.Reload != nil {
		if err := t.Reload(); err != nil {
			return "", fmt.Errorf("%s, but reload failed: %w", msg, err)
		}
	}
	return msg, nil
}
