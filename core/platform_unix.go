//go:build !windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// IsRoot reports whether the process is running as root (unix: euid 0).
func IsRoot() bool {
	return os.Geteuid() == 0
}

// runCmd runs a command directly (unix: binaries and scripts on PATH work).
func runCmd(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	return cmd.CombinedOutput()
}

func configHome() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(home(), ".config")
}

func appDataDir() string { return "" }

func localAppDataDir() string { return "" }

func pipConfigFiles() []string {
	return []string{
		filepath.Join(home(), ".config", "pip", "pip.conf"),
		filepath.Join(home(), ".pip", "pip.conf"),
	}
}

func composerConfigFile() string {
	return filepath.Join(home(), ".config", "composer", "config.json")
}

func uvConfigFile() string {
	return filepath.Join(home(), ".config", "uv", "uv.toml")
}

func goEnvFile() string {
	return filepath.Join(home(), ".config", "go", "env")
}

func dockerDaemonFile() string { return "/etc/docker/daemon.json" }

func dockerRestartNote() string {
	return " (restart docker: systemctl restart docker)"
}

func dockerNeedsRoot() bool { return true }

// ElevationHint is the platform wording for re-running elevated.
func ElevationHint() string { return "re-run with sudo" }

func elevationHint() string { return ElevationHint() }

// ensure strings import is used even if helpers above change
var _ = strings.TrimSpace

// baseTools is the tool list on unix: apt included (Linux has dpkg).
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
		aptTool(),
		uvTool(),
		condaTool(),
		mambaTool(),
		micromambaTool(),
	}
}
