//go:build darwin

package core

import (
	"fmt"
	"strings"
)

// macOS has no single DNS file: each network service (Wi-Fi, Ethernet, ...)
// carries its own DNS servers, set via `networksetup`. The backend applies to
// every enabled service, records each service's servers before the change,
// and restores them per service on unset.

const macDNSNote = "An asterisk (*) denotes that a network service is disabled."

// macServices lists enabled network services.
func macServices() ([]string, error) {
	out, err := sh("networksetup", "-listallnetworkservices")
	if err != nil {
		return nil, fmt.Errorf("networksetup -listallnetworkservices failed: %v", err)
	}
	var list []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == macDNSNote || strings.HasPrefix(line, "*") {
			continue
		}
		list = append(list, line)
	}
	return list, nil
}

// macGetDNS returns the DNS servers of one service (empty when unset).
func macGetDNS(service string) ([]string, error) {
	out, err := sh("networksetup", "-getdnsservers", service)
	if err != nil {
		return nil, fmt.Errorf("networksetup -getdnsservers %s failed: %v", service, err)
	}
	var servers []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "aren't any DNS Servers") {
			continue
		}
		servers = append(servers, line)
	}
	return servers, nil
}

// macSetDNS sets (or, with no servers, clears) DNS for one service.
func macSetDNS(service string, servers []string) error {
	args := []string{"-setdnsservers", service}
	if len(servers) == 0 {
		args = append(args, "Empty")
	} else {
		args = append(args, servers...)
	}
	if _, err := sh("networksetup", args...); err != nil {
		return fmt.Errorf("networksetup %s failed: %v", strings.Join(args, " "), err)
	}
	return nil
}

func dnsBackendName() string { return "networksetup" }

func dnsFiles() []string { return []string{dnsStateFile()} }

func dnsNeedsRoot() bool { return true }

func dnsCurrent() (string, error) {
	services, err := macServices()
	if err != nil {
		return "", err
	}
	for _, svc := range services {
		servers, err := macGetDNS(svc)
		if err != nil {
			continue
		}
		if len(servers) > 0 {
			return servers[0], nil
		}
	}
	return "", fmt.Errorf("no DNS server configured")
}

// dnsApply sets the server on every enabled service, recording each
// service's previous servers so unset can restore them individually. If a
// service fails mid-way, the services already changed are put back.
func dnsApply(url string) (string, error) {
	server, err := normalizeDNS(url)
	if err != nil {
		return "", err
	}
	services, err := macServices()
	if err != nil {
		return "", err
	}
	if len(services) == 0 {
		return "", fmt.Errorf("no enabled network services found")
	}
	pre := map[string][]string{}
	known := true
	for _, svc := range services {
		servers, gerr := macGetDNS(svc)
		if gerr != nil {
			known = false
			continue
		}
		pre[svc] = servers
	}
	for i, svc := range services {
		if err := macSetDNS(svc, []string{server}); err != nil {
			for _, done := range services[:i] {
				_ = macSetDNS(done, pre[done])
			}
			return "", err
		}
	}
	st := dnsState{PerSvc: pre, Known: known, Backend: "networksetup"}
	for _, svc := range services {
		if servers := pre[svc]; len(servers) > 0 {
			st.Original = servers[0]
			break
		}
	}
	commitDNSState(st)
	return "set DNS " + server + " on: " + strings.Join(services, ", "), nil
}

// dnsUnset restores each service's recorded servers (Empty for services that
// had none), or clears DNS everywhere when no state was recorded.
func dnsUnset() (string, error) {
	services, err := macServices()
	if err != nil {
		return "", err
	}
	if len(services) == 0 {
		return "", fmt.Errorf("no enabled network services found")
	}
	st, ok := loadDNSStateFull()
	var changed []string
	for i, svc := range services {
		var servers []string
		if ok && st.PerSvc != nil {
			servers = st.PerSvc[svc]
		}
		if err := macSetDNS(svc, servers); err != nil {
			// Put back what was already restored so a partial failure
			// leaves the services in a consistent state.
			for _, done := range changed {
				if ok && st.PerSvc != nil {
					_ = macSetDNS(done, st.PerSvc[done])
				} else {
					_ = macSetDNS(done, nil)
				}
			}
			return "", err
		}
		changed = append(changed, services[i])
	}
	clearDNSState()
	if ok && st.PerSvc != nil {
		parts := make([]string, 0, len(services))
		for _, svc := range services {
			if s := st.PerSvc[svc]; len(s) > 0 {
				parts = append(parts, svc+" ("+strings.Join(s, " ")+")")
			} else {
				parts = append(parts, svc+" (automatic)")
			}
		}
		return "restored DNS on: " + strings.Join(parts, ", "), nil
	}
	return "cleared DNS on: " + strings.Join(services, ", "), nil
}

// dnsReload is a no-op on macOS: networksetup applies immediately and the
// per-service DNS lives in system preferences, not in files (see README).
func dnsReload() error { return nil }

// dnsRollbackState restores the pre-miro DNS from dns-state.json (this
// backend keeps its configuration outside the snapshot files) and clears the
// state; without recorded state there is nothing to roll back to.
func dnsRollbackState() (string, error) {
	st, ok := loadDNSStateFull()
	if !ok {
		return "", fmt.Errorf("no DNS state to roll back")
	}
	if st.Backend != "" && st.Backend != "networksetup" {
		return "", fmt.Errorf("DNS state was recorded by %s, not %s", st.Backend, "networksetup")
	}
	return dnsUnset()
}
