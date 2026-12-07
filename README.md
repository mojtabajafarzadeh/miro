# miro — mirror setter TUI

A terminal UI to set package-manager mirrors on Linux.

Supported tools: `pypi · npm · npx · bun · cargo (rust) · docker · composer (php) · go · apt · uv`

The main list shows every tool's **currently configured mirror**. Each tool
screen adds a list of common mirrors with **ping latency** (measured
automatically when the tool opens), plus a custom URL option. Enter applies the
change instantly.

## Build

```bash
go build -o miro .
```

Requires Go (uses Bubble Tea). If your distro's Go is old or the module proxy
is blocked:

```bash
export GOTOOLCHAIN=local
export HTTPS_PROXY=http://127.0.0.1:2080   # if you need a proxy
go build -o miro .
```

## Run

```bash
./miro
```

Keys:

| Key | Action |
|-----|--------|
| `↑/↓` `j/k` | navigate |
| `Enter` | select tool / apply mirror |
| `c` | enter custom mirror URL |
| `a` | add a named mirror (pick a name with ↑/↓ or type one; persists, shown in list) |
| `p` | ping all mirrors |
| `r` | refresh configured mirrors |
| `esc` | back |
| `q` | quit |

## Notes

- `apt` and `docker` write system files (`/etc/apt/sources.list.d/`,
  `/etc/docker/daemon.json`) and need `sudo`. When you run miro **without**
  root, these tools are marked `⚠sudo` in the list and show a warning in
  their detail screen — re-run with `sudo miro` to use them.
- `npx` shares npm's registry, so setting npm covers both.
- Config files written: pip `~/.config/pip/pip.conf`, npm `~/.npmrc`,
  bun `~/.bunfig.toml`, cargo `~/.cargo/config.toml`, composer
  `~/.config/composer/config.json`, go `go env -w`, uv `~/.config/uv/uv.toml`.
