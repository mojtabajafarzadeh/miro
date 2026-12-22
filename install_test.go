package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testBinaryHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type installerOpts struct {
	sumsStatus string
	sumsBody   string
	actualHash string
	uid        string
	sudo       bool
	sudoOK     bool
	override   bool
	installDir string
	shell      string
}

type installerEnv struct {
	root       string
	home       string
	systemRoot string
	systemBin  string
	userBin    string
	install    string
	sudoLog    string
	shPath     string
	env        []string
}

func writeTestExe(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func linkRealCommand(t *testing.T, dir, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not found: %v", name, err)
	}
	if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	return path
}

func newInstallerEnvWith(t *testing.T, opts installerOpts) installerEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh needs a POSIX sh on Unix")
	}
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not found")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	realbin := filepath.Join(root, "realbin")
	sudoDir := filepath.Join(root, "sudo-bin")
	home := filepath.Join(root, "home")
	tmp := filepath.Join(root, "tmp")
	systemRoot := filepath.Join(root, "system")
	for _, d := range []string{bin, realbin, home, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	realMkdir := linkRealCommand(t, realbin, "mkdir")
	realInstall := linkRealCommand(t, realbin, "install")
	for _, name := range []string{"awk", "sed", "head", "tr", "mktemp", "rm", "tail", "grep"} {
		linkRealCommand(t, realbin, name)
	}
	write := func(dir, name, body string) {
		writeTestExe(t, filepath.Join(dir, name), body)
	}
	write(bin, "uname", "#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo x86_64;; *) echo Linux;; esac\n")
	write(bin, "id", "#!/bin/sh\nprintf '%s\\n' \"${FAKE_UID:-1000}\"\n")
	write(bin, "sha256sum", "#!/bin/sh\nprintf '%s  miro\\n' \"$FAKE_SHA\"\n")
	write(bin, "shasum", "#!/bin/sh\nprintf '%s  miro\\n' \"$FAKE_SHA\"\n")
	write(bin, "mkdir", `#!/bin/sh
if [ "$1" = "-p" ] && [ "$2" = "/usr/local/bin" ]; then
  exec "$REAL_MKDIR" -p "$FAKE_SYSTEM_ROOT/usr/local/bin"
fi
exec "$REAL_MKDIR" "$@"
`)
	write(bin, "install", `#!/bin/sh
if [ "$1" = "-m" ] && [ "$2" = "0755" ]; then
  src="$3"
  dst="$4"
  case "$dst" in
    /usr/local/bin/*) dst="$FAKE_SYSTEM_ROOT$dst" ;;
  esac
  exec "$REAL_INSTALL" -m 0755 "$src" "$dst"
fi
exec "$REAL_INSTALL" "$@"
`)
	write(bin, "curl", `#!/bin/sh
out=""
write=""
url=""
while [ $# -gt 0 ]; do
  case "$1" in
    -w) write="$2"; shift 2 ;;
    -o) out="$2"; shift 2 ;;
    -*) shift ;;
    *) url="$1"; shift ;;
  esac
done
case "$url" in
  */miro-linux-amd64)
    printf 'fake binary\n' > "$out"
    status=200
    ;;
  */sha256sums.txt)
    status="$FAKE_SUMS_STATUS"
    if [ "$status" = "000" ]; then exit 6; fi
    printf '%s' "$FAKE_SUMS_BODY" > "$out"
    ;;
  *) exit 1 ;;
esac
if [ "$write" = '%{http_code}' ]; then printf '%s' "$status"; fi
if [ -z "$write" ] && [ "$status" != "200" ]; then exit 22; fi
`)
	if opts.sudo {
		if err := os.MkdirAll(sudoDir, 0o755); err != nil {
			t.Fatal(err)
		}
		write(sudoDir, "sudo", `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_SUDO_LOG"
if [ "${FAKE_SUDO_OK:-0}" != 1 ]; then exit 1; fi
exec "$@"
`)
	}
	uid := opts.uid
	if uid == "" {
		uid = "1000"
	}
	shell := opts.shell
	if shell == "" {
		shell = "/bin/bash"
	}
	dest := opts.installDir
	if dest == "" && opts.override {
		dest = filepath.Join(root, "dest")
	}
	path := bin + string(os.PathListSeparator) + realbin
	if opts.sudo {
		path = bin + string(os.PathListSeparator) + sudoDir + string(os.PathListSeparator) + realbin
	}
	sudoLog := filepath.Join(root, "sudo.log")

	// Keep the test hermetic: no real HOME, PATH, TMPDIR or installer env.
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "TMPDIR=") ||
			strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "MIRO_") ||
			strings.HasPrefix(kv, "FAKE_") || strings.HasPrefix(kv, "REAL_") ||
			strings.HasPrefix(kv, "SHELL=") || strings.HasPrefix(kv, "SUDO_") ||
			strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"TMPDIR="+tmp,
		"PATH="+path,
		"SHELL="+shell,
		"FAKE_UID="+uid,
		"FAKE_SUDO_OK="+boolEnv(opts.sudoOK),
		"FAKE_SUDO_LOG="+sudoLog,
		"FAKE_SYSTEM_ROOT="+systemRoot,
		"FAKE_SUMS_STATUS="+opts.sumsStatus,
		"FAKE_SUMS_BODY="+opts.sumsBody,
		"FAKE_SHA="+opts.actualHash,
		"REAL_MKDIR="+realMkdir,
		"REAL_INSTALL="+realInstall,
	)
	if dest != "" {
		env = append(env, "MIRO_INSTALL_DIR="+dest)
	}
	return installerEnv{
		root:       root,
		home:       home,
		systemRoot: systemRoot,
		systemBin:  filepath.Join(systemRoot, "usr", "local", "bin"),
		userBin:    filepath.Join(home, ".local", "bin"),
		install:    dest,
		sudoLog:    sudoLog,
		shPath:     shPath,
		env:        env,
	}
}

