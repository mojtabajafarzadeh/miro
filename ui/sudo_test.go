package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbletea"
	"miro/core"
)

func TestSudoBadge(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(currentsMsg{list: []string{"https://x"}})
	m = f.(Model)

	rootIdx := -1
	for i, tl := range m.tools {
		if tl.NeedsRoot {
			rootIdx = i
			break
		}
	}
	if rootIdx < 0 {
		t.Skip("no root-needing tool on this platform (e.g. Windows)")
	}

	if core.IsRoot() {
		return // as root no warnings are shown
	}
	// place the cursor on a root-needing tool
	m.cursor = rootIdx
	v := m.View()
	if !strings.Contains(v, "⚠") {
		t.Fatalf("expected ⚠ mark in list view:\n%s", v)
	}
	if !strings.Contains(v, core.ElevationHint()) {
		t.Fatalf("expected ⚠ explanation at top:\n%s", v)
	}
}

func TestSudoDetailWarning(t *testing.T) {
	m := New(core.Tools())
	// pick first root tool
	idx := -1
	for i, tl := range m.tools {
		if tl.NeedsRoot {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Skip("no root-needing tool on this platform (e.g. Windows)")
	}
	m.cursor = idx
	var mm interface{}
	if mm, _ = m.Update(teaKeyEnter()); mm != nil {
		m = mm.(Model)
	}
	if !core.IsRoot() {
		if v := m.View(); !strings.Contains(v, "needs root") {
			t.Fatalf("expected root warning in detail view:\n%s", v)
		}
	}
}

func teaKeyEnter() tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyEnter}
}
