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
	return filepath.Join(configHome(), "miro")
}

func customPath() string {
	return filepath.Join(CustomDir(), "custom.json")
}

// customStore is the on-disk shape of custom.json: per-tool custom mirrors
// plus a global list of proxies shared by every tool.
type customStore struct {
	Tools   map[string][]Mirror `json:"tools"`
	Proxies []Mirror            `json:"proxies,omitempty"`
}

// loadStore reads custom.json. The legacy flat format (a bare
// tool-name -> mirrors map) is still understood.
func loadStore() customStore {
	s := customStore{Tools: map[string][]Mirror{}}
	data, err := readFile(customPath())
	if err != nil {
		return s
	}
	// the new shape has a top-level "tools" or "proxies" key
	var probe map[string]json.RawMessage
	if json.Unmarshal([]byte(data), &probe) == nil {
		_, hasTools := probe["tools"]
		_, hasProxies := probe["proxies"]
		if (hasTools || hasProxies) && json.Unmarshal([]byte(data), &s) == nil {
			if s.Tools == nil {
				s.Tools = map[string][]Mirror{}
			}
			return s
		}
	}
	// legacy flat map: {"pypi": [...], ...}
	var flat map[string][]Mirror
	if json.Unmarshal([]byte(data), &flat) == nil && flat != nil {
		s.Tools = flat
	}
	return s
}

func saveStore(s customStore) error {
	if s.Tools == nil {
		s.Tools = map[string][]Mirror{}
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(customPath(), string(b)+"\n"); err != nil {
		return err
	}
	chownIfSudo(CustomDir())
	return nil
}

// LoadCustomMirrors returns user-added mirrors keyed by tool name.
func LoadCustomMirrors() map[string][]Mirror {
	return loadStore().Tools
}

// LoadProxies returns the globally saved proxies.
func LoadProxies() []Mirror {
	return loadStore().Proxies
}

// SaveCustomMirror appends a user-added mirror for a tool.
func SaveCustomMirror(toolName string, mr Mirror) error {
	s := loadStore()
	s.Tools[toolName] = append(s.Tools[toolName], mr)
	return saveStore(s)
}

// SaveProxy appends a globally saved proxy (shown in every tool's list).
func SaveProxy(mr Mirror) error {
	mr.Proxy = true
	s := loadStore()
	s.Proxies = append(s.Proxies, mr)
	return saveStore(s)
}

// DeleteCustomMirror removes matching user-added entries. Proxy entries are
// removed from the global proxy list; mirror entries from the tool's list.
func DeleteCustomMirror(toolName string, mr Mirror) error {
	s := loadStore()
	if mr.Proxy {
		out := s.Proxies[:0]
		for _, x := range s.Proxies {
			if x.Name == mr.Name && x.URL == mr.URL {
				continue
			}
			out = append(out, x)
		}
		s.Proxies = out
		return saveStore(s)
	}
	list := s.Tools[toolName]
	out := list[:0]
	for _, x := range list {
		if x.Name == mr.Name && x.URL == mr.URL {
			continue
		}
		out = append(out, x)
	}
	s.Tools[toolName] = out
	return saveStore(s)
}
