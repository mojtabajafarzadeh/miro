package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Tools returns the full list of supported package managers, including any
// user-added mirrors loaded from disk.
func Tools() []Tool {
	tools := baseTools()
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
			if tools[i].NoProxy {
				continue // e.g. dns: an HTTP proxy cannot be applied there
			}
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
		Files: pipConfigFiles(),
		Ping:  probePinger("pypi"),
		Current: func() (string, error) {
			if out, err := sh("pip", "config", "get", "global.index-url"); err == nil && out != "" {
				return out, nil
			}
			for _, p := range pipConfigFiles() {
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
			p := pipConfigFiles()[0]
			if err := iniSet(p, "global", "index-url", url); err != nil {
				return "", err
			}
			return "wrote " + p, nil
		},
		CurrentProxy: func() (string, error) {
			if out, err := sh("pip", "config", "get", "global.proxy"); err == nil && out != "" {
				return out, nil
			}
			for _, p := range pipConfigFiles() {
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
			p := pipConfigFiles()[0]
			if err := iniSet(p, "global", "proxy", url); err != nil {
				return "", err
			}
			return "wrote " + p, nil
		},
		UnsetProxy: func() (string, error) {
			if _, err := sh("pip", "config", "unset", "global.proxy"); err == nil {
				return "pip config unset global.proxy", nil
			}
			for _, p := range pipConfigFiles() {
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
			for _, p := range pipConfigFiles() {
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
		Ping:  probePinger("npm"),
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
		Ping:    probePinger("npx"),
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

type bunRegistryForm int

const (
	bunFormNone bunRegistryForm = iota
	bunFormPlain
	bunFormTable
	bunFormDotted
	bunFormInline
)

func (f bunRegistryForm) String() string {
	switch f {
	case bunFormTable:
		return "[install.registry] table"
	case bunFormDotted:
		return "dotted install.registry key"
	case bunFormInline:
		return "inline table"
	}
	return "plain string"
}

// tomlSplitComment splits a TOML line at the first '#' outside a string.
func tomlSplitComment(s string) (string, string) {
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '"' && escaped {
				escaped = false
				continue
			}
			if quote == '"' && c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '#':
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// tomlQuoted advances string state; it reports whether c was consumed inside
// a quoted string (or opened one).
func tomlQuoted(c byte, quote *byte, escaped *bool) bool {
	if *quote != 0 {
		if *quote == '"' && *escaped {
			*escaped = false
			return true
		}
		if *quote == '"' && c == '\\' {
			*escaped = true
			return true
		}
		if c == *quote {
			*quote = 0
		}
		return true
	}
	if c == '"' || c == '\'' {
		*quote = c
		return true
	}
	return false
}

// tomlTopLevelIndex returns the first target at nesting depth zero outside
// strings, or -1.
func tomlTopLevelIndex(s string, target byte) int {
	var quote byte
	escaped := false
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if tomlQuoted(c, &quote, &escaped) {
			continue
		}
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		default:
			if c == target && depth == 0 {
				return i
			}
		}
	}
	return -1
}

// tomlSplitTopLevel splits s on sep outside strings and nested tables.
func tomlSplitTopLevel(s string, sep byte) []string {
	var out []string
	start := 0
	var quote byte
	escaped := false
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if tomlQuoted(c, &quote, &escaped) {
			continue
		}
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		default:
			if c == sep && depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// tomlInlineInner returns the body of a single inline table value.
func tomlInlineInner(value string) (string, bool) {
	value, _ = tomlSplitComment(value)
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "{") {
		return "", false
	}
	var quote byte
	escaped := false
	depth := 0
	for i := 0; i < len(value); i++ {
		c := value[i]
		if tomlQuoted(c, &quote, &escaped) {
			continue
		}
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				if strings.TrimSpace(value[i+1:]) != "" {
					return "", false
				}
				return value[1:i], true
			}
		}
	}
	return "", false
}

// tomlInlineFind returns the raw value of key in an inline table.
func tomlInlineFind(value, key string) (string, bool) {
	inner, ok := tomlInlineInner(value)
	if !ok {
		return "", false
	}
	for _, field := range tomlSplitTopLevel(inner, ',') {
		eq := tomlTopLevelIndex(field, '=')
		if eq < 0 {
			continue
		}
		k := strings.TrimSpace(field[:eq])
		if unquoted, err := strconv.Unquote(k); err == nil {
			k = unquoted
		} else {
			k = strings.Trim(k, `"'`)
		}
		if k == key {
			return strings.TrimSpace(field[eq+1:]), true
		}
	}
	return "", false
}

// bunRegistryInfo reads the registry URL from every Bun config form and
// reports which form the file uses. Plain [install] registry strings are
// editable; [install.registry], dotted keys and inline tables are read but
// left alone by Apply/Unset so tokens and table values are never lost.
func bunRegistryInfo(data string) (string, bunRegistryForm, bool) {
	if exists, _ := tomlSectionState(data, "[install.registry]"); exists {
		if v, ok := tomlSectionValue(data, "[install.registry]", "url"); ok {
			return v, bunFormTable, true
		}
		return "", bunFormTable, true
	}
	section := ""
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if h, ok := tomlHeader(ls); ok {
			section = h
			continue
		}
		if ls == "" || strings.HasPrefix(ls, "#") {
			continue
		}
		eq := strings.IndexByte(ls, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(ls[:eq])
		raw := strings.TrimSpace(ls[eq+1:])
		switch section {
		case "":
			switch key {
			case "install.registry", "install.registry.url":
				if key == "install.registry.url" {
					return tomlValue(raw), bunFormDotted, true
				}
				if strings.HasPrefix(strings.TrimSpace(raw), "{") {
					if v, ok := tomlInlineFind(raw, "url"); ok {
						return tomlValue(v), bunFormDotted, true
					}
					return "", bunFormDotted, true
				}
				return tomlValue(raw), bunFormDotted, true
			case "install":
				if reg, ok := tomlInlineFind(raw, "registry"); ok {
					if strings.HasPrefix(strings.TrimSpace(reg), "{") {
						if v, ok := tomlInlineFind(reg, "url"); ok {
							return tomlValue(v), bunFormInline, true
						}
						return "", bunFormInline, true
					}
					return tomlValue(reg), bunFormInline, true
				}
			}
		case "[install]":
			switch key {
			case "registry.url":
				return tomlValue(raw), bunFormDotted, true
			case "registry":
				if strings.HasPrefix(strings.TrimSpace(raw), "{") {
					if v, ok := tomlInlineFind(raw, "url"); ok {
						return tomlValue(v), bunFormInline, true
					}
					return "", bunFormInline, true
				}
				return tomlValue(raw), bunFormPlain, true
			}
		}
	}
	return "", bunFormNone, false
}

// setBunPlainRegistry updates a plain [install] registry string, preserving
// the line's indentation and trailing comment.
func setBunPlainRegistry(data, url string) string {
	var lines []string
	if data != "" {
		lines = strings.Split(data, "\n")
	}
	var out []string
	in, seen, done := false, false, false
	for _, line := range lines {
		ls := strings.TrimSpace(line)
		if h, ok := tomlHeader(ls); ok {
			if h == "[install]" {
				in, seen = true, true
			} else if in && !done {
				out = append(out, `registry = "`+url+`"`)
				done, in = true, false
			} else {
				in = false
			}
		} else if in && !done {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == "registry" {
				indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
				_, comment := tomlSplitComment(line[i+1:])
				replacement := indent + `registry = "` + url + `"`
				if comment != "" {
					replacement += " " + strings.TrimSpace(comment)
				}
				out = append(out, replacement)
				done = true
				continue
			}
		}
		out = append(out, line)
	}
	if in && !done {
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
		out = append(out, `registry = "`+url+`"`)
		done = true
	}
	if !done && !seen {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, "[install]", `registry = "`+url+`"`)
	}
	return strings.Join(out, "\n")
}

func bunTool() Tool {
	cfg := filepath.Join(home(), ".bunfig.toml")
	return Tool{
		Name: "bun",
		Desc: "Bun package registry (~/.bunfig.toml)",
		Ping: probePinger("bun"),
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
			if v, _, ok := bunRegistryInfo(data); ok && v != "" {
				return v, nil
			}
			return "", fmt.Errorf("default (https://registry.npmjs.org)")
		},
		Apply: func(url string) (string, error) {
			data, _ := readFile(cfg)
			if _, form, ok := bunRegistryInfo(data); ok && form != bunFormPlain {
				return "", fmt.Errorf("cannot update registry in %s: it uses a %s; edit the file manually", cfg, form)
			}
			out := setBunPlainRegistry(data, url)
			if err := writeFile(cfg, out); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		Unset: func() (string, error) {
			data, _ := readFile(cfg)
			_, form, ok := bunRegistryInfo(data)
			if !ok {
				return "", fmt.Errorf("nothing to unset")
			}
			if form != bunFormPlain {
				return "", fmt.Errorf("cannot unset registry in %s: it uses a %s; edit the file manually", cfg, form)
			}
			out := removeTomlKey(data, "[install]", "registry")
			if err := writeFile(cfg, out); err != nil {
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
		Ping: probePinger("cargo"),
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
			if v, ok := tomlSectionValue(data, "[source.mirror]", "registry"); ok && v != "" {
				return cargoMirrorURL(v), nil
			}
			return "", fmt.Errorf("default (https://index.crates.io)")
		},
		Apply: func(url string) (string, error) {
			registry := url
			if strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "sparse+") {
				registry = "sparse+" + url
			}
			data, _ := readFile(cfg)
			out, err := cargoApplyConfig(data, registry)
			if err != nil {
				return "", err
			}
			if err := writeFile(cfg, out); err != nil {
				return "", err
			}
			return "wrote crate registry -> " + registry, nil
		},
		Unset: func() (string, error) {
			data, _ := readFile(cfg)
			out := cargoUnsetConfig(data)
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

// cargoMirrorURL returns the mirror URL from a cargo registry value: cargo
// needs the sparse+ scheme prefix, the UI compares plain URLs.
func cargoMirrorURL(registry string) string {
	return strings.TrimPrefix(registry, "sparse+")
}

// cargoApplyConfig sets the mirror source in a cargo config.toml. It never
// overwrites someone else's source replacement (e.g. vendoring:
// replace-with = "vendored-sources"), which would break vendored builds.
func cargoApplyConfig(data, registry string) (string, error) {
	if cur, ok := tomlSectionValue(data, "[source.crates-io]", "replace-with"); ok && cur != "mirror" {
		return "", fmt.Errorf("[source.crates-io] replace-with is %q; remove it first (vendored builds rely on it)", cur)
	}
	out := setTomlKeyInSection(data, "[source.mirror]", "registry", `"`+registry+`"`)
	return setTomlKeyInSection(out, "[source.crates-io]", "replace-with", `"mirror"`), nil
}

// cargoUnsetConfig removes miro's keys and the tables it left empty.
func cargoUnsetConfig(data string) string {
	out := removeTomlKey(data, "[source.crates-io]", "replace-with")
	out = removeTomlKey(out, "[source.mirror]", "registry")
	for _, h := range []string{"[source.crates-io]", "[source.mirror]"} {
		if exists, empty := tomlSectionState(out, h); exists && empty {
			out = removeTomlSections(out, h)
		}
	}
	return out
}

// ---- docker ----

func dockerTool() Tool {
	cfg := dockerDaemonFile()
	return Tool{
		Name:      "docker",
		Desc:      "Docker daemon registry-mirrors (" + dockerDaemonFile() + ")",
		Ping:      probePinger("docker"),
		NeedsRoot: dockerNeedsRoot(),
		Mirrors: []Mirror{
			// USTC and NetEase 163 mirrors were removed: they no longer
			// resolve/answer (checked 2026-12). Tencent's is reachable only
			// from inside Tencent Cloud.
			Mirror{Name: "Tencent Cloud", URL: "https://mirror.ccs.tencentyun.com"},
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
			m, err := readJSONMap(cfg)
			if err != nil {
				return "", fmt.Errorf("not touching %s: %v (fix or remove it first)", cfg, err)
			}
			m["registry-mirrors"] = []string{url}
			if err := writeJSON(cfg, m); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint()+" and restart docker", cfg)
				}
				return "", err
			}
			return "wrote " + cfg + dockerRestartNote(), nil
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
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint(), cfg)
				}
				return "", err
			}
			return "wrote " + cfg + dockerRestartNote(), nil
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
			m, err := readJSONMap(cfg)
			if err != nil {
				return "", fmt.Errorf("not touching %s: %v (fix or remove it first)", cfg, err)
			}
			setDockerProxy(m, url)
			if err := writeJSON(cfg, m); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint()+" and restart docker", cfg)
				}
				return "", err
			}
			return "wrote " + cfg + dockerRestartNote(), nil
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
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint(), cfg)
				}
				return "", err
			}
			return "wrote " + cfg + dockerRestartNote(), nil
		},
	}
}

