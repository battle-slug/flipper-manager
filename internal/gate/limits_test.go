package gate

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// shorten makes the gate stop a program sooner.
func shorten(t *testing.T, program string, limit time.Duration) {
	before := limits[program]
	limits[program] = limit
	t.Cleanup(func() { limits[program] = before })
}

func TestEveryProgramHasATimeLimit(t *testing.T) {
	shorten(t, "others", 100*time.Millisecond)
	if _, err := command(t.Context(), "", nil, nil, "sleep", "20"); err == nil || !strings.Contains(err.Error(), "gate: sleep 20: took longer than 100ms and was stopped") {
		t.Errorf("got error %v, want one that says what took too long", err)
	}
}

// make's tests are programs that make started. They end with it when it takes
// too long, even if they ignore polite signals, as this one does.
func TestTheTimeLimitStopsWhatAProgramStarted(t *testing.T) {
	dir := t.TempDir()
	// A busy Mac can need longer than the first limits to start the script.
	for limit := 50 * time.Millisecond; limit < time.Minute; limit *= 2 {
		shorten(t, "others", limit)
		if _, err := command(t.Context(), dir, nil, nil, "sh", "-c", "trap '' TERM; sleep 60 & echo $! > child; wait"); err == nil {
			t.Fatal("got no error")
		}
		child, _ := os.ReadFile(filepath.Join(dir, "child"))
		if pid, err := strconv.Atoi(strings.TrimSpace(string(child))); err == nil {
			expectEnd(t, pid)
			return
		}
	}
	t.Fatal("the script started nothing")
}

// expectEnd makes sure that a program ends, which takes a moment after a signal.
func expectEnd(t *testing.T, pid int) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("what the program started still runs")
		}
	}
}

// Before a push, git can ask for a password at the terminal. The terminal stops
// a program outside the gate's own group of programs that reads from it.
func TestGitStaysInTheGatesGroupOfPrograms(t *testing.T) {
	tools := t.TempDir()
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte("#!/bin/sh\nps -o pgid= -p $$\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	group, err := command(t.Context(), "", nil, nil, "git", "ls-remote")
	if want := strconv.Itoa(syscall.Getpgrp()); err != nil || strings.TrimSpace(group) != want {
		t.Errorf("got the group %q and error %v, want %s", group, err, want)
	}
}

// What a program started itself can keep the output open after it is stopped.
func TestTheGateDoesNotWaitForOtherPrograms(t *testing.T) {
	t.Parallel()
	begin := time.Now()
	if _, err := command(t.Context(), "", nil, nil, "sh", "-c", "sleep 20 & exit 1"); err == nil {
		t.Error("got no error")
	}
	if took := time.Since(begin); took > 15*time.Second {
		t.Errorf("the gate waited for %v", took)
	}
}

// Go knows which test hangs, the gate does not.
func TestAHangingTestIsNamed(t *testing.T) {
	shorten(t, "go", time.Minute+500*time.Millisecond)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":    "module example.com/m\n",
		"m_test.go": "package m\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestForever(t *testing.T) { time.Sleep(80 * time.Second) }\n",
	})
	if err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", nil, io.Discard); err == nil || !strings.Contains(err.Error(), "running tests:\n\t\tTestForever") {
		t.Errorf("got error %v, want one that names the test", err)
	}
}
