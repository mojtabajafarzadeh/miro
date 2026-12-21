//go:build !windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// runCmdWithEnv is runCmd with an explicit environment (used under sudo so
// the invoked tool sees the invoking user's HOME).
func runCmdWithEnv(name string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	return cmd.CombinedOutput()
}

func configHome() string {
	// Under sudo, os.UserConfigDir() is root's ($HOME=/root or /root/.config),
	// so miro run as `miro` and `sudo miro` would use separate custom.json,
	// backups and dns-state.json. Use the invoking user's config dir instead.
	if u := sudoUser(); u != nil {
		// Match miro run as the user: their XDG_CONFIG_HOME when sudo kept
		// it, otherwise ~/.config.
		if u.xdg != "" {
			return u.xdg
		}
		return filepath.Join(u.home, ".config")
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(home(), ".config")
}

// sudoUser returns the invoking user when the process runs as root through
// sudo (SUDO_USER set and euid 0), resolved via /etc/passwd. nil otherwise.
func sudoUser() *sudoIdentity {
	if os.Geteuid() != 0 {
		return nil
	}
	name := os.Getenv("SUDO_USER")
	if name == "" || name == "root" {
		return nil
	}
	u := lookupSudoUser(name, os.Getenv("SUDO_UID"), os.Getenv("SUDO_GID"), readPasswd())
	if u != nil {
		u.xdg = userXDG()
	}
	return u
}

// userXDG is the invoking user's XDG_CONFIG_HOME: sudo usually resets it, and
// a preserved value could still be root's, so only a non-root path counts
// ("" means the user's ~/.config applies).
func userXDG() string {
	x := os.Getenv("XDG_CONFIG_HOME")
	if x == "" || strings.HasPrefix(x, "/root") {
		return ""
	}
	return x
}

// chownToSudo hands a file or directory created under sudo back to the
// invoking user, so `miro` (unprivileged) can still update its state, custom
// mirrors and config files afterwards. No-op when not under sudo.
func chownToSudo(path string) {
	u := sudoUser()
	if u == nil {
		return
	}
	_ = os.Lchown(path, u.uid, u.gid)
}

// chownIfSudo hands path and the directories miro created for it (up to the
// invoking user's home or a system directory) to the invoking user. Only
// files miro writes go through here; system files (in /etc) are not handed
// over.
func chownIfSudo(path string) {
	u := sudoUser()
	if u == nil {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return
	}
	// Never hand over system configuration under /etc.
	if strings.HasPrefix(abs, "/etc/") || abs == "/etc" {
		return
	}
	_ = os.Lchown(abs, u.uid, u.gid)
	// Directories miro created inside the user's home go to the user too, so
	// e.g. ~/.config/miro created by `sudo miro` stays writable by `miro`.
	if !strings.HasPrefix(abs, u.home+string(filepath.Separator)) {
		return
	}
	for p := filepath.Dir(abs); p != u.home && p != "/" && p != "."; p = filepath.Dir(p) {
		_ = os.Lchown(p, u.uid, u.gid)
	}
}

func appDataDir() string { return "" }

func localAppDataDir() string { return "" }

// xdgConfigHome returns $XDG_CONFIG_HOME or ~/.config. Tools like uv, pip
// and composer follow XDG on Unix (uv uses ~/.config on macOS too).
func xdgConfigHome() string {
	if u := sudoUser(); u != nil {
		if u.xdg != "" {
			return u.xdg
		}
		return filepath.Join(u.home, ".config")
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return d
	}
	return filepath.Join(home(), ".config")
}

func pipConfigFiles() []string {
	files := []string{filepath.Join(xdgConfigHome(), "pip", "pip.conf")}
	if runtime.GOOS == "darwin" {
		// pip on macOS reads ~/Library/Application Support/pip/pip.conf
		// before the XDG path, so check it first there.
		files = append([]string{filepath.Join(configHome(), "pip", "pip.conf")}, files...)
	}
	return append(files, filepath.Join(home(), ".pip", "pip.conf"))
}

func composerConfigFile() string {
	return filepath.Join(xdgConfigHome(), "composer", "config.json")
}

func uvConfigFile() string {
	if f := os.Getenv("UV_CONFIG_FILE"); f != "" {
		return f
	}
	return filepath.Join(xdgConfigHome(), "uv", "uv.toml")
}

// goEnvFile mirrors Go's own `go env` lookup: $GOENV if set (except "off"),
// else os.UserConfigDir()/go/env (i.e. $XDG_CONFIG_HOME/go/env or ~/.config/go/env).
func goEnvFile() string {
	if f := os.Getenv("GOENV"); f != "" && f != "off" && sudoUser() == nil {
		return f
	}
	return filepath.Join(configHome(), "go", "env")
}

// ElevationHint is the platform wording for re-running elevated.
func ElevationHint() string { return "re-run with sudo" }

func elevationHint() string { return ElevationHint() }

// ensure strings import is used even if helpers above change
var _ = strings.TrimSpace

// dockerDaemonFile, dockerRestartNote, dockerNeedsRoot and baseTools are
// per-OS: see platform_linux.go and platform_darwin.go.
