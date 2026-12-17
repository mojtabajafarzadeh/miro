//go:build !windows

package core

import (
	"path/filepath"
	"testing"
)

func TestGoEnvFileMatchesGo(t *testing.T) {
	t.Setenv("GOENV", "")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-test")
	if want := "/tmp/xdg-test/go/env"; goEnvFile() != want {
		t.Fatalf("goEnvFile should follow XDG_CONFIG_HOME: got %q want %q", goEnvFile(), want)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	if want := filepath.Join(home(), ".config", "go", "env"); goEnvFile() != want {
		t.Fatalf("goEnvFile default: got %q want %q", goEnvFile(), want)
	}
	t.Setenv("GOENV", "/tmp/custom-go-env")
	if goEnvFile() != "/tmp/custom-go-env" {
		t.Fatalf("GOENV override ignored: got %q", goEnvFile())
	}
	t.Setenv("GOENV", "off")
	if goEnvFile() == "off" || goEnvFile() == "" {
		t.Fatalf("GOENV=off must fall back to the default path, got %q", goEnvFile())
	}
}
