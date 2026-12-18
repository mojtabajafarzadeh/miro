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

func openTool(t *testing.T, name string) Model {
	t.Helper()
	m := New(core.Tools())
	for i, tl := range m.tools {
		if tl.Name == name {
			m.cursor = i
			break
		}
	}
	if m.tools[m.cursor].Name != name {
		t.Fatalf("tool %q not found", name)
	}
	f, _ := m.Update(teaKeyEnter())
	return f.(Model)
}

func TestDNSDetailHidesProxy(t *testing.T) {
	m := openTool(t, "dns")
	if m.mode != modeDetail {
		t.Fatalf("expected detail mode, got %d", m.mode)
	}
	v := m.View()
	if !strings.Contains(v, "not used") {
		t.Fatalf("dns detail should show proxy as not used:\n%s", v)
	}
	if strings.Contains(v, "env-only") || strings.Contains(v, "P unset proxy") {
		t.Fatalf("dns detail should not offer proxy controls:\n%s", v)
	}
	if !strings.Contains(v, "a add DNS server") {
		t.Fatalf("dns help should mention adding a DNS server:\n%s", v)
	}
	// P gives an explicit message instead of env-only wording
	m.busy = "" // pings idle
	m = m.handleKey(teaKeyRune('P'))
	if !strings.Contains(m.status, "does not use proxies") {
		t.Fatalf("P on dns status = %q", m.status)
	}
}

func TestDNSAddSkipsProxyPicker(t *testing.T) {
	m := openTool(t, "dns")
	m = m.handleKey(teaKeyRune('a'))
	if m.mode != modeInput {
		t.Fatalf("a on dns should go straight to input, got mode %d", m.mode)
	}
	if m.label != "New DNS server name" {
		t.Fatalf("label = %q", m.label)
	}
	m.input = "My DNS"
	m.submitInput()
	if m.inputStage != 1 || m.label != "DNS server IP for My DNS" {
		t.Fatalf("stage 1: stage=%d label=%q", m.inputStage, m.label)
	}
	if v := m.View(); !strings.Contains(v, "IP:") {
		t.Fatalf("dns address field should be labelled IP:\n%s", v)
	}
	m.input = "1.1.1.1"
	m.submitInput()
	if !strings.Contains(m.status, "added mirror: My DNS") {
		t.Fatalf("status = %q", m.status)
	}
	var found bool
	for _, mr := range m.mirrorList() {
		if mr.Name == "My DNS" && mr.URL == "1.1.1.1" && !mr.Proxy {
			found = true
		}
	}
	if !found {
		t.Fatalf("custom DNS server not in list: %+v", m.mirrorList())
	}
}

func TestDNSCustomLabel(t *testing.T) {
	m := openTool(t, "dns")
	m = m.handleKey(teaKeyRune('c'))
	if m.mode != modeInput || !strings.Contains(m.label, "Custom DNS server") {
		t.Fatalf("c on dns: mode=%d label=%q", m.mode, m.label)
	}
	if v := m.View(); !strings.Contains(v, "IP:") {
		t.Fatalf("custom dns field should be labelled IP:\n%s", v)
	}
}
