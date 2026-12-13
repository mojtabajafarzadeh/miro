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

	// first the type picker (mirror vs proxy)
	if m.mode != modeAddKind {
		t.Fatalf("expected kind picker after 'a', got mode %d", m.mode)
	}
	if !strings.Contains(m.View(), "mirror") || !strings.Contains(m.View(), "proxy") {
		t.Fatalf("kind picker should offer mirror and proxy:\n%s", m.View())
	}

	// Enter confirms the selected kind (mirror by default)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)

	if m.mode != modeInput {
		t.Fatalf("expected input mode after kind confirm, got mode %d", m.mode)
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
	f, _ = m.Update(teaKeyEnter()) // confirm mirror kind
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
	f, _ = m.Update(teaKeyEnter()) // confirm mirror kind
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
	f, _ = m.Update(teaKeyEnter()) // confirm mirror kind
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

func TestAddProxyFlow(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())

	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	f, _ = m.Update(teaKeyRune('a'))
	m = f.(Model)

	// pick proxy in the kind picker
	f, _ = m.Update(teaKeyRune('j'))
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)
	if m.addKind != 1 {
		t.Fatalf("expected proxy kind, got %d", m.addKind)
	}
	if !strings.Contains(m.label, "proxy name") {
		t.Fatalf("unexpected label: %s", m.label)
	}

	// type name
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("LocalProxy")})
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)
	if !strings.Contains(m.View(), "Address:") {
		t.Fatalf("expected Address field for proxy:\n%s", m.View())
	}

	// type address
	f, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("http://127.0.0.1:2080")})
	m = f.(Model)
	f, _ = m.Update(teaKeyEnter())
	m = f.(Model)

	if m.mode != modeDetail {
		t.Fatalf("expected back to detail, got mode %d", m.mode)
	}

	proxies := core.LoadProxies()
	found := false
	for _, mr := range proxies {
		if mr.Name == "LocalProxy" && mr.URL == "http://127.0.0.1:2080" && mr.Proxy {
			found = true
		}
	}
	if !found {
		t.Fatalf("proxy not saved: %+v", proxies)
	}

	// proxy appears in the tool's list with its tag
	inList := false
	for _, mr := range m.tools[m.toolIdx].Mirrors {
		if mr.Name == "LocalProxy" && mr.Proxy {
			inList = true
		}
	}
	if !inList {
		t.Fatal("proxy missing from tool mirror list")
	}
	if !strings.Contains(m.View(), "(proxy)") {
		t.Fatal("proxy tag not rendered in detail view")
	}
}

func TestDeleteProxy(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	if err := core.SaveProxy(core.Mirror{Name: "PX", URL: "http://127.0.0.1:9999"}); err != nil {
		t.Fatal(err)
	}

	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	// move selection to the proxy entry (end of the list)
	for _, mr := range m.mirrorList() {
		if mr.Proxy {
			m.sel = len(m.mirrorList()) - 1
			break
		}
	}
	if mr := m.currentMirror(); mr == nil || !mr.Proxy {
		t.Fatalf("expected proxy selected, got %+v", mr)
	}

	f, _ = m.Update(teaKeyRune('d'))
	m = f.(Model)

	if len(core.LoadProxies()) != 0 {
		t.Fatalf("proxy not deleted: %+v", core.LoadProxies())
	}
	if !strings.Contains(m.View(), "deleted proxy") {
		t.Fatalf("missing delete status:\n%s", m.View())
	}
}
