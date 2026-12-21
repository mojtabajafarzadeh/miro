// Package ui implements the Bubble Tea TUI.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"miro/core"
)

type mode int

const (
	modeList mode = iota
	modeDetail
	modeInput
	modeAddKind
)

type pingState struct {
	mirror core.Mirror
	d      time.Duration
	err    error
	done   bool
}

type Model struct {
	mode  mode
	tools []core.Tool

	// list
	cursor   int
	currents []string // parallel to tools; initially nil while loading

	// detail
	toolIdx      int
	sel          int
	current      string
	currentProxy string
	pings        []pingState
	busy         string
	status       string

	// input
	label      string
	input      string
	addName    string
	inputKind  int // 0 = add mirror/proxy, 1 = custom URL
	inputStage int // add stage: 0 name, 1 URL/address
	addKind    int // 0 = mirror, 1 = proxy (picked in modeAddKind)
	addKindSel int // cursor in the type picker

	// pending commands (gathered in Update)
	pending tea.Cmd
	cmds    []tea.Cmd

	// seq counters stamp async results so a reply from a previous tool view
	// or a previous ping round is ignored instead of landing on the new list
	pingSeq int
	opSeq   int

	width, height int

	// proxy is the proxy the ping traffic would route through ("" if direct)
	proxy string
}

var (
	styleTitle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	styleAccent = lipgloss.NewStyle().Foreground(lipgloss.Color("87"))
	styleDim    = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleOK     = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	styleErr    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	styleWarn   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleHelp   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleRow    = lipgloss.NewStyle().Padding(0, 1)
	styleSel    = lipgloss.NewStyle().Background(lipgloss.Color("32")).Foreground(lipgloss.Color("230"))
)

func New(tools []core.Tool) Model {
	p := ""
	if len(tools) > 0 && len(tools[0].Mirrors) > 0 {
		p = core.ActiveProxy(tools[0].Mirrors[0].URL)
	}
	return Model{mode: modeList, tools: tools, proxy: p}
}

// ---- messages ----

type appliedMsg struct {
	seq  int    // opSeq when the operation started
	tool string // tool the operation belonged to
	log  string
	err  error
}

type currentsMsg struct {
	list []string
}

type pingMsg struct {
	seq int // pingSeq of the round this result belongs to
	idx int
	d   time.Duration
	err error
}

func applyCmd(t core.Tool, url string, seq int) tea.Cmd {
	return func() tea.Msg {
		if _, serr := core.Snapshot(t); serr != nil {
			return appliedMsg{seq, t.Name, "snapshot: " + serr.Error(), serr}
		}
		log, err := t.Apply(url)
		return appliedMsg{seq, t.Name, log, err}
	}
}

func unsetCmd(t core.Tool, seq int) tea.Cmd {
	return func() tea.Msg {
		if _, serr := core.Snapshot(t); serr != nil {
			return appliedMsg{seq, t.Name, "snapshot: " + serr.Error(), serr}
		}
		log, err := t.Unset()
		return appliedMsg{seq, t.Name, log, err}
	}
}

func rollbackCmd(t core.Tool, seq int) tea.Cmd {
	return func() tea.Msg {
		log, err := core.Rollback(t)
		return appliedMsg{seq, t.Name, log, err}
	}
}

func proxyCmd(t core.Tool, url string, seq int) tea.Cmd {
	return func() tea.Msg {
		if _, serr := core.Snapshot(t); serr != nil {
			return appliedMsg{seq, t.Name, "snapshot: " + serr.Error(), serr}
		}
		if t.ApplyProxy == nil {
			return appliedMsg{seq, t.Name, "", fmt.Errorf("%s has no config-file proxy setting (it only honors HTTP_PROXY/HTTPS_PROXY env)", t.Name)}
		}
		log, err := t.ApplyProxy(url)
		return appliedMsg{seq, t.Name, log, err}
	}
}

func unsetProxyCmd(t core.Tool, seq int) tea.Cmd {
	return func() tea.Msg {
		if _, serr := core.Snapshot(t); serr != nil {
			return appliedMsg{seq, t.Name, "snapshot: " + serr.Error(), serr}
		}
		if t.UnsetProxy == nil {
			return appliedMsg{seq, t.Name, "", fmt.Errorf("%s has no config-file proxy setting (it only honors HTTP_PROXY/HTTPS_PROXY env)", t.Name)}
		}
		log, err := t.UnsetProxy()
		return appliedMsg{seq, t.Name, log, err}
	}
}

