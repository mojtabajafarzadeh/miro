package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"miro/core"
	"miro/ui"
)

func usageText() string {
	names := make([]string, 0)
	for _, t := range core.Tools() {
		names = append(names, t.Name)
	}
	return `miro — package-manager mirror switcher

Usage:
  miro                     launch the interactive TUI
  miro auto <tool>         set the fastest (lowest-latency) mirror for <tool>
  miro rollback <tool>     restore <tool>'s config from its latest snapshot
  miro backups <tool>      list snapshots for <tool>
  miro -h | --help         show this help

Supported tools:
  ` + strings.Join(names, " ") + "\n"
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-h", "--help":
			fmt.Print(usageText())
			return
		case "auto":
			runAuto(os.Args[2:])
			return
		case "rollback":
			runRollback(os.Args[2:])
			return
		case "backups":
			runBackups(os.Args[2:])
			return
		default:
			fmt.Fprintf(os.Stderr, "error: unknown command %q\n\n", os.Args[1])
			fmt.Fprint(os.Stderr, usageText())
			os.Exit(2)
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
	if _, serr := core.Snapshot(t); serr != nil {
		fmt.Fprintln(os.Stderr, "error: snapshot:", serr)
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

// runRollback implements `miro rollback <tool>`.
func runRollback(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: miro rollback <tool>")
		os.Exit(2)
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Println("usage: miro rollback <tool>   # restore <tool>'s config from its latest snapshot")
		return
	}
	t, err := core.ToolByName(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	log, err := core.Rollback(t)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Println("✓ " + log)
}

// runBackups implements `miro backups <tool>`.
func runBackups(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: miro backups <tool>")
		os.Exit(2)
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Println("usage: miro backups <tool>   # list snapshots for <tool>, newest first")
		return
	}
	t, err := core.ToolByName(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	list, err := core.ListBackups(t.Name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if len(list) == 0 {
		fmt.Println("no backups for " + t.Name)
		return
	}
	for _, b := range list {
		fmt.Printf("%s  %s  (%d files)\n", b.Created, b.Dir, len(b.Files))
	}
}
