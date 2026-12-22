# miro — mirror setter TUI

A terminal UI to set package-manager mirrors on Linux, macOS and Windows.

Supported tools: `pypi · npm · npx · bun · cargo (rust) · docker · composer (php) · go · apt (Linux) · uv · conda · mamba · micromamba · dns`

The main list shows every tool's **currently configured mirror**. Each tool
screen adds a list of common mirrors with **ping latency** (measured
automatically when the tool opens), plus a custom URL option. Enter applies the
change instantly.

Pings check a working endpoint for each protocol instead of the mirror root:
Go `/golang.org/x/text/@v/list` (before `,direct`/`|direct`), Docker `/v2/`
(200 or 401 is healthy), Cargo `/config.json` (200 only counts when it is
valid JSON with a `dl` field), PyPI/uv `/pip/`, npm/npx/bun `/is-number`,
Composer `/packages.json`, apt `/dists/<codename>/Release`, and conda-family
`/noarch/repodata.json` under the mirror URL. Conda-family probes require a
GET whose first non-space byte is `{`, so an HTML page or a bodyless HEAD
response is not healthy. A proxied ping requests the same probe path through
the proxy. Conda-family built-in mirrors are Tsinghua TUNA, USTC and Huawei
Cloud; Aliyun and Tencent were removed because their `/noarch/repodata.json`
returned 404.

## Install