// pingColor renders a ping result with a color by latency: green when fast,
// yellow when moderate, red when slow or failed.
func pingColor(d time.Duration, err error) string {
	if err != nil {
		return styleErr.Render("✗")
	}
	ms := d.Milliseconds()
	switch {
	case ms < 150:
		return styleOK.Render(fmt.Sprintf("%dms", ms))
	case ms < 500:
		return styleWarn.Render(fmt.Sprintf("%dms", ms))
	default:
		return styleErr.Render(fmt.Sprintf("%dms", ms))
	}
}

func pingCmd(seq, idx int, m core.Mirror) tea.Cmd {
	return func() tea.Msg {
		d, err := core.Ping(m.URL)
		return pingMsg{seq, idx, d, err}
	}
}

// refreshCmd reads the configured mirror for every tool (concurrently).
func refreshCmd(tools []core.Tool) tea.Cmd {
	return func() tea.Msg {
		list := make([]string, len(tools))
		for i, t := range tools {
			cur, err := t.Current()
			if err != nil {
				cur = err.Error()
			}
			list[i] = cur
		}
		return currentsMsg{list}
	}
}

func (m Model) Init() tea.Cmd { return refreshCmd(m.tools) }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case currentsMsg:
		m.currents = msg.list
		return m, nil
	case tea.KeyMsg:
		m = m.handleKey(msg)
		var cmds []tea.Cmd
		if m.pending != nil {
			cmds = append(cmds, m.pending)
			m.pending = nil
		}
		if len(m.cmds) > 0 {
			cmds = append(cmds, m.cmds...)
			m.cmds = nil
		}
		return m, tea.Batch(cmds...)
	case appliedMsg:
		if msg.seq != m.opSeq {
			// Result belongs to a view/operation that is no longer current:
			// do not touch the status/busy of the tool on screen, but keep
			// the list's "current mirror" column accurate.
			if msg.err == nil {
				m.refreshListEntry(msg.tool)
			}
			return m, nil
		}
		m.busy = ""
		if msg.err != nil {
			m.status = styleErr.Render("✗ " + msg.err.Error())
		} else {
			m.status = styleOK.Render("✓ " + msg.log)
			m.refreshCurrent()
		}
		return m, nil
	case pingMsg:
		if msg.seq != m.pingSeq {
			return m, nil // stale ping from a previous tool view or round
		}
		if msg.idx >= 0 && msg.idx < len(m.pings) {
			m.pings[msg.idx].d = msg.d
			m.pings[msg.idx].err = msg.err
			m.pings[msg.idx].done = true
		}
		for _, p := range m.pings {
			if !p.done {
				return m, nil
			}
		}
		if m.busy == "pinging" {
			m.busy = ""
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) Model {
	key := msg.String()
	switch m.mode {
	case modeList:
		switch key {
		case "q", "ctrl+c":
			m.pending = tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.tools)-1 {
				m.cursor++
			}
		case "r":
			m.currents = nil
			m.pending = refreshCmd(m.tools)
		case "enter", "l", "right":
			m.openDetail()
		}
	case modeDetail:
		switch key {
		case "enter":
			if m.busy == "" {
				if mnr := m.currentMirror(); mnr != nil {
					m.busy = "applying"
					m.status = ""
					m.opSeq++
					if mnr.Proxy {
						m.pending = proxyCmd(m.tools[m.toolIdx], mnr.URL, m.opSeq)
					} else {
						m.pending = applyCmd(m.tools[m.toolIdx], mnr.URL, m.opSeq)
					}
				}
			}
		case "up", "k":
			if m.sel > 0 {
				m.sel--
			}
		case "down", "j":
			if m.sel < len(m.mirrorList())-1 {
				m.sel++
			}
		case "c":
			m.mode = modeInput
			m.inputKind = 1
			if m.tools[m.toolIdx].NoProxy {
				m.label = "Custom DNS server (IP) for " + m.tools[m.toolIdx].Name
			} else {
				m.label = "Custom mirror URL for " + m.tools[m.toolIdx].Name
			}
			m.input = ""
		case "p":
			if m.busy == "" {
				m.startPing()
			}
		case "a":
			m.startAddMirror()
		case "u":
			if m.busy == "" && m.tools[m.toolIdx].Unset != nil {
				m.busy = "unsetting"
				m.status = ""
				m.opSeq++
				m.pending = unsetCmd(m.tools[m.toolIdx], m.opSeq)
			}
		case "P":
			if m.busy == "" && m.tools[m.toolIdx].UnsetProxy != nil {
				m.busy = "unsetting proxy"
				m.status = ""
				m.opSeq++
				m.pending = unsetProxyCmd(m.tools[m.toolIdx], m.opSeq)
			} else if m.busy == "" {
				if m.tools[m.toolIdx].NoProxy {
					m.status = styleWarn.Render(m.tools[m.toolIdx].Name + " does not use proxies (HTTP proxies do not apply to DNS)")
				} else {
					m.status = styleWarn.Render(m.tools[m.toolIdx].Name + " has no config-file proxy setting (env-only)")
				}
			}
		case "d":
			if mnr := m.currentMirror(); mnr != nil && mnr.Custom {
				t := m.tools[m.toolIdx]
				if err := core.DeleteCustomMirror(t.Name, *mnr); err != nil {
					m.status = styleErr.Render("✗ " + err.Error())
				} else {
					kind := "mirror"
					if mnr.Proxy {
						kind = "proxy"
					}
					m.status = styleOK.Render("✓ deleted " + kind + ": " + mnr.Name)
					m.reloadTool()
					if m.sel >= len(m.mirrorList()) {
						m.sel = len(m.mirrorList()) - 1
					}
					if m.sel < 0 {
						m.sel = 0
					}
				}
			} else if mnr != nil {
				m.status = styleWarn.Render("built-in mirrors cannot be deleted")
			}
		case "b":
			if m.busy == "" {
				m.busy = "rolling back"
				m.status = ""
				m.opSeq++
				m.pending = rollbackCmd(m.tools[m.toolIdx], m.opSeq)
			}
		case "ctrl+c":
			m.pending = tea.Quit
		case "esc", "backspace", "left", "h", "q":
			m.mode = modeList
			m.busy = ""
			m.status = ""
			// Invalidate in-flight pings/operations of this tool view.
			m.pingSeq++
			m.opSeq++
		}
	case modeInput:
		switch key {
		case "esc":
			m.mode = modeDetail
		case "ctrl+c":
			m.pending = tea.Quit
		case "enter":
			m.submitInput()
		case "backspace":
			if r := []rune(m.input); len(r) > 0 {
				m.input = string(r[:len(r)-1])
			}
		default:
			// Bubble Tea reports a lone space as KeySpace (with Runes ==
			// [' ']); KeyRunes carries regular typing and pastes.
			if msg.Type == tea.KeySpace {
				m.input += " "
			} else if msg.Type == tea.KeyRunes {
				if len(msg.Runes) > 0 {
					m.input += string(msg.Runes)
				}
			}
		}
	case modeAddKind:
		switch key {
		case "esc":
			m.mode = modeDetail
		case "ctrl+c":
			m.pending = tea.Quit
		case "up", "k":
			if m.addKindSel > 0 {
				m.addKindSel--
			}
		case "down", "j":
			if m.addKindSel < 1 {
				m.addKindSel++
			}
		case "m":
			m.addKindSel = 0
			m.confirmAddKind()
		case "x":
			m.addKindSel = 1
			m.confirmAddKind()
		case "enter":
			m.confirmAddKind()
		}
	}
	return m
}

