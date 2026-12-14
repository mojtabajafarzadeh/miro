//go:build !windows

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// aptTool is Linux-only: Windows has no apt/dpkg, so this file is excluded
// from Windows builds entirely (no apt code in the Windows binary).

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
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint(), target)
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
					return "", fmt.Errorf("permission denied removing %s — "+elevationHint(), target)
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
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint(), aptProxyFile)
				}
				return "", err
			}
			return "wrote " + aptProxyFile, nil
		},
		UnsetProxy: func() (string, error) {
			err := os.Remove(aptProxyFile)
			if err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied removing %s — "+elevationHint(), aptProxyFile)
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
