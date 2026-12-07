package core

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// CustomDir returns the directory holding miro's own config.
func CustomDir() string {
	if d := os.Getenv("MIRO_CONFIG_DIR"); d != "" {
		return d
	}
	return filepath.Join(home(), ".config", "miro")
}

func customPath() string {
	return filepath.Join(CustomDir(), "custom.json")
}

// LoadCustomMirrors returns user-added mirrors keyed by tool name.
func LoadCustomMirrors() map[string][]Mirror {
	out := map[string][]Mirror{}
	data, err := readFile(customPath())
	if err != nil {
		return out
	}
	_ = json.Unmarshal([]byte(data), &out)
	return out
}

// SaveCustomMirror appends a user-added mirror for a tool.
func SaveCustomMirror(toolName string, mr Mirror) error {
	m := LoadCustomMirrors()
	m[toolName] = append(m[toolName], mr)
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(customPath(), string(b)+"\n")
}

// DeleteCustomMirror removes matching user-added mirrors for a tool.
func DeleteCustomMirror(toolName string, mr Mirror) error {
	m := LoadCustomMirrors()
	list := m[toolName]
	out := list[:0]
	for _, x := range list {
		if x.Name == mr.Name && x.URL == mr.URL {
			continue
		}
		out = append(out, x)
	}
	m[toolName] = out
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(customPath(), string(b)+"\n")
}