// submitInput handles the Enter key while in input mode.
func (m *Model) submitInput() {
	if m.inputKind == 1 { // custom URL: apply immediately
		u := strings.TrimSpace(m.input)
		m.mode = modeDetail
		if u == "" {
			return
		}
		m.busy = "applying"
		m.status = ""
		m.opSeq++
		m.pending = applyCmd(m.tools[m.toolIdx], u, m.opSeq)
		return
	}
	// add mirror/proxy: two stages
	if m.inputStage == 0 {
		name := strings.TrimSpace(m.input)
		if name == "" {
			m.mode = modeDetail
			return
		}
		m.addName = name
		m.inputStage = 1
		if m.addKind == 1 {
			m.label = "Proxy address for " + name
		} else if m.tools[m.toolIdx].NoProxy {
			m.label = "DNS server IP for " + name
		} else {
			m.label = "Mirror URL for " + name
		}
		m.input = ""
		return
	}
	url := strings.TrimSpace(m.input)
	m.mode = modeDetail
	if url == "" {
		return
	}
	t := m.tools[m.toolIdx]
	if m.addKind == 1 {
		if err := core.SaveProxy(core.Mirror{Name: m.addName, URL: url}); err != nil {
			m.status = styleErr.Render("✗ " + err.Error())
			return
		}
		m.status = styleOK.Render("✓ added proxy: " + m.addName)
	} else {
		if err := core.SaveCustomMirror(t.Name, core.Mirror{Name: m.addName, URL: url}); err != nil {
			m.status = styleErr.Render("✗ " + err.Error())
			return
		}
		m.status = styleOK.Render("✓ added mirror: " + m.addName)
	}
	m.reloadTool()
}

