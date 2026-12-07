package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"miro/core"
)

func TestPingDisplayed(t *testing.T) {
	m := New(core.Tools())

	// open detail of first tool
	var mm tea.Model
	if mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}); mm != nil {
		m = mm.(Model)
	}

	// start ping
	if mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")}); mm != nil {
		m = mm.(Model)
	}

	// deliver results for all mirrors
	for i := range m.pings {
		if mm, _ = m.Update(pingMsg{idx: i, d: 50 * time.Millisecond}); mm != nil {
			m = mm.(Model)
		}
	}

	v := m.View()
	if !strings.Contains(v, "50ms") {
		t.Fatalf("ping latency not rendered:\n%s", v)
	}
}
