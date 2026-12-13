package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Tools returns the full list of supported package managers, including any
// user-added mirrors loaded from disk.
func Tools() []Tool {
	tools := []Tool{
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
	}
	custom := LoadCustomMirrors()
	for i := range tools {
		if adds, ok := custom[tools[i].Name]; ok {
			for _, a := range adds {
				a.Custom = true
				tools[i].Mirrors = append(tools[i].Mirrors, a)
			}
		}
	}
	for _, p := range LoadProxies() {
		p.Custom = true
		p.Proxy = true
		for i := range tools {
			tools[i].Mirrors = append(tools[i].Mirrors, p)
		}
	}
	return tools
}

// ---- PyPI ----

func pypiTool() Tool {
	return Tool{
		Name: "pypi",
		Desc: "Python package index (pip)",
		Mirrors: []Mirror{
			Mirror{Name: "Tsinghua TUNA", URL: "https://pypi.tuna.tsinghua.edu.cn/simple"},
			Mirror{Name: "Aliyun", URL: "https://mirrors.aliyun.com/pypi/simple/"},
			Mirror{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/pypi/simple/"},
			Mirror{Name: "NetEase 163", URL: "https://mirrors.163.com/pypi/simple/"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/pypi/simple"},
			Mirror{Name: "Shecan (Iran)", URL: "https://mirror-pypi.pkg.shecan.ir/simple/"},
			Mirror{Name: "Runflare (Iran)", URL: "https://mirror-pypi.runflare.com/simple"},
			Mirror{Name: "Pardisco (Iran)", URL: "https://mirrors.pardisco.co/pip/simple/"},
			Mirror{Name: "Parspack (Iran)", URL: "https://mirror.abrha.net/repository/pypi/simple"},
			Mirror{Name: "Liara (Iran)", URL: "https://package-mirror.liara.ir/repository/pypi/simple"},
			Mirror{Name: "Chabokan (Iran)", URL: "https://mirror2.chabokan.net/pypi/simple/"},
		},
		Files: []string{
			filepath.Join(home(), ".config", "pip", "pip.conf"),
			filepath.Join(home(), ".pip", "pip.conf"),
		},
		Current: func() (string, error) {
			if out, err := sh("pip", "config", "get", "global.index-url"); err == nil && out != "" {
				return out, nil
			}
			for _, p := range []string{
				filepath.Join(home(), ".config", "pip", "pip.conf"),
				filepath.Join(home(), ".pip", "pip.conf"),
			} {
				if s, err := iniGet(p, "global", "index-url"); err == nil && s != "" {
					return s, nil
				}
			}
			return "", fmt.Errorf("default (https://pypi.org/simple)")
		},
		Apply: func(url string) (string, error) {
			if _, err := sh("pip", "config", "set", "global.index-url", url); err == nil {
				return "pip config set global.index-url " + url, nil
			}
			p := filepath.Join(home(), ".config", "pip", "pip.conf")
			if err := iniSet(p, "global", "index-url", url); err != nil {
				return "", err
			}
			return "wrote " + p, nil
		},
		CurrentProxy: func() (string, error) {
			if out, err := sh("pip", "config", "get", "global.proxy"); err == nil && out != "" {
				return out, nil
			}
			for _, p := range []string{
				filepath.Join(home(), ".config", "pip", "pip.conf"),
				filepath.Join(home(), ".pip", "pip.conf"),
			} {
				if s, err := iniGet(p, "global", "proxy"); err == nil && s != "" {
					return s, nil
				}
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			if _, err := sh("pip", "config", "set", "global.proxy", url); err == nil {
				return "pip config set global.proxy " + url, nil
			}
			p := filepath.Join(home(), ".config", "pip", "pip.conf")
			if err := iniSet(p, "global", "proxy", url); err != nil {
				return "", err
			}
			return "wrote " + p, nil
		},
		UnsetProxy: func() (string, error) {
			if _, err := sh("pip", "config", "unset", "global.proxy"); err == nil {
				return "pip config unset global.proxy", nil
			}
			for _, p := range []string{
				filepath.Join(home(), ".config", "pip", "pip.conf"),
				filepath.Join(home(), ".pip", "pip.conf"),
			} {
				if s, err := iniUnset(p, "global", "proxy"); err == nil {
					if err := writeFile(p, s); err != nil {
						return "", err
					}
					return "wrote " + p, nil
				}
			}
			return "", fmt.Errorf("nothing to unset")
		},
		Unset: func() (string, error) {
			if _, err := sh("pip", "config", "unset", "global.index-url"); err == nil {
				return "pip config unset global.index-url", nil
			}
			for _, p := range []string{
				filepath.Join(home(), ".config", "pip", "pip.conf"),
				filepath.Join(home(), ".pip", "pip.conf"),
			} {
				if s, err := iniUnset(p, "global", "index-url"); err == nil {
					if err := writeFile(p, s); err != nil {
						return "", err
					}
					return "wrote " + p, nil
				}
			}
			return "", fmt.Errorf("nothing to unset")
		},
	}
}

// npmFiles lists .npmrc locations (user + global prefix) mutated by npm/npx.
func npmFiles() []string {
	files := []string{filepath.Join(home(), ".npmrc")}
	if out, err := sh("npm", "config", "get", "globalconfig"); err == nil && out != "" {
		files = append(files, out)
	}
	return files
}

// ---- npm ----

func npmTool() Tool {
	return Tool{
		Name: "npm",
		Desc: "Node.js package registry",
		Mirrors: []Mirror{
			Mirror{Name: "npmmirror (Taobao)", URL: "https://registry.npmmirror.com"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/npm/"},
			Mirror{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/npm/"},
			Mirror{Name: "Tencent Cloud", URL: "https://mirrors.cloud.tencent.com/npm/"},
			Mirror{Name: "Shecan (Iran)", URL: "https://mirror-npm.pkg.shecan.ir/"},
			Mirror{Name: "Runflare (Iran)", URL: "https://mirror-npm.runflare.com/"},
			Mirror{Name: "Pardisco (Iran)", URL: "https://mirrors.pardisco.co/npm"},
			Mirror{Name: "Liara (Iran)", URL: "https://package-mirror.liara.ir/repository/npm/"},
			Mirror{Name: "IranServer (Iran)", URL: "https://npm.iranserver.com/repository/npm/"},
			Mirror{Name: "Chrepo (Iran)", URL: "https://npm.chrepo.ir/"},
		},
		Files: npmFiles(),
		Current: func() (string, error) {
			out, err := sh("npm", "config", "get", "registry")
			if err != nil || out == "" {
				return "", fmt.Errorf("default (https://registry.npmjs.org)")
			}
			return out, nil
		},
		Apply: func(url string) (string, error) {
			if _, err := sh("npm", "config", "set", "registry", url); err != nil {
				return "", err
			}
			return "npm config set registry " + url, nil
		},
		Unset: func() (string, error) {
			if _, err := sh("npm", "config", "delete", "registry"); err != nil {
				return "", err
			}
			return "npm config delete registry", nil
		},
		CurrentProxy: func() (string, error) {
			out, err := sh("npm", "config", "get", "https-proxy")
			if err != nil || out == "" || out == "null" {
				return "", fmt.Errorf("no proxy set")
			}
			return out, nil
		},
		ApplyProxy: func(url string) (string, error) {
			if _, err := sh("npm", "config", "set", "proxy", url); err != nil {
				return "", err
			}
			if _, err := sh("npm", "config", "set", "https-proxy", url); err != nil {
				return "", err
			}
			return "npm config set proxy/https-proxy " + url, nil
		},
		UnsetProxy: func() (string, error) {
			if _, err := sh("npm", "config", "delete", "proxy"); err != nil {
				return "", err
			}
			if _, err := sh("npm", "config", "delete", "https-proxy"); err != nil {
				return "", err
			}
			return "npm config delete proxy/https-proxy", nil
		},
	}
}

// ---- npx (shares npm's registry) ----

func npxTool() Tool {
	return Tool{
		Name:    "npx",
		Desc:    "npx uses the npm registry",
		Mirrors: npmTool().Mirrors,
		Files:   npmFiles(),
		Current: func() (string, error) {
			out, err := sh("npm", "config", "get", "registry")
			if err != nil || out == "" {
				return "", fmt.Errorf("default (https://registry.npmjs.org)")
			}
			return out, nil
		},
		Apply: func(url string) (string, error) {
			if _, err := sh("npm", "config", "set", "registry", url); err != nil {
				return "", err
			}
			return "npm config set registry " + url + "  (npx uses the same registry)", nil
		},
		Unset: func() (string, error) {
			if _, err := sh("npm", "config", "delete", "registry"); err != nil {
				return "", err
			}
			return "npm config delete registry  (npx uses the same registry)", nil
		},
		CurrentProxy: npmTool().CurrentProxy,
		ApplyProxy:   npmTool().ApplyProxy,
		UnsetProxy:   npmTool().UnsetProxy,
	}
}

// ---- bun ----

func bunTool() Tool {
	cfg := filepath.Join(home(), ".bunfig.toml")
	return Tool{
		Name: "bun",
		Desc: "Bun package registry (~/.bunfig.toml)",
		Mirrors: []Mirror{
			Mirror{Name: "npmmirror (Taobao)", URL: "https://registry.npmmirror.com"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/npm/"},
			Mirror{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/npm/"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			data, err := readFile(cfg)
			if err != nil {
				return "", fmt.Errorf("default (https://registry.npmjs.org)")
			}
			for _, line := range strings.Split(data, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "registry") &&
					strings.Contains(line, "=") && !strings.Contains(line, "#") {
					parts := strings.SplitN(line, "=", 2)
					v := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
					if v != "" {
						return v, nil
					}
				}
			}
			return "", fmt.Errorf("default (https://registry.npmjs.org)")
		},
		Apply: func(url string) (string, error) {
			data, _ := readFile(cfg)
			var lines []string
			replaced := false
			for _, line := range strings.Split(data, "\n") {
				t := strings.TrimSpace(line)
				if strings.HasPrefix(t, "registry") && strings.Contains(line, "=") && !strings.Contains(line, "#") {
					lines = append(lines, "registry = \""+url+"\"")
					replaced = true
					continue
				}
				lines = append(lines, line)
			}
			if !replaced {
				if len(strings.TrimSpace(data)) > 0 {
					lines = append(lines, "")
				}
				lines = append(lines, "[install]", "registry = \""+url+"\"")
			}
			if err := writeFile(cfg, strings.Join(lines, "\n")); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		Unset: func() (string, error) {
			data, _ := readFile(cfg)
			var out []string
			removed := false
			for _, line := range strings.Split(data, "\n") {
				t := strings.TrimSpace(line)
				if strings.HasPrefix(t, "registry") && strings.Contains(line, "=") && !strings.Contains(line, "#") {
					removed = true
					continue
				}
				out = append(out, line)
			}
			if !removed {
				return "", fmt.Errorf("nothing to unset")
			}
			if err := writeFile(cfg, strings.Join(out, "\n")); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
	}
}

// ---- cargo (rust) ----

func cargoTool() Tool {
	cfg := filepath.Join(home(), ".cargo", "config.toml")
	return Tool{
		Name: "cargo",
		Desc: "Rust crate registry (~/.cargo/config.toml)",
		Mirrors: []Mirror{
			Mirror{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/crates.io-index/"},
			Mirror{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/crates.io-index/"},
			Mirror{Name: "Rust China (rsproxy)", URL: "https://rsproxy.cn/index"},
			Mirror{Name: "SJTU", URL: "https://mirrors.sjtug.sjtu.edu.cn/crates.io-index/"},
			Mirror{Name: "DevNeeds (Iran)", URL: "https://cargo.devneeds.ir/"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			data, err := readFile(cfg)
			if err != nil {
				return "", fmt.Errorf("default (https://index.crates.io)")
			}
			re := regexp.MustCompile(`(?m)^\s*registry\s*=\s*"([^"]+)"`)
			if m := re.FindStringSubmatch(data); m != nil {
				return m[1], nil
			}
			return "", fmt.Errorf("default (https://index.crates.io)")
		},
		Apply: func(url string) (string, error) {
			registry := url
			if strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "sparse+") {
				registry = "sparse+" + url
			}
			repl := map[string]string{
				"[source.crates-io]": "replace-with = \"mirror\"",
				"[source.mirror]":    "registry = \"" + registry + "\"",
			}
			data, _ := readFile(cfg)
			if strings.TrimSpace(data) == "" {
				data = "[source.crates-io]\n"
			}
			out := replaceTomlSections(data, repl)
			if err := writeFile(cfg, out); err != nil {
				return "", err
			}
			return "wrote crate registry -> " + registry, nil
		},
		Unset: func() (string, error) {
			data, _ := readFile(cfg)
			out := removeTomlSections(data, "[source.crates-io]", "[source.mirror]")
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
			re := regexp.MustCompile(`(?m)^\[http\]\s*\n\s*proxy\s*=\s*"([^"]+)"`)
			if m := re.FindStringSubmatch(data); m != nil {
				return m[1], nil
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			data, _ := readFile(cfg)
			out := setTomlKeyInSection(data, "[http]", "proxy", `"`+url+`"`)
			if err := writeFile(cfg, out); err != nil {
				return "", err
			}
			return "wrote crate http proxy -> " + url, nil
		},
		UnsetProxy: func() (string, error) {
			data, _ := readFile(cfg)
			out := removeTomlKey(data, "[http]", "proxy")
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

// ---- docker ----

func dockerTool() Tool {
	cfg := "/etc/docker/daemon.json"
	return Tool{
		Name:      "docker",
		Desc:      "Docker daemon registry-mirrors (/etc/docker/daemon.json)",
		NeedsRoot: true,
		Mirrors: []Mirror{
			Mirror{Name: "USTC", URL: "https://docker.mirrors.ustc.edu.cn"},
			Mirror{Name: "Tencent Cloud", URL: "https://mirror.ccs.tencentyun.com"},
			Mirror{Name: "NetEase 163", URL: "https://hub-mirror.c.163.com"},
			Mirror{Name: "Shecan (Iran)", URL: "https://mirror-docker.pkg.shecan.ir/"},
			Mirror{Name: "Runflare (Iran)", URL: "https://mirror-docker.runflare.com"},
			Mirror{Name: "Pardisco (Iran)", URL: "https://mirrors.pardisco.co"},
			Mirror{Name: "ArvanCloud (Iran)", URL: "https://docker.arvancloud.ir/"},
			Mirror{Name: "Liara (Iran)", URL: "https://docker-mirror.liara.ir"},
			Mirror{Name: "IranServer (Iran)", URL: "https://docker.iranserver.com"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				return "", fmt.Errorf("unset or no daemon.json")
			}
			if arr, ok := m["registry-mirrors"].([]any); ok && len(arr) > 0 {
				if s, ok := arr[0].(string); ok {
					return s, nil
				}
			}
			return "", fmt.Errorf("unset")
		},
		Apply: func(url string) (string, error) {
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				m = map[string]any{}
			}
			m["registry-mirrors"] = []string{url}
			if err := writeJSON(cfg, m); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — run with sudo and restart docker", cfg)
				}
				return "", err
			}
			return "wrote " + cfg + " (restart docker: systemctl restart docker)", nil
		},
		Unset: func() (string, error) {
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				return "", fmt.Errorf("nothing to unset")
			}
			if _, ok := m["registry-mirrors"]; !ok {
				return "", fmt.Errorf("nothing to unset")
			}
			delete(m, "registry-mirrors")
			if err := writeJSON(cfg, m); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — run with sudo", cfg)
				}
				return "", err
			}
			return "wrote " + cfg + " (restart docker: systemctl restart docker)", nil
		},
		CurrentProxy: func() (string, error) {
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				return "", fmt.Errorf("no proxy set")
			}
			if px, ok := m["proxies"].(map[string]any); ok {
				if s, ok := px["http-proxy"].(string); ok && s != "" {
					return s, nil
				}
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				m = map[string]any{}
			}
			m["proxies"] = map[string]any{"http-proxy": url, "https-proxy": url}
			if err := writeJSON(cfg, m); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — run with sudo and restart docker", cfg)
				}
				return "", err
			}
			return "wrote " + cfg + " (restart docker: systemctl restart docker)", nil
		},
		UnsetProxy: func() (string, error) {
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				return "", fmt.Errorf("nothing to unset")
			}
			if _, ok := m["proxies"]; !ok {
				return "", fmt.Errorf("nothing to unset")
			}
			delete(m, "proxies")
			if err := writeJSON(cfg, m); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — run with sudo", cfg)
				}
				return "", err
			}
			return "wrote " + cfg + " (restart docker: systemctl restart docker)", nil
		},
	}
}

// ---- composer (php) ----

func composerTool() Tool {
	cfg := filepath.Join(home(), ".config", "composer", "config.json")
	return Tool{
		Name: "composer",
		Desc: "PHP Composer Packagist mirror",
		Mirrors: []Mirror{
			Mirror{Name: "Aliyun", URL: "https://mirrors.aliyun.com/composer/"},
			Mirror{Name: "Tencent Cloud", URL: "https://mirrors.cloud.tencent.com/composer/"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/php/"},
			Mirror{Name: "Runflare (Iran)", URL: "https://mirror-composer.runflare.com"},
			Mirror{Name: "Liara (Iran)", URL: "https://package-mirror.liara.ir/repository/composer/"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			if out, err := sh("composer", "config", "-g", "repo.packagist.url"); err == nil && out != "" {
				return out, nil
			}
			var m map[string]any
			if err := readJSON(cfg, &m); err == nil {
				if repos, ok := m["repos"].(map[string]any); ok {
					if p, ok := repos["packagist"].(map[string]any); ok {
						if u, ok := p["url"].(string); ok && u != "" {
							return u, nil
						}
					}
				}
			}
			return "", fmt.Errorf("default (https://repo.packagist.org)")
		},
		Apply: func(url string) (string, error) {
			if _, err := sh("composer", "config", "-g", "repo.packagist", "composer", url); err == nil {
				return "composer config -g repo.packagist composer " + url, nil
			}
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				m = map[string]any{}
			}
			repos, _ := m["repos"].(map[string]any)
			if repos == nil {
				repos = map[string]any{}
			}
			repos["packagist"] = map[string]any{"type": "composer", "url": url}
			m["repos"] = repos
			if err := writeJSON(cfg, m); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		Unset: func() (string, error) {
			if _, err := sh("composer", "config", "-g", "--unset", "repo.packagist"); err == nil {
				return "composer config -g --unset repo.packagist", nil
			}
			var m map[string]any
			if err := readJSON(cfg, &m); err != nil {
				return "", fmt.Errorf("nothing to unset")
			}
			repos, _ := m["repos"].(map[string]any)
			if repos == nil {
				return "", fmt.Errorf("nothing to unset")
			}
			if _, ok := repos["packagist"]; !ok {
				return "", fmt.Errorf("nothing to unset")
			}
			delete(repos, "packagist")
			if len(repos) == 0 {
				delete(m, "repos")
			} else {
				m["repos"] = repos
			}
			if err := writeJSON(cfg, m); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
	}
}

// ---- go ----

func goTool() Tool {
	return Tool{
		Name: "go",
		Desc: "Go module proxy (GOPROXY)",
		Files: []string{
			filepath.Join(home(), ".config", "go", "env"),
		},
		Mirrors: []Mirror{
			Mirror{Name: "goproxy.cn (Qiniu)", URL: "https://goproxy.cn,direct"},
			Mirror{Name: "Aliyun", URL: "https://mirrors.aliyun.com/goproxy/,direct"},
			Mirror{Name: "Tencent Cloud", URL: "https://mirrors.cloud.tencent.com/goproxy/,direct"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/goproxy/,direct"},
			Mirror{Name: "Shecan (Iran)", URL: "https://mirror-go.pkg.shecan.ir/,direct"},
			Mirror{Name: "Pardisco (Iran)", URL: "https://mirrors.pardisco.co/go"},
		},
		Current: func() (string, error) {
			out, err := sh("go", "env", "GOPROXY")
			if err != nil || out == "" {
				return "", fmt.Errorf("default (https://proxy.golang.org,direct)")
			}
			return out, nil
		},
		Apply: func(url string) (string, error) {
			if _, err := sh("go", "env", "-w", "GOPROXY="+url); err != nil {
				return "", err
			}
			return "go env -w GOPROXY=" + url, nil
		},
		Unset: func() (string, error) {
			if _, err := sh("go", "env", "-u", "GOPROXY"); err != nil {
				return "", err
			}
			return "go env -u GOPROXY", nil
		},
	}
}

// ---- apt ----

func aptTool() Tool {
	return Tool{
		Name:      "apt",
		Desc:      "APT sources list (per-distro)",
		NeedsRoot: true,
		Mirrors: []Mirror{
			Mirror{Name: "Aliyun", URL: "https://mirrors.aliyun.com/ubuntu/"},
			Mirror{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/ubuntu/"},
			Mirror{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn/ubuntu/"},
			Mirror{Name: "Tencent Cloud", URL: "https://mirrors.cloud.tencent.com/ubuntu/"},
			Mirror{Name: "ArvanCloud (Iran)", URL: "https://mirror.arvancloud.ir/ubuntu/"},
			Mirror{Name: "IranServer (Iran)", URL: "https://mirror.iranserver.com/ubuntu/"},
			Mirror{Name: "Liara-Qom (Iran)", URL: "https://linux-mirror.liara.ir/repository/ubuntu/"},
			Mirror{Name: "AminIDC (Iran)", URL: "https://mirror.aminidc.com/ubuntu/"},
			Mirror{Name: "LinuxMirrors (Iran)", URL: "https://repo.linuxmirrors.ir/ubuntu/"},
			Mirror{Name: "Pishgaman (Iran)", URL: "https://ubuntu.pishgaman.net/ubuntu/"},
			Mirror{Name: "ParsHost (Iran)", URL: "https://ubuntu.pars.host/ubuntu/"},
			Mirror{Name: "MobinHost (Iran)", URL: "https://ubuntu.mobinhost.com/ubuntu/"},
			Mirror{Name: "DimitCloud (Iran)", URL: "https://mirrors.ubuntu.dimit.cloud/ubuntu/"},
			Mirror{Name: "FamaServer (Iran)", URL: "https://mirror.famaserver.com/ubuntu/"},
			Mirror{Name: "Sindad (Iran)", URL: "https://ir.ubuntu.sindad.cloud/ubuntu/"},
			Mirror{Name: "IUT (Iran)", URL: "http://repo.iut.ac.ir/repo/Ubuntu/"},
		},
		Files: []string{
			"/etc/apt/sources.list",
			"/etc/apt/sources.list.d/ubuntu.sources",
			"/etc/apt/sources.list.d/debian.sources",
			"/etc/apt/sources.list.d/mirror.list",
			aptProxyFile,
		},
		Current: func() (string, error) {
			host := defaultMirrorHost()
			if host != "" {
				return host, nil
			}
			return "", fmt.Errorf("no known mirror found in sources")
		},
		Apply: func(url string) (string, error) {
			id, codename := distroInfo()
			if codename == "" {
				return "", fmt.Errorf("could not read VERSION_CODENAME from /etc/os-release")
			}
			base := urlTrimSlash(url)
			if id == "debian" {
				base = strings.Replace(base, "/ubuntu", "/debian", 1)
				if !strings.Contains(base, "/debian") {
					base += "/debian"
				}
			}
			secURL := aptSecurityMirror(base, id)
			components := "main restricted universe multiverse"
			if id == "debian" {
				components = "main contrib non-free non-free-firmware"
			}
			target := "/etc/apt/sources.list.d/ubuntu.sources"
			if id == "debian" {
				target = "/etc/apt/sources.list.d/debian.sources"
			}
			var content string
			if secURL == base {
				suites := codename + " " + codename + "-updates " + codename + "-security"
				if id != "debian" {
					suites += " " + codename + "-backports"
				}
				content = aptDeb822(base, suites, components)
			} else {
				suites := codename + " " + codename + "-updates"
				if id != "debian" {
					suites += " " + codename + "-backports"
				}
				content = aptDeb822(base, suites, components) + "\n" +
					aptDeb822(secURL, codename+"-security", components)
			}
			if err := writeFile(target, content); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — run with sudo", target)
				}
				return "", err
			}
			return "wrote " + target + "\n" + strings.TrimSpace(content), nil
		},
		Unset: func() (string, error) {
			removed := []string{}
			for _, target := range []string{
				"/etc/apt/sources.list.d/ubuntu.sources",
				"/etc/apt/sources.list.d/debian.sources",
				"/etc/apt/sources.list.d/mirror.list",
			} {
				err := os.Remove(target)
				if err == nil {
					removed = append(removed, target)
					continue
				}
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied removing %s — run with sudo", target)
				}
			}
			if len(removed) == 0 {
				return "", fmt.Errorf("nothing to unset")
			}
			return "removed " + strings.Join(removed, ", "), nil
		},
		CurrentProxy: func() (string, error) {
			data, err := readFile(aptProxyFile)
			if err != nil {
				return "", fmt.Errorf("no proxy set")
			}
			for _, line := range strings.Split(data, "\n") {
				ls := strings.TrimSpace(line)
				if strings.HasPrefix(ls, `Acquire::http::Proxy`) {
					if i := strings.Index(ls, `"`); i >= 0 {
						if j := strings.LastIndex(ls, `"`); j > i {
							return ls[i+1 : j], nil
						}
					}
				}
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			content := "Acquire::http::Proxy \"" + url + "\";\n" +
				"Acquire::https::Proxy \"" + url + "\";\n"
			if err := writeFile(aptProxyFile, content); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — run with sudo", aptProxyFile)
				}
				return "", err
			}
			return "wrote " + aptProxyFile, nil
		},
		UnsetProxy: func() (string, error) {
			err := os.Remove(aptProxyFile)
			if err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied removing %s — run with sudo", aptProxyFile)
				}
				if os.IsNotExist(err) {
					return "", fmt.Errorf("nothing to unset")
				}
				return "", err
			}
			return "removed " + aptProxyFile, nil
		},
	}
}

// aptProxyFile is the apt.conf.d fragment miro writes for proxies. The 99
// prefix makes it win over earlier fragments.
const aptProxyFile = "/etc/apt/apt.conf.d/99miro-proxy.conf"

// aptDeb822 renders one deb822 stanza.
func aptDeb822(uri, suites, components string) string {
	return "Types: deb\n" +
		"URIs: " + uri + "\n" +
		"Suites: " + suites + "\n" +
		"Components: " + components + "\n" +
		"Enabled: yes\n"
}

// aptSecurityMirror returns the security base for the given main mirror.
func aptSecurityMirror(base, id string) string {
	for _, m := range aptSecurityOverrides {
		if strings.HasPrefix(base, m.main) {
			return urlTrimSlash(m.sec)
		}
	}
	if strings.Contains(base, "archive.ubuntu.com") || strings.Contains(base, "security.ubuntu.com") {
		return "https://security.ubuntu.com/ubuntu"
	}
	if id == "debian" && strings.Contains(base, "deb.debian.org") {
		return "https://security.debian.org/debian-security"
	}
	return base
}

var aptSecurityOverrides = []struct{ main, sec string }{
	{"http://mirror.shatel.ir/ubuntu", "http://mirror.shatel.ir/ubuntu-security"},
	{"https://linux-mirror.liara.ir/repository/ubuntu", "https://linux-mirror.liara.ir/repository/ubuntu-security"},
}

func distroInfo() (id, codename string) {
	data, err := readFile("/etc/os-release")
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, "ID=") {
			id = strings.Trim(strings.TrimPrefix(line, "ID="), `"`)
		}
		if strings.HasPrefix(line, "VERSION_CODENAME=") {
			codename = strings.Trim(strings.TrimPrefix(line, "VERSION_CODENAME="), `"`)
		}
	}
	return id, codename
}

