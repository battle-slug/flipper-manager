package gate

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each hook must run the right check and pass a refusal on to Git. The user's own
// settings for Go, such as another go.mod or a workspace, must not change what
// runs. An empty GOFLAGS would let in the one that "go env -w" saved.
func TestHooksRunTheGate(t *testing.T) {
	for _, c := range []struct {
		hook string
		args []string
		want string
	}{
		{"pre-commit", nil, "-mod=readonly off\nrun\n./cmd/gate\npre-commit\n"},
		{"commit-msg", []string{"a message file"}, "-mod=readonly off\nrun\n./cmd/gate\ncommit-msg\na message file\n"},
		{"pre-push", []string{"origin", "https://example.com/r"}, "-mod=readonly off\nrun\n./cmd/gate\npre-push\norigin\nhttps://example.com/r\n"},
	} {
		t.Run(c.hook, func(t *testing.T) {
			t.Parallel()
			script, err := filepath.Abs(filepath.Join("../../.githooks", c.hook))
			if err != nil {
				t.Fatal(err)
			}
			tools := t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "go"), []byte("#!/bin/sh\nprintf '%s\\n' \"$GOFLAGS $GOWORK\" \"$@\"\nexit 3\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(script, c.args...)
			cmd.Dir = "../.." // Git runs hooks in the top folder
			cmd.Env = []string{"PATH=" + tools + ":/usr/bin:/bin", "GOFLAGS=-modfile=other.mod", "GOWORK=other.work"}
			out, err := cmd.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 3 || string(out) != c.want {
				t.Errorf("got %v and %q, want exit code 3 and %q", err, out, c.want)
			}
		})
	}
}

// A new copy of the repository has no checks until they are installed, and other
// tools can switch them off later. This test is the only thing that notices.
func TestTheChecksAreOnInThisCopy(t *testing.T) {
	if _, err := os.Stat("../../.git"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("nobody commits from a copy without a .git folder")
	}
	if !checksAreOn(t, "../..") {
		t.Error("Git does not run the checks here. Switch them on with: go run ./cmd/gate install")
	}
}

// checksAreOn returns whether Git runs the hooks of this version in a work folder.
func checksAreOn(t *testing.T, dir string) bool {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--git-path", "hooks").Output()
	if err != nil {
		t.Fatal(err)
	}
	shared, hooks, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push"} {
		if installed, _ := os.ReadFile(filepath.Join(hooks, name)); !bytes.Equal(installed, hook) {
			return false
		}
	}
	_, err = os.Stat(filepath.Join(hooks, "gate"))
	return err == nil && hooks == filepath.Join(shared, "hooks")
}

func TestChecksAreOn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	if checksAreOn(t, dir) {
		t.Error("the checks count as on in a new copy")
	}
	writeFiles(t, dir, map[string]string{"go.mod": "module example.com/m\n", "cmd/gate/main.go": "package main\n\nfunc main() {}\n"})
	var out strings.Builder
	if Main(t.Context(), dir, []string{"install"}, strings.NewReader(""), &out) != 0 {
		t.Fatal(out.String())
	}
	if !checksAreOn(t, dir) {
		t.Error("the checks count as off after install")
	}
	writeFiles(t, dir, map[string]string{".git/hooks/commit-msg": "#!/bin/sh\nexec go run ./cmd/gate commit-msg \"$1\"\n"})
	if checksAreOn(t, dir) {
		t.Error("the checks count as on although a hook is from an older version")
	}
	if Main(t.Context(), dir, []string{"install"}, strings.NewReader(""), &out) != 0 {
		t.Fatal(out.String())
	}
	git("config", "core.hooksPath", ".husky/_") // what another tool does
	if checksAreOn(t, dir) {
		t.Error("the checks count as on although Git looks for hooks elsewhere")
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		file := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}
