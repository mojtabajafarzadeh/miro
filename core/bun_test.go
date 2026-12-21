package core

import (
	"os"
	"strings"
	"testing"
)

func bunConfigTool(t *testing.T) (Tool, string) {
	t.Helper()
	homeDir := t.TempDir()
	t.Setenv("SUDO_USER", "")
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	tool := bunTool()
	if len(tool.Files) != 1 {
		t.Fatalf("bun files = %v", tool.Files)
	}
	return tool, tool.Files[0]
}

func TestBunCurrentAndRefusesTableForms(t *testing.T) {
	forms := map[string]string{
		"install.registry table": `[install.registry]
url = "https://registry.example"
token = "secret"
`,
		"dotted inline": `install.registry = { url = "https://registry.example", token = "secret" }
`,
		"dotted string": `install.registry = "https://registry.example"
`,
		"inline under install": `[install]
registry = { url = "https://registry.example", token = "secret" }
`,
		"inline install table": `install = { registry = { url = "https://registry.example", token = "secret" } }
`,
	}
	for name, original := range forms {
		t.Run(name, func(t *testing.T) {
			tool, cfg := bunConfigTool(t)
			if err := os.WriteFile(cfg, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := tool.Current()
			if err != nil || got != "https://registry.example" {
				t.Fatalf("Current = %q, %v", got, err)
			}
			if _, err := tool.Apply("https://new.example"); err == nil {
				t.Fatal("Apply must refuse this form")
			}
			if data, _ := os.ReadFile(cfg); string(data) != original {
				t.Fatalf("Apply changed the file:\n%s", data)
			}
			if _, err := tool.Unset(); err == nil {
				t.Fatal("Unset must refuse this form")
			}
			if data, _ := os.ReadFile(cfg); string(data) != original {
				t.Fatalf("Unset changed the file:\n%s", data)
			}
		})
	}
}

func TestBunPlainStringStillWorks(t *testing.T) {
	for name, original := range map[string]string{
		"without comment": `[install]
registry = "https://old.example"
exact = true
`,
		"with comment": `[install]
registry = "https://old.example" # keep this note
exact = true
`,
	} {
		t.Run(name, func(t *testing.T) {
			tool, cfg := bunConfigTool(t)
			if err := os.WriteFile(cfg, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}
			if got, err := tool.Current(); err != nil || got != "https://old.example" {
				t.Fatalf("Current = %q, %v", got, err)
			}
			if _, err := tool.Apply("https://new.example"); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(cfg)
			if !strings.Contains(string(data), `registry = "https://new.example"`) {
				t.Fatalf("Apply did not update registry:\n%s", data)
			}
			if !strings.Contains(string(data), `exact = true`) {
				t.Fatalf("Apply dropped another key:\n%s", data)
			}
			if strings.Contains(original, "# keep this note") && !strings.Contains(string(data), "# keep this note") {
				t.Fatalf("Apply dropped the trailing comment:\n%s", data)
			}
			if got, err := tool.Current(); err != nil || got != "https://new.example" {
				t.Fatalf("Current after Apply = %q, %v", got, err)
			}
			if _, err := tool.Unset(); err != nil {
				t.Fatal(err)
			}
			data, _ = os.ReadFile(cfg)
			if strings.Contains(string(data), "registry") {
				t.Fatalf("Unset left registry behind:\n%s", data)
			}
			if !strings.Contains(string(data), "exact = true") {
				t.Fatalf("Unset dropped another key:\n%s", data)
			}
		})
	}
}

func TestBunApplyAppendsInstallSection(t *testing.T) {
	tool, cfg := bunConfigTool(t)
	if err := os.WriteFile(cfg, []byte("[install]\nexact = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tool.Apply("https://new.example"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(cfg)
	if !strings.Contains(string(data), "[install]\nregistry = \"https://new.example\"") {
		t.Fatalf("registry not inserted in [install]:\n%s", data)
	}
	if strings.Count(string(data), "[install]") != 1 {
		t.Fatalf("duplicate [install] section:\n%s", data)
	}

	// No file at all: Apply creates a valid [install] section.
	tool2, cfg2 := bunConfigTool(t)
	if _, err := tool2.Apply("https://new.example"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(cfg2)
	if !strings.Contains(string(data), "[install]\nregistry = \"https://new.example\"") {
		t.Fatalf("new file is not valid bun config:\n%s", data)
	}
}
