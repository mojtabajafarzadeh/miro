package ui

import (
	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"strings"
	"testing"

	"miro/core"
)

func TestAddMirrorEntersInput(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)

	f, _ = m.Update(teaKeyRune('a'))
	m = f.(Model)

	if m.mode != modeInput {
		t.Fatalf("expected input mode after 'a', got mode %d", m.mode)
	}
	if !strings.Contains(m.label, "mirror name") {
		t.Fatalf("unexpected label: %s", m.label)
	}
}

func teaKeyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestPasteIntoInput(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('a'))
	m = f.(Model)

	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("https://paste.example.com/simple")})
	m = f.(Model)

	if m.input != "https://paste.example.com/simple" {
		t.Fatalf("paste not aggregated, got %q", m.input)
	}
}

func TestAddFlowSubmit(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())

	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('a'))
	m = f.(Model)

	// type name
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("My Mirror")})
	m = f.(Model)
	// Enter: name -> url stage
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)
	if m.inputStage != 1 {
		t.Fatalf("expected url stage, got %d", m.inputStage)
	}

	// type url
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("https://my.example.com/simple")})
	m = f.(Model)
	// Enter: save
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)

	if m.mode != modeDetail {
		t.Fatalf("expected back to detail, got mode %d", m.mode)
	}

	mirrors := core.LoadCustomMirrors()
	found := false
	// the first tool in the list is pypi
	for _, mr := range mirrors["pypi"] {
		if mr.Name == "My Mirror" && mr.URL == "https://my.example.com/simple" {
			found = true
		}
	}
	if !found {
		t.Fatalf("mirror not saved: %+v", mirrors)
	}

	// the new mirror must appear in the tool's in-memory list and the view
	inList := false
	for _, mr := range m.tools[m.toolIdx].Mirrors {
		if mr.Name == "My Mirror" {
			inList = true
		}
	}
	if !inList {
		t.Fatal("new mirror missing from tool's mirror list")
	}
	if !strings.Contains(m.View(), "My Mirror") {
		t.Fatal("new mirror not rendered in detail view")
	}
}

func TestCurrentMirrorColored(t *testing.T) {
	orig := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(orig)
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	mr := m.mirrorList()[0]
	other := m.mirrorList()[1]

	m.current = mr.URL
	active := m.mirrorLine(mr, "")
	inactive := m.mirrorLine(other, "")

	if active == inactive {
		t.Fatal("active mirror row should be styled differently")
	}
	if !strings.Contains(active, "\x1b[") {
		t.Fatalf("active mirror row should carry ANSI color, got %q", active)
	}
}

func TestAddFieldLabels(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('a'))
	m = f.(Model)

	// stage 0 -> Name field
	if !strings.Contains(m.View(), "Name:") {
		t.Fatalf("expected Name field label in stage 0:\n%s", m.View())
	}

	// type name, enter -> stage 1 -> URL field
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("X")})
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)
	if !strings.Contains(m.View(), "URL:") {
		t.Fatalf("expected URL field label in stage 1:\n%s", m.View())
	}
}
