//go:build linux

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// aptTool is Linux-only: Windows and macOS have no apt/dpkg, so this file is
// excluded from those builds entirely (no apt code in their binaries).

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
			aptProxyFile,
			aptOrigFile("/etc/apt/sources.list.d/ubuntu.sources"),
			aptOrigFile("/etc/apt/sources.list.d/debian.sources"),
			aptAbsentFile("/etc/apt/sources.list.d/ubuntu.sources"),
			aptAbsentFile("/etc/apt/sources.list.d/debian.sources"),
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
			// Keep the keyring the original entries trust: apt prints
			// "N: Missing Signed-By in the sources.list(5) entry" for a
			// deb822 entry without Signed-By (it then falls back to
			// trusted.gpg.d), so dropping it both warns and loosens
			// verification. No original file/value: pin the distro keyring.
			signedBy := aptDefaultSignedBy(id)
			if orig, rerr := readFile(target); rerr == nil {
				if v := deb822SignedBy(orig); v != "" {
					signedBy = v
				}
			}
			var content string
			if secURL == base {
				suites := codename + " " + codename + "-updates " + codename + "-security"
				if id != "debian" {
					suites += " " + codename + "-backports"
				}
				content = aptDeb822(base, suites, components, signedBy)
			} else {
				suites := codename + " " + codename + "-updates"
				if id != "debian" {
					suites += " " + codename + "-backports"
				}
				content = aptDeb822(base, suites, components, signedBy) + "\n" +
					aptDeb822(secURL, codename+"-security", components, signedBy)
			}
			// Archive the pre-miro sources file (or record that it was
			// absent) so unset can restore the distro default instead of
			// deleting ubuntu.sources/debian.sources.
			if err := aptArchiveOriginal(target); err != nil {
				return "", err
			}
			content = aptMarkerLine + "\n" + content
			if err := writeFile(target, content); err != nil {
				if os.IsPermission(err) {
					return "", fmt.Errorf("permission denied writing %s — "+elevationHint(), target)
				}
				return "", err
			}
			return "wrote " + target + "\n" + strings.TrimSpace(content), nil
		},
		Unset: func() (string, error) {
			changed := []string{}
			for _, target := range []string{
				"/etc/apt/sources.list.d/ubuntu.sources",
				"/etc/apt/sources.list.d/debian.sources",
			} {
				msg, err := aptRestoreOriginal(target)
				if err != nil {
					return "", err
				}
				if msg != "" {
					changed = append(changed, msg)
				}
			}
			if len(changed) == 0 {
				return "", fmt.Errorf("nothing to unset")
			}
			return strings.Join(changed, ", "), nil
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

// aptOrigDir holds pre-miro copies of the apt sources files miro overwrites,
// so unset restores the distro default instead of deleting it. It is a var
// only so tests can point it at a temp dir.
var aptOrigDir = "/etc/apt/miro-orig"

// aptMarkerLine marks a sources file generated by miro.
const aptMarkerLine = "# Managed by miro — press u in miro to restore the original file."

// aptManaged reports whether data is a file generated by miro.
func aptManaged(data string) bool {
	return strings.Contains(data, "Managed by miro")
}

// aptOrigFile is where the pre-miro copy of target is archived.
func aptOrigFile(target string) string {
	return filepath.Join(aptOrigDir, filepath.Base(target)+".orig")
}

// aptAbsentFile marks that target did not exist before miro wrote it.
func aptAbsentFile(target string) string {
	return filepath.Join(aptOrigDir, filepath.Base(target)+".absent")
}

// aptArchiveOriginal saves the pre-miro state of target (its contents, or an
// absent marker when it did not exist) before miro overwrites it. When the
// current file is miro-managed the existing archive is kept; when an
// unmanaged file replaced miro's output (cloud-init, upgrade, manual edit)
// the stale archive is replaced by that file so unset restores the latest
// real original.
func aptArchiveOriginal(target string) error {
	data, err := os.ReadFile(target)
	if err != nil && !os.IsNotExist(err) {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied reading %s — "+elevationHint(), target)
		}
		return err
	}
	if err == nil && aptManaged(string(data)) {
		if _, oerr := os.Stat(aptOrigFile(target)); oerr == nil {
			return nil // archive already holds the pre-miro original
		}
		if _, aerr := os.Stat(aptAbsentFile(target)); aerr == nil {
			return nil
		}
		// no archive at all (e.g. written by an older miro build): keep the
		// managed file as-is; unset will recognise the marker.
		return nil
	}
	if merr := os.MkdirAll(aptOrigDir, 0o755); merr != nil {
		if os.IsPermission(merr) {
			return fmt.Errorf("permission denied creating %s — "+elevationHint(), aptOrigDir)
		}
		return merr
	}
	orig := aptOrigFile(target)
	if os.IsNotExist(err) {
		_ = os.Remove(orig) // stale archive from an earlier original
		if werr := os.WriteFile(aptAbsentFile(target), []byte("absent\n"), 0o644); werr != nil {
			if os.IsPermission(werr) {
				return fmt.Errorf("permission denied writing %s — "+elevationHint(), aptAbsentFile(target))
			}
			return werr
		}
		return nil
	}
	_ = os.Remove(aptAbsentFile(target)) // stale absent marker
	if werr := os.WriteFile(orig, data, 0o644); werr != nil {
		if os.IsPermission(werr) {
			return fmt.Errorf("permission denied writing %s — "+elevationHint(), orig)
		}
		return werr
	}
	return nil
}

