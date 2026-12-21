package core

import (
	"fmt"
	"path/filepath"
	"strings"
)

// condaFamilyTool builds a Tool for a conda-family package manager (conda,
// mamba, micromamba). Channels live in a condarc-style YAML file (e.g.
// ~/.condarc, ~/.mambarc) under a "channels:" key.
func condaFamilyTool(name, desc, cfg string) Tool {
	return Tool{
		Name: name,
		Desc: desc,
		Ping: probePinger(name),
		Mirrors: []Mirror{
			{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/anaconda/pkgs/main"},
			{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/anaconda/pkgs/main"},
			{Name: "Aliyun", URL: "https://mirrors.aliyun.com/anaconda/pkgs/main"},
			{Name: "Tencent Cloud", URL: "https://mirrors.cloud.tencent.com/anaconda/pkgs/main"},
			{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/anaconda/pkgs/main"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			data, err := readFile(cfg)
			if err != nil {
				return "", fmt.Errorf("default (https://repo.anaconda.com/pkgs/main)")
			}
			ch := readChannels(data)
			if len(ch) == 0 {
				return "", fmt.Errorf("default (https://repo.anaconda.com/pkgs/main)")
			}
			if ch[0] == "defaults" {
				return "https://repo.anaconda.com/pkgs/main", nil
			}
			return ch[0], nil
		},
		Apply: func(url string) (string, error) {
			data, _ := readFile(cfg)
			if err := writeFile(cfg, setChannels(data, []string{url})); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		Unset: func() (string, error) {
			data, _ := readFile(cfg)
			out := removeChannels(data)
			if out == data {
				return "", fmt.Errorf("nothing to unset")
			}
			if err := writeFile(cfg, out); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		CurrentProxy: func() (string, error) {
			data, err := readFile(cfg)
			if err != nil {
				return "", fmt.Errorf("no proxy set")
			}
			if p := readProxyServers(data)["http"]; p != "" {
				return p, nil
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			data, _ := readFile(cfg)
			if err := writeFile(cfg, setProxyServers(data, url)); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		UnsetProxy: func() (string, error) {
			data, _ := readFile(cfg)
			out := removeProxyServers(data)
			if out == data {
				return "", fmt.Errorf("nothing to unset")
			}
			if err := writeFile(cfg, out); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
	}
}

func condaTool() Tool {
	return condaFamilyTool("conda", "Conda package channels (~/.condarc)", filepath.Join(home(), ".condarc"))
}

func mambaTool() Tool {
	return condaFamilyTool("mamba", "Mamba (conda-compatible) channels (~/.condarc)", filepath.Join(home(), ".condarc"))
}

func micromambaTool() Tool {
	return condaFamilyTool("micromamba", "Micromamba channels (~/.mambarc)", filepath.Join(home(), ".mambarc"))
}

// removeChannels drops the channels block (and its items) from a condarc file.
func removeChannels(data string) string {
	var out []string
	in := false
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "channels:") {
			in = true
			continue
		}
		if in {
			if t == "" || strings.HasPrefix(t, "- ") {
				continue
			}
			if line[0] == ' ' || line[0] == '\t' {
				continue
			}
			in = false
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// readChannels parses the channel names under a "channels:" YAML key.
func readChannels(data string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "channels:") {
			in = true
			continue
		}
		if !in {
			continue
		}
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "- ") {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(t, "- ")))
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			in = false // next top-level key ends the channels block
		}
	}
	return out
}

// setChannels replaces the channels block in a condarc file, preserving the
// rest of the file. If no channels block exists, one is appended.
func setChannels(data string, channels []string) string {
	var out []string
	replaced := false
	in := false
	flush := func() {
		if !replaced {
			out = append(out, "channels:")
			for _, c := range channels {
				out = append(out, "  - "+c)
			}
			replaced = true
		}
	}
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "channels:") {
			flush()
			in = true
			continue
		}
		if in {
			if t == "" || strings.HasPrefix(t, "- ") {
				continue
			}
			if line[0] == ' ' || line[0] == '\t' {
				continue
			}
			in = false
		}
		out = append(out, line)
	}
	if !replaced {
		if len(out) > 0 {
			out = append(out, "")
		}
		flush()
	}
	return strings.Join(out, "\n")
}

// readProxyServers parses the entries under a "proxy_servers:" key, returning
// a map of scheme -> URL (e.g. {"http": "...", "https": "..."}).
func readProxyServers(data string) map[string]string {
	out := map[string]string{}
	in := false
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "proxy_servers:") {
			in = true
			continue
		}
		if !in {
			continue
		}
		if t == "" {
			continue
		}
		// sub-key lines are indented "http: <url>"; a new top-level key ends it
		if line[0] != ' ' && line[0] != '\t' {
			in = false
			continue
		}
		if i := strings.Index(t, ":"); i >= 0 {
			scheme := strings.TrimSpace(t[:i])
			val := strings.TrimSpace(t[i+1:])
			val = strings.Trim(val, `"'`)
			if val != "" {
				out[scheme] = val
			}
		}
	}
	return out
}

// setProxyServers replaces the http/https entries under proxy_servers: with
// the given URL, preserving other schemes (e.g. ftp). Appends the block if
// absent.
func setProxyServers(data, url string) string {
	var out []string
	in := false
	seenBlock := false
	done := false
	flush := func() {
		if !done {
			out = append(out, "proxy_servers:", "  http: "+url, "  https: "+url)
			done = true
		}
	}
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "proxy_servers:") {
			seenBlock = true
			in = true
			flush()
			continue
		}
		if in {
			// http/https sub-keys are replaced; keep other schemes.
			if strings.HasPrefix(t, "http:") || strings.HasPrefix(t, "https:") {
				continue
			}
			if t != "" && line[0] != ' ' && line[0] != '\t' {
				in = false
			} else {
				out = append(out, line)
				continue
			}
		}
		out = append(out, line)
	}
	if !seenBlock {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		flush()
	}
	return strings.Join(out, "\n")
}

// removeProxyServers drops the http/https entries from proxy_servers:, and
// the block itself when nothing else remains.
func removeProxyServers(data string) string {
	var out []string
	in := false
	headerIdx := -1 // index in out of the "proxy_servers:" line (tentative)
	kept := false   // whether any non-http(s) entry survived
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "proxy_servers:") {
			in = true
			headerIdx = len(out)
			out = append(out, line) // kept only if entries survive
			continue
		}
		if in {
			if strings.HasPrefix(t, "http:") || strings.HasPrefix(t, "https:") {
				continue
			}
			if t != "" && line[0] != ' ' && line[0] != '\t' {
				in = false
			} else {
				if t != "" {
					kept = true
				}
				out = append(out, line)
				continue
			}
		}
		out = append(out, line)
	}
	if !kept && headerIdx >= 0 {
		out = append(out[:headerIdx], out[headerIdx+1:]...)
	}
	return strings.Join(out, "\n")
}