// setDockerProxy sets the two proxy keys miro manages while keeping the
// others the user set (no-proxy, ftp-proxy, ...).
func setDockerProxy(m map[string]any, url string) {
	proxies, _ := m["proxies"].(map[string]any)
	if proxies == nil {
		proxies = map[string]any{}
	}
	proxies["http-proxy"] = url
	proxies["https-proxy"] = url
	m["proxies"] = proxies
}

// ---- composer (php) ----

func composerTool() Tool {
	cfg := composerConfigFile()
	return Tool{
		Name: "composer",
		Desc: "PHP Composer Packagist mirror",
		Ping: probePinger("composer"),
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
			m, err := readJSONMap(cfg)
			if err != nil {
				return "", fmt.Errorf("not touching %s: %v (fix or remove it first)", cfg, err)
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
			goEnvFile(),
		},
		Ping: probePinger("go"),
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

// ---- uv ----

func uvTool() Tool {
	cfg := uvConfigFile()
	return Tool{
		Name: "uv",
		Desc: "uv (python) default index",
		Ping: probePinger("uv"),
		Mirrors: []Mirror{
			Mirror{Name: "Tsinghua TUNA", URL: "https://pypi.tuna.tsinghua.edu.cn/simple"},
			Mirror{Name: "Aliyun", URL: "https://mirrors.aliyun.com/pypi/simple/"},
			Mirror{Name: "USTC", URL: "https://mirrors.ustc.edu.cn/pypi/simple/"},
			Mirror{Name: "Huawei Cloud", URL: "https://repo.huaweicloud.com/repository/pypi/simple"},
		},
		Files: []string{cfg},
		Current: func() (string, error) {
			if s, err := uvTomlGet(cfg, "index-url"); err == nil && s != "" {
				return s, nil
			}
			return "", fmt.Errorf("default (https://pypi.org/simple)")
		},
		Apply: func(url string) (string, error) {
			if err := uvTomlSet(cfg, "index-url", url); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		Unset: func() (string, error) {
			removed, err := uvTomlRemove(cfg, "index-url")
			if err != nil {
				return "", err
			}
			if !removed {
				return "", fmt.Errorf("nothing to unset")
			}
			return "wrote " + cfg, nil
		},
		CurrentProxy: func() (string, error) {
			if s, err := uvTomlGet(cfg, "http-proxy"); err == nil && s != "" {
				return s, nil
			}
			return "", fmt.Errorf("no proxy set")
		},
		ApplyProxy: func(url string) (string, error) {
			if err := uvTomlSet(cfg, "http-proxy", url); err != nil {
				return "", err
			}
			if err := uvTomlSet(cfg, "https-proxy", url); err != nil {
				return "", err
			}
			return "wrote " + cfg, nil
		},
		UnsetProxy: func() (string, error) {
			removed := false
			for _, k := range []string{"http-proxy", "https-proxy"} {
				r, err := uvTomlRemove(cfg, k)
				if err != nil {
					return "", err
				}
				if r {
					removed = true
				}
			}
			if !removed {
				return "", fmt.Errorf("nothing to unset")
			}
			return "wrote " + cfg, nil
		},
	}
}

// uv.toml only accepts top-level keys (index-url, http-proxy, ...). uv has
// no `uv config` subcommand, and a `[global]` table (which older miro builds
// wrote, mirroring pip.conf) makes uv fail to parse its own config. The three
// helpers below therefore read/write top-level keys directly and repair any
// legacy `[global]` table by lifting its keys to the top level.

// uvKnownGlobalKeys are the keys miro itself may have written inside a legacy
// [global] table (mirroring pip.conf). Other [global] keys are not lifted:
// uv would reject them as unknown top-level fields anyway.
var uvKnownGlobalKeys = map[string]bool{"index-url": true, "http-proxy": true, "https-proxy": true}

// isGlobalHeader reports whether a trimmed line is a [global] table header
// (allowing spaces inside the brackets and a trailing comment).
func isGlobalHeader(ls string) bool {
	if !strings.HasPrefix(ls, "[") {
		return false
	}
	// strip trailing comment
	if i := strings.Index(ls, "#"); i >= 0 {
		ls = strings.TrimSpace(ls[:i])
	}
	if !strings.HasSuffix(ls, "]") {
		return false
	}
	return strings.TrimSpace(ls[1:len(ls)-1]) == "global"
}

// flattenUvGlobal rewrites a uv.toml that contains a legacy [global] table:
// the keys miro wrote move to the top level (existing top-level keys win),
// the [global] header is dropped. Any other section is left untouched.
func flattenUvGlobal(data string) string {
	hasGlobal := false
	for _, line := range strings.Split(data, "\n") {
		if isGlobalHeader(strings.TrimSpace(line)) {
			hasGlobal = true
			break
		}
	}
	if !hasGlobal {
		return data
	}
	var top, rest []string
	hasTop := map[string]bool{}
	inGlobal := false
	lines := strings.Split(data, "\n")
	// first pass: collect existing top-level lines and key names
	atSection := len(lines)
	for i, line := range lines {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") {
			atSection = i
			break
		}
		top = append(top, line)
		if j := strings.Index(ls, "="); j >= 0 {
			hasTop[strings.TrimSpace(ls[:j])] = true
		}
	}
	// second pass: drop the [global] header, lift miro's keys unless already set
	for _, line := range lines[atSection:] {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") {
			if isGlobalHeader(ls) {
				inGlobal = true
				continue
			}
			inGlobal = false
			rest = append(rest, line)
			continue
		}
		if inGlobal {
			i := strings.Index(ls, "=")
			if i < 0 {
				continue
			}
			k := strings.TrimSpace(ls[:i])
			if k == "" || hasTop[k] || !uvKnownGlobalKeys[k] {
				continue
			}
			hasTop[k] = true
			top = append(top, ls)
			continue
		}
		rest = append(rest, line)
	}
	for len(top) > 0 && strings.TrimSpace(top[0]) == "" {
		top = top[1:]
	}
	for len(top) > 0 && strings.TrimSpace(top[len(top)-1]) == "" {
		top = top[:len(top)-1]
	}
	for len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
		rest = rest[1:]
	}
	for len(rest) > 0 && strings.TrimSpace(rest[len(rest)-1]) == "" {
		rest = rest[:len(rest)-1]
	}
	out := strings.Join(top, "\n")
	if len(rest) > 0 {
		if out != "" {
			out += "\n\n"
		}
		out += strings.Join(rest, "\n")
	}
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

// uvTomlGet reads a top-level string key from uv.toml, tolerating a legacy
// [global] table.
func uvTomlGet(path, key string) (string, error) {
	data, err := readFile(path)
	if err != nil {
		return "", err
	}
	data = flattenUvGlobal(data)
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") {
			break // top-level keys only; stop at first section
		}
		if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
			return strings.Trim(strings.TrimSpace(ls[i+1:]), `"`), nil
		}
	}
	return "", nil
}

