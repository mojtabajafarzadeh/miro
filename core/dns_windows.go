//go:build windows

package core

import (
	"fmt"
	"strings"
)

// Windows keeps DNS per interface and per address family. miro drives the
// built-in NetTCPIP PowerShell module (structured output, unlike localized
// netsh text) on the interface carrying the default route: an empty static
// list means DHCP. Setting DNS needs an elevated shell.
//
// Set-DnsClientServerAddress has no per-family parameter, so a clean state
// is reached by resetting both families to DHCP and then setting the static
// list. The pre-miro static lists (WinV4, WinV6) are recorded so unset puts
// them back or returns a family to DHCP.

// winPS runs a PowerShell script with errors treated as terminating and
// returns its trimmed output.
func winPS(script string) (string, error) {
	out, err := sh("powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script)
	out = strings.TrimSpace(out)
	if err != nil {
		if out != "" {
			return out, fmt.Errorf("powershell: %s", out)
		}
		return out, fmt.Errorf("powershell: %v", err)
	}
	return out, nil
}

// winDefaultIndex returns the interface index of the default route (IPv4
// preferred, then IPv6), picking the lowest combined route+interface metric.
func winDefaultIndex() (string, error) {
	for _, fam := range []string{"IPv4", "IPv6"} {
		prefix := "0.0.0.0/0"
		if fam == "IPv6" {
			prefix = "::/0"
		}
		script := "$r=Get-NetRoute -AddressFamily " + fam + " -DestinationPrefix '" + prefix +
			"' -ErrorAction SilentlyContinue | Sort-Object @{Expression={$_.RouteMetric + [int](Get-NetAdapter -InterfaceIndex $_.InterfaceIndex -ErrorAction SilentlyContinue).InterfaceMetric}} | Select-Object -First 1; " +
			"if($r){$r.InterfaceIndex}"
		out, err := winPS(script)
		if err != nil {
			return "", err
		}
		if out != "" {
			return out, nil
		}
	}
	return "", fmt.Errorf("no active network interface")
}

func winIfaceName(idx string) string {
	out, err := winPS("(Get-NetAdapter -InterfaceIndex " + idx + " -ErrorAction SilentlyContinue | Select-Object -First 1).Name")
	if err != nil || out == "" {
		return "interface " + idx
	}
	return out
}

// winGetDNS returns the statically configured servers of one family (empty
// means the family uses DHCP).
func winGetDNS(idx, family string) ([]string, error) {
	out, err := winPS("@((Get-DnsClientServerAddress -InterfaceIndex " + idx + " -AddressFamily " + family + ").ServerAddresses) -join ' '")
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// winSetList replaces the static DNS servers of the interface with the given
// list; the address family of each entry decides which family it goes to.
func winSetList(idx string, servers []string) error {
	quoted := make([]string, len(servers))
	for i, s := range servers {
		quoted[i] = "'" + s + "'"
	}
	_, err := winPS("Set-DnsClientServerAddress -InterfaceIndex " + idx + " -ServerAddresses @(" + strings.Join(quoted, ",") + ")")
	return err
}

// winResetDNS returns both address families to DHCP-provided DNS.
func winResetDNS(idx string) error {
	_, err := winPS("Set-DnsClientServerAddress -InterfaceIndex " + idx + " -ResetServerAddresses")
	return err
}

// winRestoreDNS puts the interface into the recorded per-family state: reset
// both families to DHCP, then set the static servers that existed.
func winRestoreDNS(idx string, v4, v6 []string) error {
	if err := winResetDNS(idx); err != nil {
		return err
	}
	list := append(append([]string{}, v4...), v6...)
	if len(list) == 0 {
		return nil
	}
	return winSetList(idx, list)
}

func dnsBackendName() string { return "Windows DNS" }

func dnsFiles() []string { return []string{dnsStateFile()} }

func dnsNeedsRoot() bool { return true }

func dnsCurrent() (string, error) {
	idx, err := winDefaultIndex()
	if err != nil {
		return "", err
	}
	for _, fam := range []string{"IPv4", "IPv6"} {
		servers, gerr := winGetDNS(idx, fam)
		if gerr != nil {
			continue
		}
		if len(servers) > 0 {
			return servers[0], nil
		}
	}
	return "", fmt.Errorf("no DNS server configured")
}

// dnsApply records the static servers of both families, sets the server, and
// commits the state only after the change succeeded. If the set fails after
// the reset, the recorded state is put back.
func dnsApply(url string) (string, error) {
	server, err := normalizeDNS(url)
	if err != nil {
		return "", err
	}
	idx, err := winDefaultIndex()
	if err != nil {
		return "", err
	}
	v4, e4 := winGetDNS(idx, "IPv4")
	v6, e6 := winGetDNS(idx, "IPv6")
	if err := winResetDNS(idx); err != nil {
		return "", fmt.Errorf("resetting DNS failed (run elevated?): %v", err)
	}
	if err := winSetList(idx, []string{server}); err != nil {
		_ = winRestoreDNS(idx, v4, v6)
		return "", fmt.Errorf("setting DNS failed (run elevated?): %v", err)
	}
	st := dnsState{WinV4: v4, WinV6: v6, Known: e4 == nil && e6 == nil, ResolvMode: -1}
	combined := append(append([]string{}, v4...), v6...)
	st.Original = strings.Join(combined, " ")
	commitDNSState(st)
	return "set DNS " + server + " on " + winIfaceName(idx), nil
}

// dnsUnset restores the recorded static servers per family (falling back to
// DHCP) and forgets the state.
func dnsUnset() (string, error) {
	idx, err := winDefaultIndex()
	if err != nil {
		return "", err
	}
	st, ok := loadDNSStateFull()
	var v4, v6 []string
	if ok {
		v4, v6 = st.WinV4, st.WinV6
	}
	if err := winRestoreDNS(idx, v4, v6); err != nil {
		return "", fmt.Errorf("resetting DNS failed (run elevated?): %v", err)
	}
	clearDNSState()
	if all := append(append([]string{}, v4...), v6...); len(all) > 0 {
		return "restored DNS " + strings.Join(all, " ") + " on " + winIfaceName(idx), nil
	}
	return "reset DNS to DHCP on " + winIfaceName(idx), nil
}

// dnsReload is a no-op on Windows: DNS lives in per-interface settings, not
// in the snapshot files, so rollback cannot restore it; see README.
func dnsReload() error { return nil }
