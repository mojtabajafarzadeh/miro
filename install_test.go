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

type installerEnv struct {
	dir     string
	install string
	env     []string
}

func newInstallerEnv(t *testing.T, sumsStatus, sumsBody, actualHash string) installerEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh needs bash on Unix")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not found")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	home := filepath.Join(root, "home")
	tmp := filepath.Join(root, "tmp")
	dest := filepath.Join(root, "dest")
	for _, d := range []string{bin, home, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("uname", "#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo x86_64;; *) echo Linux;; esac\n")
	write("sha256sum", "#!/bin/sh\nprintf '%s  miro\\n' \"$FAKE_SHA\"\n")
	write("shasum", "#!/bin/sh\nprintf '%s  miro\\n' \"$FAKE_SHA\"\n")
	write("curl", `#!/bin/sh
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
	// Keep the test hermetic: no real HOME, TMPDIR or installer env leaks in.
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "TMPDIR=") ||
			strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "MIRO_") ||
			strings.HasPrefix(kv, "FAKE_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"TMPDIR="+tmp,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"MIRO_INSTALL_DIR="+dest,
		"FAKE_SUMS_STATUS="+sumsStatus,
		"FAKE_SUMS_BODY="+sumsBody,
		"FAKE_SHA="+actualHash,
	)
	return installerEnv{dir: root, install: dest, env: env}
}

func (e installerEnv) run(t *testing.T, version string) (string, string, error) {
	t.Helper()
	cmd := exec.Command("bash", "install.sh")
	cmd.Env = append(append([]string{}, e.env...), "MIRO_VERSION="+version)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestInstallScriptSyntax(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash is required")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not found")
	}
	if out, err := exec.Command("bash", "-n", "install.sh").CombinedOutput(); err != nil {
		t.Fatalf("bash -n install.sh: %v\n%s", err, out)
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