func (m *Model) openDetail() {
	m.toolIdx = m.cursor
	m.sel = 0
	m.status = ""
	m.busy = ""
	m.pingSeq++ // ignore anything still in flight from a previous view
	m.opSeq++
	m.refreshCurrent()
	m.pings = make([]pingState, len(m.tools[m.toolIdx].Mirrors))
	for i, mr := range m.tools[m.toolIdx].Mirrors {
		m.pings[i] = pingState{mirror: mr}
	}
	m.mode = modeDetail
	m.startPing() // auto-ping on open
}

func (m Model) currentMirror() *core.Mirror {
	list := m.tools[m.toolIdx].Mirrors
	if m.sel < 0 || m.sel >= len(list) {
		return nil
	}
	return &list[m.sel]
}

func (m Model) mirrorList() []core.Mirror {
	return m.tools[m.toolIdx].Mirrors
}

func (m *Model) startPing() {
	m.busy = "pinging"
	m.pingSeq++
	seq := m.pingSeq
	// benchmark target for proxy pings: the tool's first built-in mirror
	// (its main repository), reached through the proxy itself
	target := ""
	for _, mr := range m.tools[m.toolIdx].Mirrors {
		if !mr.Proxy && !mr.Custom {
			target = mr.URL
			break
		}
	}
	hook := m.tools[m.toolIdx].Ping
	var cmds []tea.Cmd
	for i := range m.pings {
		m.pings[i].done = false
		idx := i
		mr := m.pings[i].mirror
		cmds = append(cmds, func() tea.Msg {
			var d time.Duration
			var err error
			switch {
			case mr.Proxy:
				// Same probe URL and health rule as the tool's direct ping.
				d, err = core.PingViaProxyFor(m.tools[m.toolIdx].Name, mr.URL, target)
			case hook != nil:
				// e.g. dns: a real DNS query, not an HTTP request
				d, err = hook(mr)
			default:
				d, err = core.Ping(mr.URL)
			}
			return pingMsg{seq, idx, d, err}
		})
	}
	m.cmds = cmds
	if len(cmds) == 0 {
		m.busy = ""
	}
}

// startAddMirror enters the type picker (mirror vs proxy), then a two-step
// prompt: name, then URL/address. On completion the entry is persisted and
// appears in the tool's list.
func (m *Model) startAddMirror() {
	m.addKindSel = 0
	m.addKind = 0
	m.inputKind = 0
	m.inputStage = 0
	m.addName = ""
	m.input = ""
	if m.toolIdx >= 0 && m.toolIdx < len(m.tools) && m.tools[m.toolIdx].NoProxy {
		// dns has no proxy entries: skip the mirror/proxy picker
		m.mode = modeInput
		m.label = "New " + m.kindWord() + " name"
		return
	}
	m.mode = modeAddKind
}

// kindWord names the thing being added for the current tool: "DNS server"
// for tools that opt out of proxies, "mirror" otherwise.
func (m *Model) kindWord() string {
	if m.toolIdx >= 0 && m.toolIdx < len(m.tools) && m.tools[m.toolIdx].NoProxy {
		return "DNS server"
	}
	return "mirror"
}

// confirmAddKind leaves the type picker and starts the name prompt for the
// picked kind.
func (m *Model) confirmAddKind() {
	m.addKind = m.addKindSel
	m.mode = modeInput
	m.inputKind = 0
	m.inputStage = 0
	m.addName = ""
	m.input = ""
	if m.addKind == 1 {
		m.label = "New proxy name"
	} else {
		m.label = "New mirror name"
	}
}

// refreshCurrent re-reads the current tool's configured mirror into both the
// detail view and the list view, showing the default/error string when unset.
func (m *Model) refreshCurrent() {
	cur, err := m.tools[m.toolIdx].Current()
	if err != nil {
		cur = err.Error()
	}
	m.current = cur
	if m.toolIdx >= 0 && m.toolIdx < len(m.currents) {
		m.currents[m.toolIdx] = cur
	}
	m.currentProxy = "no proxy"
	if m.toolIdx >= 0 && m.toolIdx < len(m.tools) && !m.tools[m.toolIdx].NoProxy {
		if cp := m.tools[m.toolIdx].CurrentProxy; cp != nil {
			if v, err := cp(); err == nil && v != "" {
				m.currentProxy = v
			}
		}
	}
}

