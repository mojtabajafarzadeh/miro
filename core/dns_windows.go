//go:build windows

package core

import (
	"fmt"
	"strings"
)

// Windows keeps DNS per interface and per address family. miro drives the
// built-in NetTCPIP PowerShell module and netsh on the interface carrying the
// default route.
//
// Get-DnsClientServerAddress cannot tell a statically configured server from a
// DHCP-provided one: it lists both. The static list is read from the
// interface's registry key instead (NameServer, space separated; empty means
// the family uses DHCP), which is what Set-DnsClientServerAddress and
// netsh write: Tcpip\Parameters\Interfaces\{GUID} for IPv4 and
// Tcpip6\Parameters\Interfaces\{GUID} for IPv6 (GUID from Get-NetAdapter).
//
// Set-DnsClientServerAddress has no per-family parameter and clearing a list
// does not stop DHCP/RA-provided resolvers, so the two families are driven
// separately through netsh:
//   - apply sets IPv4 statically to miro's server (all built-in servers are
//     IPv4) and IPv6 to an empty static list (source=static address=none),
//     which stops the router's RA/RDNSS and DHCPv6 resolvers from mixing in;
//   - unset puts each family back to the recorded static list, or returns it
//     to DHCP (source=dhcp) when it was DHCP before.
// The pre-miro static lists (WinV4, WinV6) are recorded in dns-state.json.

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

// winGUID returns the adapter GUID of the interface (used for its registry
// key).
func winGUID(idx string) (string, error) {
	out, err := winPS("(Get-NetAdapter -InterfaceIndex " + idx + " -ErrorAction Stop | Select-Object -First 1).InterfaceGuid.Guid")
	if err != nil {
		return "", err
	}
	out = strings.Trim(strings.TrimSpace(out), "{}")
	if out == "" {
		return "", fmt.Errorf("no adapter GUID for interface %s", idx)
	}
	return out, nil
}

// winGetDNS returns the statically configured servers of one family from the
// registry (empty means the family uses DHCP). It does not use
// Get-DnsClientServerAddress, which also lists DHCP-provided servers.
func winGetDNS(idx, family string) ([]string, error) {
	guid, err := winGUID(idx)
	if err != nil {
		return nil, err
	}
	path := winStaticRegPath(guid, family)
	script := "$p='" + path + "'; " +
		"$v=(Get-ItemProperty -Path $p -Name NameServer -ErrorAction SilentlyContinue).NameServer; " +
		"if($null -eq $v){$v=(Get-ItemProperty -Path $p -ErrorAction SilentlyContinue).NameServer}; " +
		"if($null -ne $v){[string]$v}"
	out, err := winPS(script)
	if err != nil {
		return nil, err
	}
	return parseWinStaticDNS(out), nil
}

// winApplyFamily sets one family to the given static servers (empty: static
// with no servers, which blocks DHCP/RA-provided DNS for that family), or to
// DHCP when dhcp is true.
func winApplyFamily(idx, family string, servers []string, dhcp bool) error {
	script := winNetshScript(family, idx, servers, dhcp)
	_, err := winPS(script)
	return err
}

// winSetStaticBoth puts the interface in the state miro wants: the server as
// the IPv4 static list, and IPv6 static with no servers (so router-advertised
// IPv6 resolvers are not mixed in). Built-in servers are IPv4-only.
func winSetStaticBoth(idx string, server string) error {
	if err := winApplyFamily(idx, "IPv4", []string{server}, false); err != nil {
		return err
	}
	if err := winApplyFamily(idx, "IPv6", nil, false); err != nil {
		// Put IPv4 back to DHCP so a half-applied state is not left behind.
		_ = winApplyFamily(idx, "IPv4", nil, true)
		return err
	}
	return nil
}

// winRestoreDNS puts the interface into the recorded per-family state: a
// family with recorded static servers gets them back, a family with none goes
// back to DHCP.
func winRestoreDNS(idx string, v4, v6 []string) error {
	if err := winApplyFamily(idx, "IPv4", v4, len(v4) == 0); err != nil {
		return err
	}
	return winApplyFamily(idx, "IPv6", v6, len(v6) == 0)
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

// dnsApply records the static servers of both families, sets the server on
// IPv4 and empties the IPv6 static list, and commits the state only after the
// change succeeded. If the IPv6 step fails the IPv4 family is put back.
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
	if err := winSetStaticBoth(idx, server); err != nil {
		return "", fmt.Errorf("setting DNS failed (run elevated?): %v", err)
	}
	st := dnsState{WinV4: v4, WinV6: v6, Known: e4 == nil && e6 == nil, ResolvMode: -1, Backend: "windows"}
	combined := append(append([]string{}, v4...), v6...)
	st.Original = strings.Join(combined, " ")
	commitDNSState(st)
	return "set DNS " + server + " on " + winIfaceName(idx), nil
}

// dnsUnset restores the recorded static servers per family (a family with
// none goes back to DHCP) and forgets the state.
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
// in snapshot files; rollback goes through the recorded state (see
// dnsRollbackState).
func dnsReload() error { return nil }

// dnsRollbackState restores the pre-miro DNS from dns-state.json (this
// backend keeps its configuration outside the snapshot files) and clears the
// state; without recorded state there is nothing to roll back to.
func dnsRollbackState() (string, error) {
	st, ok := loadDNSStateFull()
	if !ok {
		return "", fmt.Errorf("no DNS state to roll back")
	}
	if st.Backend != "" && st.Backend != "windows" {
		return "", fmt.Errorf("DNS state was recorded by %s, not %s", st.Backend, "windows")
	}
	return dnsUnset()
}