func boolEnv(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func newInstallerEnv(t *testing.T, sumsStatus, sumsBody, actualHash string) installerEnv {
	t.Helper()
	return newInstallerEnvWith(t, installerOpts{
		sumsStatus: sumsStatus,
		sumsBody:   sumsBody,
		actualHash: actualHash,
		override:   true,
	})
}

func (e installerEnv) run(t *testing.T, version string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(e.shPath, "install.sh")
	cmd.Env = append(append([]string{}, e.env...), "MIRO_VERSION="+version)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestInstallScriptSyntax(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh is required")
	}
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not found")
	}
	if out, err := exec.Command(shPath, "-n", "install.sh").CombinedOutput(); err != nil {
		t.Fatalf("sh -n install.sh: %v\n%s", err, out)
	}
}

func TestInstallSumsFallbackOnlyForOldReleases(t *testing.T) {
	// v0.1.0 and v0.1.7 predate sha256sums.txt: a 404 warns and installs.
	for _, version := range []string{"v0.1.0", "v0.1.7"} {
		e := newInstallerEnv(t, "404", "404: Not Found", testBinaryHash)
		out, errOut, err := e.run(t, version)
		if err != nil {
			t.Fatalf("%s install failed: %v\n%s%s", version, err, out, errOut)
		}
		if !strings.Contains(errOut, "warning: "+version+" has no sha256sums.txt") {
			t.Fatalf("%s: missing warning, stderr:\n%s", version, errOut)
		}
		if _, err := os.Stat(filepath.Join(e.install, "miro")); err != nil {
			t.Fatalf("%s: binary was not installed: %v", version, err)
		}
	}

	// Any other release with a missing sums file must fail.
	for _, version := range []string{"v0.1.8", "v0.2.0"} {
		e := newInstallerEnv(t, "404", "404: Not Found", testBinaryHash)
		out, errOut, err := e.run(t, version)
		if err == nil {
			t.Fatalf("%s without sums must fail:\n%s%s", version, out, errOut)
		}
		if !strings.Contains(errOut, "could not download") || !strings.Contains(errOut, "HTTP 404") {
			t.Fatalf("%s: unclear error:\n%s", version, errOut)
		}
		if _, statErr := os.Stat(filepath.Join(e.install, "miro")); !os.IsNotExist(statErr) {
			t.Fatalf("%s: binary must not be installed on failure", version)
		}
	}

	// A network error is not a 404 and must fail for every version.
	e := newInstallerEnv(t, "000", "", testBinaryHash)
	_, errOut, err := e.run(t, "v0.1.7")
	if err == nil || !strings.Contains(errOut, "could not download") {
		t.Fatalf("network error must fail: %v\n%s", err, errOut)
	}
	if _, statErr := os.Stat(filepath.Join(e.install, "miro")); !os.IsNotExist(statErr) {
		t.Fatal("binary must not be installed after a network error")
	}
}