func defaultMirrorHost() string {
	// deb822 files first (Ubuntu 24.04+ default): URIs: is authoritative.
	for _, p := range []string{
		"/etc/apt/sources.list.d/ubuntu.sources",
		"/etc/apt/sources.list.d/debian.sources",
	} {
		data, err := readFile(p)
		if err != nil {
			continue
		}
		if u := deb822FirstURI(data); u != "" {
			return u
		}
	}
	known := map[string]string{
		"mirrors.aliyun.com":                  "https://mirrors.aliyun.com",
		"mirrors.ustc.edu.cn":                 "https://mirrors.ustc.edu.cn",
		"mirrors.tuna.tsinghua.edu.cn":        "https://mirrors.tuna.tsinghua.edu.cn",
		"mirrors.cloud.tencent.com":           "https://mirrors.cloud.tencent.com",
		"repo.huaweicloud.com":                "https://repo.huaweicloud.com",
		"mirrors.aliyun.com/ubuntu":           "https://mirrors.aliyun.com/ubuntu/",
		"mirrors.ustc.edu.cn/ubuntu":          "https://mirrors.ustc.edu.cn/ubuntu/",
		"mirrors.tuna.tsinghua.edu.cn/ubuntu": "https://mirrors.tuna.tsinghua.edu.cn/ubuntu/",
	}
	paths := []string{"/etc/apt/sources.list"}
	entries, err := os.ReadDir("/etc/apt/sources.list.d")
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				paths = append(paths, filepath.Join("/etc/apt/sources.list.d", e.Name()))
			}
		}
	}
	for _, p := range paths {
		data, err := readFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(data, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "deb ") && !strings.HasPrefix(line, "deb\t") {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				for pat, label := range known {
					if strings.Contains(parts[1], pat) {
						return label
					}
				}
				return parts[1]
			}
		}
	}
	return ""
}