// refreshListEntry re-reads one tool's configured mirror into the list view
// (used when an async result arrives for a tool that is no longer on screen).
func (m *Model) refreshListEntry(name string) {
	for i := range m.tools {
		if m.tools[i].Name != name {
			continue
		}
		if i >= len(m.currents) {
			return
		}
		cur, err := m.tools[i].Current()
		if err != nil {
			cur = err.Error()
		}
		m.currents[i] = cur
		return
	}
}

// reloadTool reloads the current tool (so new mirrors appear) and returns to
// the list immediately, without waiting on pings.
func (m *Model) reloadTool() {
	name := m.tools[m.toolIdx].Name
	for _, nt := range core.Tools() {
		if nt.Name == name {
			m.tools[m.toolIdx] = nt
			break
		}
	}
	t := m.tools[m.toolIdx]
	m.pings = make([]pingState, len(t.Mirrors))
	for i, mr := range t.Mirrors {
		m.pings[i] = pingState{mirror: mr}
	}
	m.busy = ""
	m.pingSeq++ // pings of the old list are no longer valid
	m.opSeq++   // and so is any operation result from before the reload
}

// ---- View ----

func (m Model) View() string {
	switch m.mode {
	case modeDetail:
		return m.viewDetail()
	case modeInput:
		return m.viewInput()
	case modeAddKind:
		return m.viewAddKind()
	default:
		return m.viewList()
	}
}

