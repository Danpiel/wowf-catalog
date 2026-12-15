package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Danpiel/wowf-catalog/deploy"
)

// The pod's launcher (deploy/launcher.sh): how it reads GitHub's ref list and checks a build. It runs with sh, which
// CI and the pod (busybox) have.

func launcher(t *testing.T, stdin, script string, env ...string) (string, error) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh here")
	}
	path := filepath.Join(t.TempDir(), "launcher.sh")
	if err := os.WriteFile(path, []byte(deploy.Launcher), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, "-c", `. "$0" && `+script, filepath.ToSlash(path))
	cmd.Env = append(os.Environ(), append([]string{"WOWF_LAUNCHER_LIB=1"}, env...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func pkt(line string) string { return fmt.Sprintf("%04x%s", len(line)+4, line) }

func TestLauncherRefs(t *testing.T) {
	main := strings.Repeat("a1", 20)
	other := strings.Repeat("b2", 20)
	build := strings.Repeat("c3", 20)
	refs := pkt("# service=git-upload-pack\n") + "0000" +
		pkt(main+" HEAD\x00multi_ack thin-pack side-band symref=HEAD:refs/heads/main agent=git/github\n") +
		pkt(main+" refs/heads/main\n") + pkt(other+" refs/heads/mainline\n") +
		pkt(build+" refs/tags/build-"+main[:12]+"\n") + "0000"
	for ref, want := range map[string]string{"refs/heads/main": main, "refs/heads/mainline": other,
		"refs/tags/build-" + main[:12]: build, "refs/heads/nope": "", "refs/tags/build-" + other[:12]: ""} {
		got, err := launcher(t, refs, "ref_sha "+ref)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, got, want, ref)
	}
	// the first ref of the list (behind "0000", its capabilities after a NUL) is found too
	got, err := launcher(t, pkt("# service=git-upload-pack\n")+"0000"+pkt(main+" refs/heads/main\x00caps\n")+"0000",
		"ref_sha refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, got, main)
	got, _ = launcher(t, "", "short "+main)
	equal(t, got, main[:12])
}

func TestLauncherSums(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"wowf-linux-amd64.gz": "server", "wowf-tests-linux-amd64.gz": "tests",
		"wowf-linux-arm64.gz": "arm server", "wowf-tests-linux-arm64.gz": "arm tests"}
	var sums strings.Builder
	for _, name := range []string{"wowf-linux-amd64.gz", "wowf-linux-arm64.gz", "wowf-tests-linux-amd64.gz", "wowf-tests-linux-arm64.gz"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(files[name]))
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// (the launcher sets ARCH from uname when it starts; sourced, the test sets it)
	check := func(arch string) error {
		_, err := launcher(t, "", `ARCH=`+arch+` && check_sums "$DIR"`, "DIR="+filepath.ToSlash(dir))
		return err
	}
	write(sums.String())
	if err := check("amd64"); err != nil {
		t.Errorf("good amd64 build refused: %v", err)
	}
	if err := check("arm64"); err != nil {
		t.Errorf("good arm64 build refused: %v", err)
	}
	// a changed file
	os.WriteFile(filepath.Join(dir, "wowf-linux-amd64.gz"), []byte("something else"), 0o644)
	if check("amd64") == nil {
		t.Error("a changed server passed")
	}
	if err := check("arm64"); err != nil {
		t.Errorf("the other machine's build is not touched: %v", err)
	}
	// a file the sums do not name
	var arm strings.Builder
	for _, line := range strings.SplitAfter(sums.String(), "\n") {
		if !strings.Contains(line, "tests-linux-arm64") {
			arm.WriteString(line)
		}
	}
	write(arm.String())
	if check("arm64") == nil {
		t.Error("a build without the tests' sum passed")
	}
}