// deb822FirstURI returns the first URI in a deb822 stanza.
func deb822FirstURI(data string) string {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "URIs:") {
			fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, "URIs:")))
			if len(fields) > 0 {
				return fields[0]
			}
		}
	}
	return ""
}

// ---- uv ----

func uvTool() Tool {
	cfg := filepath.Join(home(), ".config", "uv", "uv.toml")
	return Tool{
		Name: "uv",
		Desc: "uv (python) default index",
		Mirrors: []Mirror{
			Mirror{Name: "Tsinghua TUNA", URL: "https://pypi.tuna.tsinghua.edu.cn/simple"},
			Mirror{Name: "Aliyun", URL: "https://mirrors.aliyun.com/pypi/simple/"},
			Mirror{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/pypi/simple/"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/pypi/simple"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			if out, err := sh("uv", "config", "get", "index-url"); err == nil && out != "" {
				return out, nil
			}
			if s, err := iniGet(cfg, "global", "index-url"); err == nil && s != "" {
				return s, nil
			}
			return "", fmt.Errorf("default (https://pypi.org/simple)")
		},
		Apply: func(url string) (string, error) {
			if _, err := sh("uv", "config", "set", "index-url", url); err == nil {
				return "uv config set index-url " + url, nil
			}
			if err := iniSet(cfg, "global", "index-url", url); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		Unset: func() (string, error) {
			if _, err := sh("uv", "config", "unset", "index-url"); err == nil {
				return "uv config unset index-url", nil
			}
			if s, err := iniUnset(cfg, "global", "index-url"); err == nil {
				if err := writeFile(cfg, s); err != nil {
					return "", err
				}
				return "wrote " + cfg, nil
			}
			return "", fmt.Errorf("nothing to unset")
		},
		CurrentProxy: func() (string, error) {
			if s, err := uvTomlGet(cfg, "http-proxy"); err == nil && s != "" {
				return s, nil
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			if _, err := sh("uv", "config", "set", "http-proxy", url); err != nil {
				if werr := uvTomlSet(cfg, "http-proxy", url); werr != nil {
					return "", werr
				}
			}
			if _, err := sh("uv", "config", "set", "https-proxy", url); err != nil {
				if werr := uvTomlSet(cfg, "https-proxy", url); werr != nil {
					return "", werr
				}
			}
			return "uv config set http-proxy/https-proxy " + url, nil
		},
		UnsetProxy: func() (string, error) {
			removed := false
			for _, k := range []string{"http-proxy", "https-proxy"} {
				if _, err := sh("uv", "config", "unset", k); err == nil {
					removed = true
					continue
				}
				if uvTomlRemove(cfg, k) {
					removed = true
				}
			}
			if !removed {
				return "", fmt.Errorf("nothing to unset")
			}
			return "uv config unset http-proxy/https-proxy", nil
		},
	}
}

// uvTomlGet reads a top-level string key from uv.toml (no [section]).
func uvTomlGet(path, key string) (string, error) {
	data, err := readFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") {
			break // keys are top-level only; stop at first section
		}
		if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
			return strings.Trim(strings.TrimSpace(ls[i+1:]), `"`), nil
		}
	}
	return "", nil
}

