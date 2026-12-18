//go:build darwin

package core

import "path/filepath"

// macOS has no apt/dpkg (Homebrew is the package manager), so apt is not even
// compiled in (apt_linux.go is linux-only). Docker Desktop runs the daemon in
// a VM and keeps its settings in the user's ~/.docker/daemon.json, so writing
// them needs no sudo.

func dockerDaemonFile() string { return filepath.Join(home(), ".docker", "daemon.json") }

func dockerRestartNote() string { return " (restart Docker Desktop)" }

func dockerNeedsRoot() bool { return false }

// baseTools is the tool list on macOS.
func baseTools() []Tool {
	return []Tool{
		pypiTool(),
		npmTool(),
		npxTool(),
		bunTool(),
		cargoTool(),
		dockerTool(),
		composerTool(),
		goTool(),
		uvTool(),
		condaTool(),
		mambaTool(),
		micromambaTool(),
		dnsTool(),
	}
}