// uvTomlSet sets a top-level string key in uv.toml, preserving other content.
func uvTomlSet(path, key, value string) error {
	data, err := readFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	data = flattenUvGlobal(data)
	var out []string
	replaced := false
	inTop := true // before the first section header
	for _, line := range strings.Split(data, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") {
			inTop = false
		}
		if !replaced && inTop {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
				out = append(out, key+" = \""+value+"\"")
				replaced = true
				continue
			}
		}
		out = append(out, line)
	}
	if !replaced {
		// top-level keys must precede the first section header
		newline := key + " = \"" + value + "\""
		idx := -1
		for i, l := range out {
			if strings.HasPrefix(strings.TrimSpace(l), "[") {
				idx = i
				break
			}
		}
		if idx >= 0 {
			// out is reassigned by the first append; keep the tail first
			tail := append([]string{}, out[idx:]...)
			out = append(out[:idx:idx], newline)
			out = append(out, tail...)
		} else {
			// drop trailing empty lines, append after the last key
			for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
				out = out[:len(out)-1]
			}
			out = append(out, newline, "")
		}
	}
	return writeFile(path, strings.Join(out, "\n"))
}

// uvTomlRemove drops a top-level key from uv.toml. It also persists a
// repaired file when a legacy [global] table was flattened. The bool reports
// whether the key was present.
func uvTomlRemove(path, key string) (bool, error) {
	data, err := readFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	flat := flattenUvGlobal(data)
	var out []string
	removed := false
	inTop := true
	for _, line := range strings.Split(flat, "\n") {
		ls := strings.TrimSpace(line)
		if strings.HasPrefix(ls, "[") {
			inTop = false
		}
		if inTop {
			if i := strings.Index(ls, "="); i >= 0 && strings.TrimSpace(ls[:i]) == key {
				removed = true
				continue
			}
		}
		out = append(out, line)
	}
	if !removed && flat == data {
		return false, nil
	}
	if err := writeFile(path, strings.Join(out, "\n")); err != nil {
		return removed, err
	}
	return removed, nil
}

// avoid unused import warnings on some build tags