Linux/macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/mojtabajafarzadeh/miro/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/mojtabajafarzadeh/miro/main/install.ps1 | iex
```

This downloads the latest release binary for your OS/architecture and verifies
it against the release's `sha256sums.txt` before installing it and aborting on
a mismatch or a missing checksum. Releases `v0.1.0` through `v0.1.7` predate
`sha256sums.txt`; installing one of those prints a warning and continues,
while later releases fail if it is missing.

On Linux/macOS the installer picks the destination in this order:

1. `MIRO_INSTALL_DIR`, if set.
2. `/usr/local/bin` when running as root.
3. `/usr/local/bin` as a normal user when `sudo` is available: the download
   and checksum verification run as you, then the installer prints that
   installing to `/usr/local/bin` requires sudo before it asks for your
   password.
4. If `sudo` is missing or fails, `~/.local/bin`. When that directory is not
   already in `PATH`, the installer adds it once to your shell's rc file
   (`~/.bashrc`, `~/.zshrc`, `~/.config/fish/config.fish`, or `~/.profile`)
   and prints `open a new terminal to use miro.`

After a successful install outside `~/.local/bin`, an old
`~/.local/bin/miro` is removed if it is a regular file that runs as miro, so
it cannot shadow the new binary; anything else there is kept with a warning.
`MIRO_VERSION` pins a release tag.

On Windows the installer needs no admin rights and installs to
`%LOCALAPPDATA%\Programs\miro\miro.exe`.

Alternative — build from source:

```bash
git clone https://github.com/mojtabajafarzadeh/miro.git
cd miro && go build -o miro .
```

## Build

```bash
go build -o miro .
```

Requires Go 1.27.5 or newer (older toolchains produce macOS binaries that
recent dyld refuses to run). If your distro's Go is old or the module proxy
is blocked:

```bash
export GOTOOLCHAIN=local
export HTTPS_PROXY=http://127.0.0.1:2080   # if you need a proxy
go build -o miro .
```

## Run

```bash
miro            # interactive TUI
miro --help     # usage
```

CLI:

```bash
miro auto <tool>        # set the fastest (lowest-latency) mirror for <tool>
miro rollback <tool>    # restore <tool>'s config from its latest snapshot
miro backups <tool>     # list snapshots for <tool>
```

TUI keys:

| Key | Action |
|-----|--------|
| `↑/↓` `j/k` | navigate |
| `Enter` | select tool / apply mirror |
| `c` | enter custom mirror URL |
| `a` | add entry: pick kind (mirror/proxy), then type a name, then a URL/address; persists, shown in list |
| `u` | unset mirror (restore the tool's default registry) |
| `P` | unset proxy |
| `d` | delete a custom mirror/proxy (built-ins cannot be deleted) |
| `b` | rollback to the latest snapshot |
| `p` | ping all mirrors |
| `r` | refresh configured mirrors |
| `esc` | back |
| `Ctrl+c` | quit (works in every screen) |
| `q` | quit from the tool list; in a tool's detail screen it goes back to the list (typing `q` in a text field enters the letter) |

## Proxies

Saved proxies are global (one list for all tools) and appear at the end of
every tool's list, tagged `(proxy)`; they are pinged too — latency is measured
to the tool's main repository routed *through* the proxy, not to the proxy
itself. Pressing Enter on a proxy writes it into
that tool's own config — pip `proxy` in pip.conf, npm `proxy`/`https-proxy`,
cargo `[http] proxy`, conda-family `proxy_servers:`, apt
`/etc/apt/apt.conf.d/99miro-proxy.conf`, docker `proxies` in daemon.json, uv
`http-proxy`/`https-proxy` in uv.toml. `bun`, `go` and `composer` have no
config-file proxy setting (they only honor `HTTP_PROXY`/`HTTPS_PROXY` env), so
Enter on a proxy there reports that instead of writing anything.

## Backup & rollback

Before **every** change (apply, unset, `miro auto`), miro snapshots the tool's
config files to its config dir's `backups/<tool>-<timestamp>/` (`~/.config/miro/`
on Linux, `%APPDATA%\miro\` on Windows), including each file's permission bits
(so a `0600` `.npmrc` stays `0600`). `b` in the TUI or
`miro rollback <tool>` restores the newest snapshot byte-for-byte, deleting
files that did not exist at snapshot time. A safety snapshot is taken before
each rollback, so a rollback is itself undoable. For `dns`, rollback also
restores netplan (`*.yaml`) and systemd-resolved (`*.conf`) drop-ins that
were deleted after the snapshot, but only clean absolute paths directly
inside `/etc/netplan` and `/etc/systemd/resolved.conf.d`; symlinks are not
followed, and any skipped snapshot path is listed in the rollback message.

## Notes

- On Linux, `apt` and `docker` write system files (`/etc/apt/sources.list.d/`,
  `/etc/docker/daemon.json`) and need `sudo`. When you run miro **without**
  root, these tools carry a `⚠` marker in the list; hovering one shows
  `⚠  <tool>` with a re-run hint above the list, and their detail screen shows
  a warning — re-run elevated to use them: `sudo "$(command -v miro)"` (sudo's
  `secure_path` usually does not include `~/.local/bin`, so plain `sudo miro`
  may say "command not found"), or as Administrator on Windows. `apt` exists on Linux only (it is not compiled into the macOS or
  Windows builds). On macOS and Windows, `docker` writes
  `~/.docker/daemon.json` / `%USERPROFILE%\.docker\daemon.json` as your user
  (no sudo; restart Docker Desktop).
- `apt` unset restores the original `ubuntu.sources`/`debian.sources` that
  miro found: the first apply archives a copy under `/etc/apt/miro-orig/`
  (included in miro's snapshots), and `u` puts it back (or removes the file
  when miro created it from scratch). Files miro did not write are left alone.
  On old releases, apply also disables only the Ubuntu/Debian entries in
  `/etc/apt/sources.list` (not third-party repositories such as Docker or
  PostgreSQL) and unset restores the file byte-for-byte. For the Liara and
  Shatel overrides on a ports base (arm64 and other non-x86 machines), miro
  probes the Release file on both candidate security paths and uses the one
  whose `Architectures` lists the current architecture.
- The deb822 stanzas miro writes keep `Signed-By`: the value from the original
  sources file, or the distro archive keyring
  (`/usr/share/keyrings/ubuntu-archive-keyring.gpg` /
  `debian-archive-keyring.gpg`) when there is none. Without it `apt update`
  prints `N: Missing Signed-By in the sources.list(5) entry for '...'` and
  falls back to every key in `trusted.gpg.d`.
- `npx` shares npm's registry, so setting npm covers both.
- `dns` sets the system resolver and uses whatever manages DNS on the
  machine, detected in this order:

  - **WSL**: disables WSL's own generation in `/etc/wsl.conf`
    (`[network] generateResolvConf = false`) and writes `/etc/resolv.conf`.
    `u` restores the recorded `generateResolvConf` value and the previous
    `resolv.conf`.
  - **systemd-resolved**, only when `/etc/resolv.conf` is resolved's own file
    (stub/uplink/static, checked by inode like resolved itself does) or points
    at the stub `127.0.0.53`. In `foreign` mode resolved does not serve
    programs reading `/etc/resolv.conf`, so miro falls through to the next
    backend. Writes `/etc/systemd/resolved.conf.d/99miro.conf`
    (`DNS=`, `DNS=<server>`, `Domains=`, `Domains=~.`, `DNSOverTLS=no`) and runs
    `systemctl restart systemd-resolved` (resolved has no reload). `u` removes
    the drop-in and restarts; your own `resolved.conf` and drop-ins are never
    edited. A drop-in sorting after `99miro.conf` can override it. If the
    restart fails, the previous drop-in (or its absence) is put back and the
    service is restarted again, so a bad change is not left on disk.
  - **NetworkManager**: `nmcli connection modify` on the connection of the
    default-route interface, IPv4 addresses in `ipv4.dns` and IPv6 in
    `ipv6.dns`, then `nmcli connection up`. Both `ipv4.ignore-auto-dns` and
    `ipv6.ignore-auto-dns` are set to `yes` on apply: the built-in servers are
    IPv4-only, so without the IPv6 flag the router's RA/DHCPv6 resolvers
    would be mixed in alongside miro's server (and leak queries past
    Shecan-style bypass). `u` restores the recorded per-family lists and the
    original `ignore-auto-dns` flags of both families (or resets to automatic
    DNS when nothing was recorded).
  - **netplan**: writes `/etc/netplan/0-miro-dns.yaml` (0600) for the
    default-route interface with `nameservers.addresses` and
    `dhcp4/6-overrides.use-dns: false`. The interface ID is the real netplan
    ID from `netplan get` (the kernel name, an ID whose `set-name` is the
    interface, or an ID whose `match` name glob / macaddress matches it),
    not the kernel name: cloud-init images often key the NIC as e.g.
    `netplan-ens3`, and a second definition for the same card would conflict.
    Wi-Fi interfaces get `access-points` stubs for the SSIDs already
    configured (netplan requires an access-points block in the drop-in; the
    base file's credentials win when merged). Before applying, miro runs
    `netplan generate` to validate the merged config and then `netplan apply`;
    if either fails the drop-in is put back to its previous state (or
    removed) and netplan is applied again. netplan merges nameserver lists,
    so static servers from your base files may remain after miro's; `u`
    removes the drop-in and applies (restoring it on failure).
  - **plain `/etc/resolv.conf`**: written directly (no `resolvconf` call); `u`
    restores the exact previous file contents and mode. When no previous file
    was recorded, `u` leaves `/etc/resolv.conf` untouched rather than writing
    an empty one (no DNS), and just forgets the state.

  On macOS it uses `networksetup` on every enabled network service (`u`
  restores each service's own servers). On Windows it works on the
  default-route interface through PowerShell and netsh: the static server
  lists are read from the interface's registry keys (`NameServer` under
  `Tcpip`/`Tcpip6\Parameters\Interfaces\{GUID}`), because
  `Get-DnsClientServerAddress` also lists DHCP-provided servers and cannot
  tell them apart. Apply sets IPv4 statically to the server and gives IPv6 an
  empty static list (`netsh interface ipv6 set dnsservers source=static
  address=none`), so router-advertised IPv6 resolvers are not mixed in; `u`
  puts each family back to its recorded static servers or to DHCP
  (`source=dhcp`). Each generated netsh command is followed by a
  `$LASTEXITCODE` check with `exit $LASTEXITCODE` so a partial failure is
  not reported as success. This Windows path is written against the
  documented cmdlets and registry layout and has not been verified on a live
  Windows machine yet. DNS needs elevated rights on all platforms. The latency shown
  next to each DNS entry is the response time of a real DNS query sent to
  that server (not an HTTP request). The pre-miro state is recorded in
  `dns-state.json` in miro's config dir, and only after an apply succeeds.
  The state also records which backend applied the change; if detection picks
  a different backend at unset time (e.g. systemd-resolved was stopped), `u`
  refuses and changes nothing rather than restoring a resolved original
  through the wrong backend. HTTP proxies are not listed for `dns` because
  they do not apply to DNS traffic. Rollback restores snapshot files and then
  asks the backend to reload (restart resolved, `netplan apply`); for
  NetworkManager, macOS and Windows the DNS settings live outside the
  snapshot files, so rollback restores the pre-miro DNS from `dns-state.json`
  and clears the state.
- Under sudo (`sudo miro`), miro uses the invoking user's home and config
  directory (`SUDO_USER` in `/etc/passwd`) instead of root's, so custom
  mirrors, backups, `dns-state.json` and per-tool config files such as
  `.npmrc` are the same whether miro runs with or without sudo; files miro
  creates in the user's home are handed back to that user. If the installer
  put the binary in `~/.local/bin`, start it under sudo by full path:
  `sudo "$(command -v miro)"` (sudo's `secure_path` usually does not include
  `~/.local/bin`, so plain `sudo miro` may say "command not found").
- If `HTTP_PROXY`/`HTTPS_PROXY` is set, a notice in the list shows that ping
  traffic routes via that proxy (per-mirror `NO_PROXY` exclusions honored).
- Config files written (Linux paths; Windows equivalents in parentheses):
  pip `~/.config/pip/pip.conf` (`%APPDATA%\pip\pip.ini`; on macOS
  `~/Library/Application Support/pip/pip.conf` is checked first), npm
  `~/.npmrc`, bun `~/.bunfig.toml`, cargo `~/.cargo/config.toml`, composer
  `~/.config/composer/config.json` (`%APPDATA%\Composer\config.json`),
  go `go env -w` (`$XDG_CONFIG_HOME/go/env` or `~/.config/go/env` on Linux,
  `~/Library/Application Support/go/env` on macOS, `%APPDATA%\go\env` on
  Windows, or `$GOENV` if set), apt `/etc/apt/sources.list.d/*` (Linux only),
  docker `/etc/docker/daemon.json` (Linux; `~/.docker/daemon.json` on macOS
  and `%USERPROFILE%\.docker\daemon.json` on Windows), uv
  `~/.config/uv/uv.toml` or `$UV_CONFIG_FILE` (`%APPDATA%\uv\uv.toml`),
  conda `~/.condarc`, mamba `~/.condarc`, micromamba `~/.mambarc`. Linux
  paths honor `$XDG_CONFIG_HOME`.
- `uv.toml` is written with top-level keys (`index-url`, `http-proxy`,
  `https-proxy`); a legacy `[global]` table left by older builds is repaired
  automatically on the next read/write.
- `bun` writes the plain string form `registry = "..."` inside `[install]`.
  If `~/.bunfig.toml` uses `[install.registry]`, a dotted `install.registry`
  key, or an inline table, `Current` still reads its `url`, while Apply and
  Unset refuse and leave the file untouched so tokens and table values are
  not lost.