// aptRestoreOriginal undoes miro's write to target: it restores the archived
// original, removes a miro-created file, or leaves an unrelated file alone.
// A target that is no longer miro-managed (no marker) is never touched; any
// stale archive is simply dropped. It returns a human message, or "" when
// nothing was changed.
func aptRestoreOriginal(target string) (string, error) {
	orig := aptOrigFile(target)
	cur, curErr := os.ReadFile(target)
	exists := curErr == nil
	if curErr != nil && !os.IsNotExist(curErr) {
		if os.IsPermission(curErr) {
			return "", fmt.Errorf("permission denied reading %s — "+elevationHint(), target)
		}
		return "", curErr
	}
	managed := exists && aptManaged(string(cur))

	dropStale := func() {
		_ = os.Remove(orig)
		_ = os.Remove(aptAbsentFile(target))
	}

	if !managed {
		// Someone else replaced or removed miro's file: leave it untouched and
		// discard the archive so it cannot clobber a future original.
		dropStale()
		return "", nil
	}

	if data, err := os.ReadFile(orig); err == nil {
		if werr := writeFile(target, string(data)); werr != nil {
			if os.IsPermission(werr) {
				return "", fmt.Errorf("permission denied writing %s — "+elevationHint(), target)
			}
			return "", werr
		}
		dropStale()
		return "restored " + target, nil
	} else if !os.IsNotExist(err) {
		if os.IsPermission(err) {
			return "", fmt.Errorf("permission denied reading %s — "+elevationHint(), orig)
		}
		return "", err
	}
	if _, err := os.Stat(aptAbsentFile(target)); err == nil {
		// managed is true here, so the file exists and carries miro's marker
		if rerr := os.Remove(target); rerr != nil && !os.IsNotExist(rerr) {
			if os.IsPermission(rerr) {
				return "", fmt.Errorf("permission denied removing %s — "+elevationHint(), target)
			}
			return "", rerr
		}
		dropStale()
		return "removed " + target, nil
	}
	// No archive: only remove the file if miro's marker proves we wrote it.
	if managed {
		if rerr := os.Remove(target); rerr != nil && !os.IsNotExist(rerr) {
			if os.IsPermission(rerr) {
				return "", fmt.Errorf("permission denied removing %s — "+elevationHint(), target)
			}
			return "", rerr
		}
		return "removed " + target, nil
	}
	return "", nil
}

// aptDeb822 renders one deb822 stanza. signedBy is the Signed-By value
// (a keyring path); it is omitted when empty.
func aptDeb822(uri, suites, components, signedBy string) string {
	out := "Types: deb\n" +
		"URIs: " + uri + "\n" +
		"Suites: " + suites + "\n" +
		"Components: " + components + "\n"
	if signedBy != "" {
		out += "Signed-By: " + signedBy + "\n"
	}
	return out + "Enabled: yes\n"
}

// deb822SignedBy returns the Signed-By value of the first deb822 stanza that
// has one ("" when absent).
func deb822SignedBy(data string) string {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Signed-By:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Signed-By:"))
		}
	}
	return ""
}

// aptDefaultSignedBy is the archive keyring of the distro, used when the
// original sources give no Signed-By to preserve.
func aptDefaultSignedBy(id string) string {
	if id == "debian" {
		return "/usr/share/keyrings/debian-archive-keyring.gpg"
	}
	return "/usr/share/keyrings/ubuntu-archive-keyring.gpg"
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