func TestInstallChecksumVerification(t *testing.T) {
	sums := testBinaryHash + "  miro-linux-amd64\n"
	e := newInstallerEnv(t, "200", sums, testBinaryHash)
	out, errOut, err := e.run(t, "v0.1.8")
	if err != nil {
		t.Fatalf("valid checksum install failed: %v\n%s%s", err, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(e.install, "miro")); err != nil {
		t.Fatalf("binary not installed: %v", err)
	}

	// Mismatch fails and installs nothing.
	e = newInstallerEnv(t, "200", sums, "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")
	_, errOut, err = e.run(t, "v0.1.8")
	if err == nil || !strings.Contains(errOut, "checksum mismatch") {
		t.Fatalf("mismatch must fail: %v\n%s", err, errOut)
	}
	if _, statErr := os.Stat(filepath.Join(e.install, "miro")); !os.IsNotExist(statErr) {
		t.Fatal("binary must not be installed on mismatch")
	}

	// A sums file without this asset's line fails.
	e = newInstallerEnv(t, "200", testBinaryHash+"  miro-darwin-arm64\n", testBinaryHash)
	_, errOut, err = e.run(t, "v0.1.8")
	if err == nil || !strings.Contains(errOut, "no checksum") {
		t.Fatalf("missing line must fail: %v\n%s", err, errOut)
	}

	// A 500 is not the old-release 404: it must fail.
	e = newInstallerEnv(t, "500", "oops", testBinaryHash)
	_, errOut, err = e.run(t, "v0.1.7")
	if err == nil || !strings.Contains(errOut, "HTTP 500") {
		t.Fatalf("HTTP 500 must fail: %v\n%s", err, errOut)
	}
}

func TestInstallDirectorySelection(t *testing.T) {
	sums := testBinaryHash + "  miro-linux-amd64\n"
	base := installerOpts{sumsStatus: "200", sumsBody: sums, actualHash: testBinaryHash}

	t.Run("override", func(t *testing.T) {
		opts := base
		opts.override = true
		opts.sudo = true
		opts.sudoOK = true
		e := newInstallerEnvWith(t, opts)
		if _, _, err := e.run(t, "v0.1.8"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(e.install, "miro")); err != nil {
			t.Fatalf("override binary missing: %v", err)
		}
		if _, err := os.Stat(e.systemBin); !os.IsNotExist(err) {
			t.Fatalf("override must not create %s", e.systemBin)
		}
		if _, err := os.Stat(e.sudoLog); !os.IsNotExist(err) {
			t.Fatal("override must not invoke sudo")
		}
	})

	t.Run("root", func(t *testing.T) {
		opts := base
		opts.uid = "0"
		e := newInstallerEnvWith(t, opts)
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("root install failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(e.systemBin, "miro")); err != nil {
			t.Fatalf("root did not install to %s: %v", e.systemBin, err)
		}
		if strings.Contains(out, "requires sudo") {
			t.Fatalf("root must not use sudo:\n%s", out)
		}
	})

	t.Run("sudo ok", func(t *testing.T) {
		opts := base
		opts.sudo = true
		opts.sudoOK = true
		e := newInstallerEnvWith(t, opts)
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("sudo install failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(e.systemBin, "miro")); err != nil {
			t.Fatalf("sudo install missing: %v", err)
		}
		if !strings.Contains(out, "requires sudo") || !strings.Contains(out, "password") {
			t.Fatalf("sudo reason not printed:\n%s", out)
		}
		if _, err := os.Stat(e.sudoLog); err != nil {
			t.Fatalf("sudo was not invoked: %v", err)
		}
	})

	t.Run("sudo denied", func(t *testing.T) {
		opts := base
		opts.sudo = true
		opts.sudoOK = false
		e := newInstallerEnvWith(t, opts)
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("sudo-denied fallback failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(e.userBin, "miro")); err != nil {
			t.Fatalf("fallback binary missing: %v", err)
		}
		if _, err := os.Stat(e.systemBin); !os.IsNotExist(err) {
			t.Fatalf("sudo denial must not create %s", e.systemBin)
		}
		if _, err := os.Stat(e.sudoLog); err != nil {
			t.Fatalf("sudo was not attempted: %v", err)
		}
		if !strings.Contains(out, "requires sudo") || !strings.Contains(out, "password") {
			t.Fatalf("sudo reason not printed:\n%s", out)
		}
		if !strings.Contains(out+errOut, "falling back") || !strings.Contains(out, "open a new terminal") {
			t.Fatalf("fallback message missing:\n%s", out)
		}
		if data, _ := os.ReadFile(filepath.Join(e.home, ".bashrc")); !strings.Contains(string(data), `export PATH="$HOME/.local/bin:$PATH"`) {
			t.Fatalf("PATH entry missing from .bashrc:\n%s", data)
		}
	})

	t.Run("no sudo", func(t *testing.T) {
		e := newInstallerEnvWith(t, base)
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("no-sudo install failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(e.userBin, "miro")); err != nil {
			t.Fatalf("user binary missing: %v", err)
		}
		if !strings.Contains(out, "open a new terminal") {
			t.Fatalf("new-terminal message missing:\n%s", out)
		}
	})
}

func TestInstallAddsRCPathOnce(t *testing.T) {
	sums := testBinaryHash + "  miro-linux-amd64\n"
	cases := []struct {
		name string
		opts installerOpts
		rc   string
		line string
	}{
		{
			name: "bash",
			opts: installerOpts{shell: "/bin/bash"},
			rc:   ".bashrc",
			line: `export PATH="$HOME/.local/bin:$PATH"`,
		},
		{
			name: "zsh",
			opts: installerOpts{shell: "/bin/zsh"},
			rc:   ".zshrc",
			line: `export PATH="$HOME/.local/bin:$PATH"`,
		},
		{
			name: "fish",
			opts: installerOpts{shell: "/bin/fish"},
			rc:   filepath.Join(".config", "fish", "config.fish"),
			line: `fish_add_path "$HOME/.local/bin"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := tc.opts
			opts.sumsStatus = "200"
			opts.sumsBody = sums
			opts.actualHash = testBinaryHash
			e := newInstallerEnvWith(t, opts)
			rcPath := filepath.Join(e.home, tc.rc)
			for run := 0; run < 2; run++ {
				out, errOut, err := e.run(t, "v0.1.8")
				if err != nil {
					t.Fatalf("run %d failed: %v\n%s%s", run+1, err, out, errOut)
				}
				if !strings.Contains(out, "open a new terminal") {
					t.Fatalf("run %d missing new-terminal message:\n%s", run+1, out)
				}
				data, rerr := os.ReadFile(rcPath)
				if rerr != nil {
					t.Fatalf("run %d: rc file missing: %v", run+1, rerr)
				}
				if got := strings.Count(string(data), tc.line); got != 1 {
					t.Fatalf("run %d: rc line count = %d, want 1:\n%s", run+1, got, data)
				}
			}
		})
	}
}

func writeOldMiro(t *testing.T, path string) {
	t.Helper()
	writeTestExe(t, path, "#!/bin/sh\nif [ \"$1\" = \"-h\" ]; then printf 'miro — package-manager mirror switcher\\n'; exit 0; fi\nexit 1\n")
}

func writeOtherTool(t *testing.T, path string) {
	t.Helper()
	writeTestExe(t, path, "#!/bin/sh\nprintf 'some other tool\\n'\n")
}

func TestInstallOldLocalCopyHandling(t *testing.T) {
	sums := testBinaryHash + "  miro-linux-amd64\n"
	base := installerOpts{
		sumsStatus: "200",
		sumsBody:   sums,
		actualHash: testBinaryHash,
		uid:        "0",
	}

	t.Run("regular miro copy removed", func(t *testing.T) {
		e := newInstallerEnvWith(t, base)
		old := filepath.Join(e.userBin, "miro")
		writeOldMiro(t, old)
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("install failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("old miro copy still exists: %v", err)
		}
		if _, err := os.Stat(filepath.Join(e.systemBin, "miro")); err != nil {
			t.Fatalf("new install missing: %v", err)
		}
	})

	t.Run("other executable kept and warned", func(t *testing.T) {
		e := newInstallerEnvWith(t, base)
		old := filepath.Join(e.userBin, "miro")
		writeOtherTool(t, old)
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("install failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Stat(old); err != nil {
			t.Fatalf("other tool was removed: %v", err)
		}
		if !strings.Contains(out+errOut, "still exists") {
			t.Fatalf("missing warning:\n%s%s", out, errOut)
		}
	})

	t.Run("symlink kept and warned", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on Windows")
		}
		e := newInstallerEnvWith(t, base)
		old := filepath.Join(e.userBin, "miro")
		target := filepath.Join(e.root, "old-miro")
		writeOldMiro(t, target)
		if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, old); err != nil {
			t.Skipf("symlink failed: %v", err)
		}
		out, errOut, err := e.run(t, "v0.1.8")
		if err != nil {
			t.Fatalf("install failed: %v\n%s%s", err, out, errOut)
		}
		if _, err := os.Lstat(old); err != nil {
			t.Fatalf("symlink was removed: %v", err)
		}
		if !strings.Contains(out+errOut, "still exists") {
			t.Fatalf("missing warning:\n%s%s", out, errOut)
		}
	})

	t.Run("failed install keeps old copy", func(t *testing.T) {
		blocked := filepath.Join(t.TempDir(), "blocked")
		if err := os.WriteFile(blocked, []byte("not a directory"), 0o644); err != nil {
			t.Fatal(err)
		}
		opts := base
		opts.installDir = blocked
		e := newInstallerEnvWith(t, opts)
		old := filepath.Join(e.userBin, "miro")
		writeOldMiro(t, old)
		if _, _, err := e.run(t, "v0.1.8"); err == nil {
			t.Fatal("install should fail when destination is a file")
		}
		if _, err := os.Stat(old); err != nil {
			t.Fatalf("old copy removed after failed install: %v", err)
		}
	})
}
