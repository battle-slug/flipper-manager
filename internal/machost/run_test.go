package machost

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRunKeepsOutputAndExitCodeApart(t *testing.T) {
	stdout, stderr, exit, err := run(t.Context(), "/bin/sh", "-c", "echo found; echo complaint >&2; exit 3")
	if stdout != "found\n" || stderr != "complaint\n" || exit != 3 || err != nil {
		t.Errorf("run = %q, %q, %d, %v, want found, complaint, 3 and no error", stdout, stderr, exit, err)
	}
}

// lsof starts a helper, which can live on and keep the output open.
func TestRunEndsWhenCancelled(t *testing.T) {
	started, hold := filepath.Join(t.TempDir(), "started"), filepath.Join(t.TempDir(), "hold")
	for _, pipe := range []string{started, hold} {
		if err := syscall.Mkfifo(pipe, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, _, _, err := run(ctx, "/bin/sh", "-c", `cat "$1" & echo > "$2"; wait`, "sh", hold, started)
		ended <- err
	}()
	if _, err := os.ReadFile(started); err != nil { // waits for the helper
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-ended:
		if err != context.Canceled {
			t.Errorf("run = %v, want context.Canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("run still waits for the helper")
	}
	if err := os.WriteFile(hold, nil, 0o600); err != nil { // lets the helper end
		t.Error(err)
	}
}

// An answer that was cut off could hide the program that has the port.
func TestRunRefusesEndlessOutput(t *testing.T) {
	for name, script := range map[string]string{
		"output":    "head -c 5000000 /dev/zero",
		"complaint": "head -c 5000000 /dev/zero >&2",
	} {
		stdout, stderr, _, err := run(t.Context(), "/bin/sh", "-c", script)
		if err == nil || stdout != "" || stderr != "" {
			t.Errorf("%s of 5 MB: run = %d and %d bytes, %v, want only an error", name, len(stdout), len(stderr), err)
		}
	}
}
