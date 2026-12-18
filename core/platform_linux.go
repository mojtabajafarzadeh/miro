//go:build linux

package core

// Linux-only platform bits: apt is a dpkg-based tool (see apt_linux.go), and
// docker writes a system-wide daemon.json owned by root.

func dockerDaemonFile() string { return "/etc/docker/daemon.json" }

func dockerRestartNote() string {
	return " (restart docker: systemctl restart docker)"
}

func dockerNeedsRoot() bool { return true }

// baseTools is the tool list on Linux: apt included (Linux has dpkg).
func baseTools() []Tool {
	return []Tool{
		pypiTool(),
		npmTool(),
		npxTool(),
		bunTool(),
		cargoTool(),
		dockerTool(),
		composerTool(),
		goTool(),
		aptTool(),
		uvTool(),
		condaTool(),
		mambaTool(),
		micromambaTool(),
		dnsTool(),
	}
}
