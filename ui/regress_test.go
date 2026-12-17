package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"miro/core"
)

// TestSpaceKeyInInput: Bubble Tea reports a lone space as tea.KeySpace (with
// Runes == [' ']), not KeyRunes; typing a space must still work.
func TestSpaceKeyInInput(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('a'))
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter()) // confirm mirror kind
	m = f.(Model)

	for _, r := range "My" {
		f, _ = m.Update(teaKeyRune(r))
		m = f.(Model)
	}
	// a real terminal sends KeySpace for " "
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	m = f.(Model)
	for _, r := range "Mirror" {
		f, _ = m.Update(teaKeyRune(r))
		m = f.(Model)
	}
	if m.input != "My Mirror" {
		t.Fatalf("space key lost, got %q", m.input)
	}
	// rune-safe backspace
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("é")})
	m = f.(Model)
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = f.(Model)
	if m.input != "My Mirror" {
		t.Fatalf("multibyte backspace broke input: %q", m.input)
	}
}

// TestStalePingIgnored: pings from a previous tool view must not land on the
// list of a newly opened tool.
func TestStalePingIgnored(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter()) // open tool 0, starts pings
	m = f.(Model)
	staleSeq := m.pingSeq

	// leave without waiting for pings, open tool 1
	f, _ = m.Update(teaKeyRune('q'))
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('j'))
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)

	// deliver old results tagged with the old round
	for i := range m.pings {
		f, _ = m.Update(pingMsg{seq: staleSeq, idx: i, d: 5 * time.Millisecond})
		m = f.(Model)
	}
	for i, p := range m.pings {
		if p.done {
			t.Fatalf("stale ping landed on mirror %d of the new tool", i)
		}
	}
	if m.busy == "" {
		t.Fatal("stale ping cleared busy of the new tool")
	}

	// fresh results with the current seq are accepted
	for i := range m.pings {
		f, _ = m.Update(pingMsg{seq: m.pingSeq, idx: i, d: 5 * time.Millisecond})
		m = f.(Model)
	}
	if !strings.Contains(m.View(), "5ms") {
		t.Fatalf("fresh ping not rendered:\n%s", m.View())
	}
}

// TestStaleAppliedIgnored: an apply result belonging to a tool no longer on
// screen must not overwrite the new view's status/busy.
func TestStaleAppliedIgnored(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	oldSeq := m.opSeq
	oldTool := m.tools[m.toolIdx].Name

	f, _ = m.Update(teaKeyRune('q'))
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('j'))
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)
	newTool := m.tools[m.toolIdx].Name
	m.status = ""

	f, _ = m.Update(appliedMsg{seq: oldSeq, tool: oldTool, log: "wrote something"})
	m = f.(Model)
	if strings.Contains(m.status, "wrote something") {
		t.Fatalf("stale apply result shown on %s: %q", newTool, m.status)
	}
	if m.busy == "" {
		t.Fatalf("stale apply result cleared busy of %s", newTool)
	}
}

// TestRefreshListEntry: a successful apply that finished after leaving the
// detail view still updates the list column for its own tool.
func TestRefreshListEntry(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	m := New(core.Tools())
	f, _ := m.Update(currentsMsg{list: make([]string, len(m.tools))})
	m = f.(Model)
	name := m.tools[0].Name
	m.currents[0] = "old"
	m.refreshListEntry(name)
	if m.currents[0] == "old" || m.currents[0] == "" {
		t.Fatalf("list entry not refreshed: %q", m.currents[0])
	}
}
