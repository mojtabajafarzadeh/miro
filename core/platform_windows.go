//go:build windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// IsRoot reports whether the process token is elevated (Windows administrator).
func IsRoot() bool {
	proc, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var token syscall.Token
	if err := syscall.OpenProcessToken(proc, syscall.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(token))

	var elevation struct{ TokenIsElevated uint32 }
	var retLen uint32
	if err := syscall.GetTokenInformation(
		token, syscall.TokenElevation, (*byte)(unsafe.Pointer(&elevation)), uint32(unsafe.Sizeof(elevation)), &retLen,
	); err != nil {
		return false
	}
	return elevation.TokenIsElevated != 0
}

// runCmd runs via %ComSpec% so .cmd/.bat shims (npm.cmd, composer.bat) launch.
func runCmd(name string, args ...string) ([]byte, error) {
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	quoted := make([]string, 0, len(args)+2)
	quoted = append(quoted, "/c", name)
	for _, a := range args {
		quoted = append(quoted, quoteWin(a))
	}
	cmd := exec.Command(comspec, quoted...)
	return cmd.CombinedOutput()
}

// runCmdWithEnv is runCmd with an explicit environment (never used on
// Windows, where there is no sudo, but shared code needs it to compile).
func runCmdWithEnv(name string, env []string, args ...string) ([]byte, error) {
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	quoted := make([]string, 0, len(args)+2)
	quoted = append(quoted, "/c", name)
	for _, a := range args {
		quoted = append(quoted, quoteWin(a))
	}
	cmd := exec.Command(comspec, quoted...)
	cmd.Env = env
	return cmd.CombinedOutput()
}

func quoteWin(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == '"' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func configHome() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(home(), ".config")
}

func appDataDir() string {
	if d := os.Getenv("APPDATA"); d != "" {
		return d
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(home(), "AppData", "Roaming")
}

func localAppDataDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	return filepath.Join(home(), "AppData", "Local")
}

func pipConfigFiles() []string {
	return []string{filepath.Join(appDataDir(), "pip", "pip.ini")}
}

func composerConfigFile() string {
	return filepath.Join(appDataDir(), "Composer", "config.json")
}

func uvConfigFile() string {
	if f := os.Getenv("UV_CONFIG_FILE"); f != "" {
		return f
	}
	return filepath.Join(appDataDir(), "uv", "uv.toml")
}

// goEnvFile mirrors Go's own `go env` lookup: $GOENV if set (except "off"),
// else %APPDATA%\go\env (os.UserConfigDir() = AppData, not LocalAppData).
func goEnvFile() string {
	if f := os.Getenv("GOENV"); f != "" && f != "off" {
		return f
	}
	return filepath.Join(appDataDir(), "go", "env")
}

func dockerDaemonFile() string {
	return filepath.Join(home(), ".docker", "daemon.json")
}

func dockerRestartNote() string {
	return " (restart Docker Desktop)"
}

func dockerNeedsRoot() bool { return false }

// ElevationHint is the platform wording for re-running elevated.
func ElevationHint() string { return "re-run as Administrator" }

func elevationHint() string { return ElevationHint() }

// baseTools is the tool list on Windows: apt is Linux-only and is not even
// compiled in (see apt_linux.go, excluded via build tag).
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

// Windows has no sudo: these exist so shared code compiles.
func sudoUser() *sudoIdentity { return nil }

func chownToSudo(string) {}

func chownIfSudo(string) {}
