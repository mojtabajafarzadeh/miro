package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"miro/core"
	"miro/ui"
)

func main() {
	p := tea.NewProgram(ui.New(core.Tools()), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
