//go:build darwin

package core

import (
	"path/filepath"
	"testing"
)

// On macOS os.UserConfigDir() is ~/Library/Application Support (XDG is not
// honored), matching where `go env` keeps its file.
func TestGoEnvFileMatchesGo(t *testing.T) {
	t.Setenv("GOENV", "")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	if want := filepath.Join(home(), "Library", "Application Support", "go", "env"); goEnvFile() != want {
		t.Fatalf("goEnvFile: got %q want %q", goEnvFile(), want)
	}
	t.Setenv("GOENV", "/tmp/custom-go-env")
	if goEnvFile() != "/tmp/custom-go-env" {
		t.Fatalf("GOENV override ignored: got %q", goEnvFile())
	}
}

// Docker Desktop on macOS keeps daemon.json in the user's home: no root.
func TestDarwinDocker(t *testing.T) {
	if dockerNeedsRoot() {
		t.Fatal("docker on macOS should not need root")
	}
	if want := filepath.Join(home(), ".docker", "daemon.json"); dockerDaemonFile() != want {
		t.Fatalf("dockerDaemonFile: got %q want %q", dockerDaemonFile(), want)
	}
	for _, tl := range Tools() {
		if tl.Name == "apt" {
			t.Fatal("apt must not exist on macOS")
		}
	}
}
