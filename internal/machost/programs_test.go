package machost

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.bug.st/serial"

	"flippermanager/internal/usb"
)

// TestMain lets this test program also play other programs, see standIn.
func TestMain(m *testing.M) {
	if os.Getenv("STAND_IN") == "" {
		os.Exit(m.Run())
	}
	for _, file := range os.Args[1:] {
		if _, err := syscall.Open(file, syscall.O_RDWR|syscall.O_NOCTTY, 0); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	fmt.Println("ready")
	io.Copy(io.Discard, os.Stdin)
}

// standIn runs a program with the given path that has the files open until the
// test ends. It returns its process ID.
func standIn(t *testing.T, program string, files ...string) int {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(program), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(self, program); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program, files...)
	// Without the second setting the race detector waits for a second at the end.
	cmd.Env = []string{"STAND_IN=yes", "GORACE=atexit_sleep_ms=0"}
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		input.Close()
		cmd.Wait()
	})
	if line, err := bufio.NewReader(output).ReadString('\n'); line != "ready\n" {
		t.Fatalf("the stand-in said %q, %v", line, err)
	}
	return cmd.Process.Pid
}

func TestHoldersWithTheRealPrograms(t *testing.T) {
	t.Setenv("LC_ALL", "C") // names with accents must not depend on how the manager was started
	mac := &host{run: run, openPort: serial.Open}
	_, p := terminal(t)
	conn, err := mac.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got, err := mac.Holders(t.Context(), p); err != nil || len(got) != 0 {
		t.Errorf("only this test has the port open: Holders = %v, %v, want nobody", got, err)
	}

	app := standIn(t, filepath.Join(t.TempDir(), "Zoë Tést.app/Contents/MacOS/helper"), p.Path)
	tool := standIn(t, filepath.Join(t.TempDir(), "serial tool"), p.Path)
	got, err := mac.Holders(t.Context(), p)
	want := []usb.Holder{{PID: app, Name: "Zoë Tést"}, {PID: tool, Name: "serial tool"}}
	byName := func(a, b usb.Holder) int { return cmp.Compare(a.Name, b.Name) }
	slices.SortFunc(got, byName)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Holders = %v, %v, want %v", got, err, want)
	}
}

func TestQFlipperRunningWithTheRealPgrep(t *testing.T) {
	var pids []string // all that pgrep found, so that an open qFlipper does not disturb the test
	mac := &host{run: func(ctx context.Context, program string, args ...string) (string, string, int, error) {
		stdout, stderr, exit, err := run(ctx, program, args...)
		pids = strings.Fields(stdout)
		return stdout, stderr, exit, err
	}}
	for name, want := range map[string]bool{
		"qFlipper":     true,
		"qflipper-CLI": true,
		"qFlipper2":    false,
		"notqFlipper":  false,
	} {
		pid := strconv.Itoa(standIn(t, filepath.Join(t.TempDir(), name)))
		got, err := mac.QFlipperRunning(t.Context())
		if err != nil || slices.Contains(pids, pid) != want || want && !got {
			t.Errorf("%s is open: QFlipperRunning = %v, %v and pgrep found it = %v, want %v", name, got, err, slices.Contains(pids, pid), want)
		}
	}
}

// This asks the Mac the test runs on. What it finds is private, so only errors
// are shown.
func TestNewAsksTheRealMac(t *testing.T) {
	mac := New()
	if _, err := mac.Find(t.Context()); err != nil {
		t.Errorf("Find: %v", err)
	}
	if _, err := mac.QFlipperRunning(t.Context()); err != nil {
		t.Errorf("QFlipperRunning: %v", err)
	}
	missing := usb.Port{Path: filepath.Join(t.TempDir(), "missing")}
	if _, err := mac.Open(missing); err != usb.ErrGone {
		t.Errorf("Open = %v, want ErrGone", err)
	}
	if _, err := mac.Holders(t.Context(), missing); err == nil {
		t.Error("Holders of a missing port gave no error, so nothing was checked")
	}
}
