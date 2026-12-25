package manager

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"flippermanager/internal/fakeflipper"
)

// role tells this test program to be a manager instead, because a signal concerns
// a whole process.
const role = "FLIPPER_MANAGER_TEST_ROLE"

func TestMain(m *testing.M) {
	var out io.Writer = os.Stdout
	switch os.Getenv(role) {
	case "":
		os.Exit(m.Run())
	case "manager":
	case "manager that hangs at the end":
		out = hangsAtTheEnd{}
	case "two presses of Control-C":
		ctx, _ := catchSignals(context.Background())
		pressControlC()
		<-ctx.Done()
		pressControlC()
		giveUp()
	case "manager in a window that closes":
		out = windowCloses{}
	}
	os.Exit(Run(context.Background(), os.Args[1:], fakeflipper.New().Host(), nil, madeUpPage, works, out))
}

func works(string) error { return nil }

// hangsAtTheEnd keeps the program from ending, as a serial port could that does not
// close, and presses Control-C once more.
type hangsAtTheEnd struct{}

func (hangsAtTheEnd) Write(p []byte) (int, error) {
	if string(p) != "Stopped.\n" {
		return os.Stdout.Write(p)
	}
	pressControlC()
	giveUp()
	return 0, nil
}

func pressControlC() {
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		panic(err)
	}
}

// giveUp ends the process if the signal has not done it after a long time.
func giveUp() {
	time.Sleep(2 * time.Second)
	os.Exit(1)
}

// windowCloses sends the signals again while the program stops. When a window
// closes, the shell and the Mac may both send a hangup.
type windowCloses struct{}

func (windowCloses) Write(p []byte) (int, error) {
	if string(p) == "Stopped.\n" {
		last := make(chan os.Signal, 1)
		signal.Notify(last, syscall.SIGUSR1)
		for _, again := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGUSR1} {
			if err := syscall.Kill(os.Getpid(), again); err != nil {
				return 0, err
			}
		}
		<-last // now the others have arrived too
	}
	return os.Stdout.Write(p)
}

// child is a manager in a process of its own.
type child struct {
	*exec.Cmd
	out *bufio.Reader
}

// startChild starts a manager that ends with the test at the latest.
func startChild(t *testing.T, as string, args ...string) *child {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	c := &child{Cmd: exec.CommandContext(ctx, os.Args[0], args...)}
	// The race detector would let every process sleep for a second before it ends.
	c.Env = append(os.Environ(), role+"="+as, "GORACE=atexit_sleep_ms=0")
	c.Stderr = os.Stderr
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		c.Wait()
	})
	c.out = bufio.NewReader(out)
	return c
}

// end waits until the child has ended. It returns the rest of what it printed.
func (c *child) end(t *testing.T) (printed string, state *os.ProcessState) {
	t.Helper()
	rest, err := io.ReadAll(c.out)
	if err != nil {
		t.Error(err)
	}
	var exit *exec.ExitError
	if err := c.Wait(); err != nil && !errors.As(err, &exit) {
		t.Error(err)
	}
	return string(rest), c.ProcessState
}

// address reads what the child prints until it has its address.
func (c *child) address(t *testing.T) string {
	t.Helper()
	line, err := c.out.ReadString('\n')
	_, address, found := strings.Cut(line, "running at ")
	if err != nil || !found {
		t.Fatalf("the program printed %q, %v, want its address", line, err)
	}
	return strings.TrimSpace(address)
}

func (c *child) send(t *testing.T, what os.Signal) {
	t.Helper()
	if err := c.Process.Signal(what); err != nil {
		t.Fatal(err)
	}
}

// Closing the Terminal window sends a hangup.
func TestSignalsStopTheProgram(t *testing.T) {
	for _, sent := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sent.String(), func(t *testing.T) {
			child := startChild(t, "manager", "--port", freePort(t))
			page := connect(t, child.address(t))
			receive(t, page, "state")
			child.send(t, sent)
			receive(t, page, "stopping")
			page.Read(t.Context()) // answers the goodbye
			if printed, state := child.end(t); state.ExitCode() != 0 || !strings.HasSuffix(printed, "\nStopped.\n") {
				t.Errorf("got %v and %q, want 0 and Stopped. at the end", state, printed)
			}
		})
	}
}

// wantInterrupted checks that Control-C ended the child, and not the child itself.
func (c *child) wantInterrupted(t *testing.T) {
	t.Helper()
	_, state := c.end(t)
	if status := state.Sys().(syscall.WaitStatus); !status.Signaled() || status.Signal() != syscall.SIGINT {
		t.Errorf("the program ended with %v, want the second Control-C to end it", state)
	}
}

func TestASecondControlCEndsTheProgramAtOnce(t *testing.T) {
	child := startChild(t, "manager that hangs at the end", "--port", freePort(t))
	child.address(t)
	child.send(t, syscall.SIGINT)
	child.wantInterrupted(t)
}

// The second one counts from the first moment on.
func TestTwoQuickPressesOfControlCEndTheProgram(t *testing.T) {
	for range 5 {
		startChild(t, "two presses of Control-C").wantInterrupted(t)
	}
}

func TestMoreHangupsDoNotCutTheStopShort(t *testing.T) {
	child := startChild(t, "manager in a window that closes", "--port", freePort(t))
	child.address(t)
	child.send(t, syscall.SIGHUP)
	if printed, state := child.end(t); state.ExitCode() != 0 || !strings.HasSuffix(printed, "\nStopped.\n") {
		t.Errorf("the program ended with %v and printed %q, want it to stop in its own time", state, printed)
	}
}
