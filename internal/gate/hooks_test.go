package gate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Each hook must run the right check and pass a refusal on to Git.
func TestHooksRunTheGate(t *testing.T) {
	for _, c := range []struct {
		hook string
		args []string
		want string
	}{
		{"pre-commit", nil, "run ./cmd/gate pre-commit\n"},
		{"commit-msg", []string{"a message file"}, "run ./cmd/gate commit-msg a message file\n"},
		{"pre-push", []string{"origin", "https://example.com/r"}, "run ./cmd/gate history\n"},
	} {
		t.Run(c.hook, func(t *testing.T) {
			script, err := filepath.Abs(filepath.Join("../../.githooks", c.hook))
			if err != nil {
				t.Fatal(err)
			}
			tools := t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "go"), []byte("#!/bin/sh\necho \"$@\"\nexit 3\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(script, c.args...)
			cmd.Env = []string{"PATH=" + tools + ":/usr/bin:/bin"}
			out, err := cmd.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 3 || string(out) != c.want {
				t.Errorf("got %v and %q, want exit code 3 and %q", err, out, c.want)
			}
		})
	}
}
