package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"miro/core"
	"miro/ui"
)

const usageText = `miro — package-manager mirror switcher

Usage:
  miro                     launch the interactive TUI
  miro auto <tool>         set the fastest (lowest-latency) mirror for <tool>
  miro -h | --help         show this help

Supported tools:
  pypi npm npx bun cargo docker composer go apt uv conda mamba micromamba
`

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-h", "--help":
			fmt.Print(usageText)
			return
		case "auto":
			runAuto(os.Args[2:])
			return
		}
	}
	p := tea.NewProgram(ui.New(core.Tools()), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// runAuto implements `miro auto <tool>`: pick the lowest-latency mirror for
// the tool and apply it.
func runAuto(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: miro auto <tool>")
		os.Exit(2)
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Println("usage: miro auto <tool>   # set the fastest mirror for a tool")
		return
	}
	toolName := args[0]
	best, err := core.BestMirror(toolName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	t, err := core.ToolByName(toolName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	log, err := t.Apply(best.URL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("✓ %s: picked %s (%s)\n", toolName, best.Name, best.URL)
	fmt.Println(log)
}
