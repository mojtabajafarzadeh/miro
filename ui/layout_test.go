package ui

import (
	"strings"
	"testing"

	"miro/core"
)

func TestHeaderStartsAtZero(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(currentsMsg{list: []string{"https://x"}})
	m = f.(Model)
	lines := strings.Split(m.View(), "\n")
	// the title line must start at column 0
	if !strings.HasPrefix(lines[0], "🌐") {
		t.Fatalf("title should start at col 0; got %q", lines[0])
	}
	// the help line must start at column 0
	foundHelp := false
	for _, l := range lines {
		if strings.HasPrefix(l, "↑") {
			foundHelp = true
			break
		}
	}
	if !foundHelp {
		t.Fatal("help line missing or not at col 0")
	}
}