// uvTomlSet sets a top-level string key in uv.toml, preserving other content.
func uvTomlSet(path, key, value string) error {
	data, _ := readFile(path)
	var out []string
	replaced := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if !replaced && !strings.HasPrefix(ls, "[") {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
				out = append(out, key+" = \""+value+"\"")
				replaced = true
				continue
			}
		}
		out = append(out, line)
	}
	if !replaced {
		// insert before the first section header (or append at end)
		idx := len(out)
		for i, l := range out {
			if strings.HasPrefix(strings.TrimSpace(l), "[") {
				idx = i
				break
			}
		}
		newline := key + " = \"" + value + "\""
		out = append(out[:idx:idx], newline)
		out = append(out, out[idx:]...)
	}
	return writeFile(path, strings.Join(out, "\n"))
}

// uvTomlRemove drops a top-level key line from uv.toml.
func uvTomlRemove(path, key string) bool {
	data, err := readFile(path)
	if err != nil {
		return false
	}
	var out []string
	removed := false
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if !strings.HasPrefix(ls, "[") {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
				removed = true
				continue
			}
		}
		out = append(out, line)
	}
	if !removed {
		return false
	}
	_ = writeFile(path, strings.Join(out, "\n"))
	return true
}

// avoid unused import warnings on some build tags
var _ = runtime.GOOS