func (m Model) viewList() string {
	var b strings.Builder
	b.WriteString(styleTitle.Render("🌐 miro — package manager mirrors"))
	b.WriteString("\n")
	b.WriteString(styleDim.Render("Press Enter to configure a tool. r refresh · q quit."))
	b.WriteString("\n")
	if m.proxy != "" {
		b.WriteString(styleWarn.Render("→ traffic routes via proxy " + m.proxy))
	}
	b.WriteString("\n\n")
	// fixed-height hint slot: always one line, so the list never shifts
	hint := ""
	if m.cursor >= 0 && m.cursor < len(m.tools) && m.tools[m.cursor].NeedsRoot && !core.IsRoot() {
		hint = styleWarn.Render("⚠  " + m.tools[m.cursor].Name + " writes system files — " + core.ElevationHint())
	}
	b.WriteString(hint)
	b.WriteString("\n\n")
	for i, t := range m.tools {
		warn := ""
		if t.NeedsRoot && !core.IsRoot() {
			warn = styleWarn.Render("⚠")
		}
		cur := ""
		if m.currents != nil && i < len(m.currents) {
			cur = m.currents[i]
		} else {
			cur = "…"
		}
		name := fmt.Sprintf("%-9s", t.Name)
		if i == m.cursor {
			// Render each chunk with the selection background so nesting the
			// warn mark (which resets attributes) does not drop the highlight
			// for the rest of the row.
			b.WriteString(styleSel.Render("▸ " + name + " "))
			if warn != "" {
				b.WriteString(styleSel.Foreground(lipgloss.Color("214")).Render("⚠ "))
			} else {
				b.WriteString(styleSel.Render("  "))
			}
			b.WriteString(styleSel.Render("⇢ " + cur))
		} else {
			warnCol := "  "
			if warn != "" {
				warnCol = styleWarn.Render("⚠") + " "
			}
			line := " " + name + " " + warnCol + styleDim.Render("⇢ "+cur)
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(styleHelp.Render("↑/↓ navigate · Enter select · r refresh · q quit"))
	return b.String()
}

func (m Model) viewDetail() string {
	t := m.tools[m.toolIdx]
	var b strings.Builder
	b.WriteString(styleTitle.Render("📦 " + t.Name + " — " + t.Desc))
	b.WriteString("\n")
	if t.NeedsRoot && !core.IsRoot() {
		b.WriteString(styleWarn.Render("⚠ This tool writes system files and needs root — " + core.ElevationHint()))
		b.WriteString("\n")
	}
	b.WriteString("Current: " + styleAccent.Render(m.current))
	b.WriteString("\n")
	if t.NoProxy {
		b.WriteString("Proxy:   " + styleDim.Render("not used"))
	} else {
		proxyLabel := m.currentProxy
		if t.ApplyProxy == nil {
			proxyLabel += " (env-only tool)"
		}
		b.WriteString("Proxy:   " + styleAccent.Render(proxyLabel))
	}
	b.WriteString("\n\n")

	list := m.mirrorList()
	for i, mr := range list {
		col := ""
		if i < len(m.pings) && m.pings[i].done {
			col = pingColor(m.pings[i].d, m.pings[i].err)
		}
		tags := ""
		if mr.Proxy {
			tags += " " + styleAccent.Render("(proxy)")
		}
		if mr.Custom {
			tags += "  " + styleDim.Render("(custom)")
		}
		if i == m.sel {
			row := fmt.Sprintf("▸ %-22s %s  %s", mr.Name, mr.URL, col)
			row += tags
			b.WriteString(styleSel.Render(row))
		} else {
			ping := " —"
			if col != "" {
				ping = " " + col
			}
			line := m.mirrorLine(mr, ping)
			// mirrorLine already appends (custom); proxies get their tag here
			if mr.Proxy {
				line += " " + styleAccent.Render("(proxy)")
			}
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}

	if m.busy != "" {
		b.WriteString("\n")
		b.WriteString(styleAccent.Render("… " + m.busy + "…"))
		b.WriteString("\n")
	} else if m.status != "" {
		b.WriteString("\n")
		b.WriteString(m.status)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if t.NoProxy {
		b.WriteString(styleHelp.Render("Enter apply · c custom IP · a add DNS server · u unset DNS · d delete · b rollback · p re-ping · esc back"))
	} else {
		b.WriteString(styleHelp.Render("Enter apply · c custom URL · a add mirror/proxy · u unset mirror · P unset proxy · d delete · b rollback · p re-ping · esc back"))
	}
	return b.String()
}

func (m Model) viewAddKind() string {
	var b strings.Builder
	b.WriteString(styleTitle.Render("Add new entry"))
	b.WriteString("\n")
	if m.toolIdx >= 0 && m.toolIdx < len(m.tools) {
		b.WriteString(styleDim.Render("for tool: " + m.tools[m.toolIdx].Name))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	opts := []string{"mirror", "proxy"}
	for i, o := range opts {
		if i == m.addKindSel {
			b.WriteString(styleSel.Render("▸ " + o))
		} else {
			b.WriteString("  " + o)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(styleHelp.Render("↑/↓ choose · Enter confirm · esc cancel"))
	return b.String()
}

func (m Model) viewInput() string {
	var b strings.Builder
	b.WriteString(styleTitle.Render(m.label))
	b.WriteString("\n")
	if m.toolIdx >= 0 && m.toolIdx < len(m.tools) {
		b.WriteString(styleDim.Render("for tool: " + m.tools[m.toolIdx].Name))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	fieldLabel := "URL:"
	if m.inputKind == 0 && m.inputStage == 0 {
		fieldLabel = "Name:"
	} else if m.inputKind == 0 && m.addKind == 1 && m.inputStage == 1 {
		fieldLabel = "Address:"
	} else if m.inputKind == 1 && m.toolIdx >= 0 && m.toolIdx < len(m.tools) && m.tools[m.toolIdx].NoProxy {
		fieldLabel = "IP:"
	} else if m.inputKind == 0 && m.inputStage == 1 && m.toolIdx >= 0 && m.toolIdx < len(m.tools) && m.tools[m.toolIdx].NoProxy {
		fieldLabel = "IP:"
	}
	b.WriteString(fieldLabel + " " + styleAccent.Render(m.input+"▎"))
	b.WriteString("\n\n")
	b.WriteString(styleHelp.Render("Enter apply · esc cancel"))
	return b.String()
}

// trimSlash normalizes a URL for comparison by stripping a trailing slash.
func trimSlash(s string) string {
	return strings.TrimSuffix(s, "/")
}

// mirrorLine renders one mirror row. The row for the currently configured
// mirror is tinted green.
func (m Model) mirrorLine(mr core.Mirror, ping string) string {
	base := fmt.Sprintf(" %-22s %s%s", mr.Name, mr.URL, ping)
	if mr.Custom {
		base += "  " + styleDim.Render("(custom)")
	}
	if m.current != "" && trimSlash(m.current) == trimSlash(mr.URL) {
		return styleOK.Render(base)
	}
	return base
}
