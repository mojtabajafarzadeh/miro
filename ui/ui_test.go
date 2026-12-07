package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"miro/core"
)

func TestDeleteMirror(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	if err := core.SaveCustomMirror("pypi", core.Mirror{Name: "My Mirror", URL: "https://my.example.com/simple"}); err != nil {
		t.Fatal(err)
	}
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)

	// select the custom mirror (appended last)
	for i, mr := range m.mirrorList() {
		if mr.Name == "My Mirror" {
			m.sel = i
		}
	}

	// press d to delete
	f, _ = m.Update(teaKeyRune('d'))
	m = f.(Model)

	if m.mode != modeDetail {
		t.Fatalf("expected to stay in detail, got mode %d", m.mode)
	}
	for _, mr := range m.mirrorList() {
		if mr.Name == "My Mirror" {
			t.Fatal("mirror still present in list after delete")
		}
	}
	for _, mr := range core.LoadCustomMirrors()["pypi"] {
		if mr.Name == "My Mirror" {
			t.Fatal("mirror still in persisted config after delete")
		}
	}
}

func TestDeleteBuiltinWarns(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)

	// built-in mirror (first) is not deletable
	f, _ = m.Update(teaKeyRune('d'))
	m = f.(Model)

	if m.status == "" {
		t.Fatal("expected a warning status for built-in mirror delete")
	}
	if len(m.mirrorList()) == 0 {
		t.Fatal("built-in mirror should not be deleted")
	}
}

func TestCtrlCQuitsFromAllModes(t *testing.T) {
	for _, mode := range []mode{modeList, modeDetail, modeInput} {
		m := New(core.Tools())
		m.mode = mode
		m = m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlC})
		if m.pending == nil {
			t.Fatalf("mode %d: ctrl+c did not schedule quit", mode)
		}
	}
}

func TestPingColor(t *testing.T) {
	orig := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(orig)

	fast := pingColor(100*time.Millisecond, nil)
	mid := pingColor(300*time.Millisecond, nil)
	slow := pingColor(2000*time.Millisecond, nil)
	fail := pingColor(0, errors.New("boom"))

	if fast == mid || mid == slow || slow == fail {
		t.Fatal("ping colors should differ by latency threshold")
	}
	if !strings.Contains(fast, "\x1b[") {
		t.Fatal("fast ping should carry ANSI color")
	}
	if !strings.Contains(fail, "\x1b[") {
		t.Fatal("failed ping should carry ANSI color")
	}
}

func TestProxyIndicatorShown(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:3128")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("NO_PROXY", "")

	m := New(core.Tools())
	if m.proxy == "" {
		t.Fatal("expected proxy to be detected")
	}
	if f, _ := m.Update(currentsMsg{list: []string{"https://x"}}); f != nil {
		m = f.(Model)
	}
	if !strings.Contains(m.View(), "proxy") {
		t.Fatal("list view should mention the proxy")
	}

	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	m2 := New(core.Tools())
	if m2.proxy != "" {
		t.Fatalf("expected no proxy when unset, got %q", m2.proxy)
	}
	if strings.Contains(m2.View(), "proxy") {
		t.Fatal("list view should not mention proxy when direct")
	}
}

func TestUnsetSchedulesCommand(t *testing.T) {
	m := New(core.Tools())
	f, _ := m.Update(teaKeyEnter())
	m = f.(Model)
	m.busy = "" // pings idle
	m = m.handleKey(teaKeyRune('u'))
	if m.pending == nil {
		t.Fatal("u should schedule an unset command")
	}
}

func TestViewsRender(t *testing.T) {
	tools := core.Tools()
	m := New(tools)
	if mm, _ := m.Update(currentsMsg{list: []string{"https://x", "https://y"}}); mm != nil {
		m = mm.(Model)
	}

	// list shows current mirrors
	v := m.View()
	if !strings.Contains(v, "miro") {
		t.Fatalf("list view missing title:\n%s", v)
	}
	if !strings.Contains(v, "https://y") {
		t.Fatalf("list view missing current mirror:\n%s", v)
	}

	// detail
	m.openDetail()
	if v := m.View(); !strings.Contains(v, tools[0].Name) {
		t.Fatalf("detail view missing tool name:\n%s", v)
	}

	// input
	m.mode = modeInput
	m.label = "custom"
	if v := m.View(); !strings.Contains(v, "custom") {
		t.Fatalf("input view missing label:\n%s", v)
	}
}

