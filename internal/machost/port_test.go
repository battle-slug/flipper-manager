package machost

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"go.bug.st/serial"

	"flippermanager/internal/usb"
)

func TestOpenSaysWhyItFailed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	plain := filepath.Join(t.TempDir(), "plain")
	vanishing := filepath.Join(t.TempDir(), "vanishing")
	for _, file := range []string{plain, vanishing} {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fail := func(err error) func(string, *serial.Mode) (serial.Port, error) {
		return func(string, *serial.Mode) (serial.Port, error) { return nil, err }
	}
	busy := &serial.PortError{} // the code of the zero value is PortBusy

	for _, test := range []struct {
		name string
		path string
		open func(string, *serial.Mode) (serial.Port, error)
		want error // nil for any other machost error
	}{
		{"no such port", missing, serial.Open, usb.ErrGone},
		{"in use", plain, fail(busy), usb.ErrBusy},
		{"unplugged, path still there", plain, fail(syscall.ENXIO), usb.ErrGone},
		{"unplugged while opening", vanishing, func(path string, mode *serial.Mode) (serial.Port, error) {
			port, err := serial.Open(path, mode)
			os.Remove(path)
			return port, err
		}, usb.ErrGone},
		{"not a serial port", plain, serial.Open, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			conn, err := (&host{openPort: test.open}).Open(usb.Port{Path: test.path})
			if conn != nil || err == nil {
				t.Fatalf("Open = %v, %v, want only an error", conn, err)
			}
			if test.want != nil && err != test.want {
				t.Errorf("Open = %v, want %v", err, test.want)
			}
			if test.want == nil && (errors.Is(err, usb.ErrGone) || errors.Is(err, usb.ErrBusy) || !strings.HasPrefix(err.Error(), "machost: ")) {
				t.Errorf("Open = %v, want a machost error", err)
			}
			if strings.Contains(err.Error(), test.path) {
				t.Errorf("the error contains the path: %v", err)
			}
		})
	}
}

// terminal makes a pseudo-terminal. The test plays the Flipper at one end, and
// the other end has a path that can be opened like a serial port.
func terminal(t *testing.T) (flipper *os.File, p usb.Port) {
	t.Helper()
	flipper, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { flipper.Close() })
	var name [128]byte
	control(t, flipper, syscall.TIOCPTYGRANT, nil)
	control(t, flipper, syscall.TIOCPTYUNLK, nil)
	control(t, flipper, syscall.TIOCPTYGNAME, unsafe.Pointer(&name))
	path, _, _ := bytes.Cut(name[:], []byte{0})
	return flipper, usb.Port{Path: string(path), Name: "Testname"}
}

// control sends a terminal one of the kernel's control requests.
func control(t *testing.T, terminal *os.File, request uintptr, argument unsafe.Pointer) {
	t.Helper()
	if _, _, err := syscall.Syscall(syscall.SYS_IOCTL, terminal.Fd(), request, uintptr(argument)); err != 0 {
		t.Fatal(err)
	}
}

// openTerminal opens a pseudo-terminal the way the manager opens the Flipper.
func openTerminal(t *testing.T) (flipper *os.File, conn usb.Conn) {
	t.Helper()
	flipper, p := terminal(t)
	conn, err := (&host{openPort: serial.Open}).Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return flipper, conn
}

func TestOpenPortCarriesEveryByte(t *testing.T) {
	flipper, conn := openTerminal(t)
	var settings syscall.Termios
	control(t, flipper, syscall.TIOCGETA, unsafe.Pointer(&settings))
	if settings.Ispeed != 230400 || settings.Ospeed != 230400 {
		t.Errorf("the port runs at %d and %d baud, want 230400", settings.Ispeed, settings.Ospeed)
	}

	var every, got [256]byte
	for i := range every {
		every[i] = byte(i)
	}
	if n, err := conn.Write(every[:]); n != 256 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if _, err := io.ReadFull(flipper, got[:]); err != nil || got != every {
		t.Errorf("the Flipper got %x, %v", got, err)
	}
	got = [256]byte{}
	if _, err := flipper.Write(every[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(conn, got[:]); err != nil || got != every {
		t.Errorf("the Mac got %x, %v", got, err)
	}
}

func TestReadSaysHowMuchArrived(t *testing.T) {
	flipper, conn := openTerminal(t)
	if _, err := flipper.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 10)
	if n, err := conn.Read(got); n != 3 || err != nil || string(got[:3]) != "abc" {
		t.Errorf("Read = %d, %v with %q, want the 3 bytes abc", n, err, got)
	}
}

// A signal can end a Write early. The caller has to send the rest again.
func TestWriteSaysHowMuchWasAccepted(t *testing.T) {
	f := newFakePort()
	f.accepts = 3
	if n, err := openFake(t, f).Write([]byte("hello")); n != 3 || err != nil {
		t.Errorf("Write = %d, %v, want 3", n, err)
	}
}

func TestUnpluggedPortIsGone(t *testing.T) {
	flipper, conn := openTerminal(t)
	flipper.Close()
	if n, err := conn.Read(make([]byte, 10)); n != 0 || err != usb.ErrGone {
		t.Errorf("Read = %d, %v, want ErrGone", n, err)
	}
	if n, err := conn.Write([]byte("x")); n != 0 || err != usb.ErrGone {
		t.Errorf("Write = %d, %v, want ErrGone", n, err)
	}
}

// The library does not notice a late Write. It would go to whatever file has
// been given the number of the closed handle.
func TestClosedPortLeavesOtherFilesAlone(t *testing.T) {
	_, conn := openTerminal(t)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	var files []*os.File // these get the numbers that have just become free
	for range 5 {
		file, err := os.CreateTemp(t.TempDir(), "")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		files = append(files, file)
	}

	if n, err := conn.Write([]byte("x")); n != 0 || err != usb.ErrGone {
		t.Errorf("Write = %d, %v, want ErrGone", n, err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || err != usb.ErrGone {
		t.Errorf("Read = %d, %v, want ErrGone", n, err)
	}
	if err := conn.SetDTR(true); err != usb.ErrGone {
		t.Errorf("SetDTR = %v, want ErrGone", err)
	}
	for _, file := range files {
		if info, err := file.Stat(); err != nil || info.Size() != 0 {
			t.Errorf("%d bytes were written to an unrelated file, %v", info.Size(), err)
		}
	}
}

func TestCloseEndsABlockedWrite(t *testing.T) {
	flipper, conn := openTerminal(t)
	wrote, closed := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := conn.Write(make([]byte, 64<<10)) // far more than fits
		wrote <- err
	}()
	if _, err := flipper.Read(make([]byte, 1)); err != nil { // waits until data has come
		t.Fatal(err)
	}
	go func() { closed <- conn.Close() }()
	for range 2 {
		select {
		case err := <-wrote:
			if err != usb.ErrGone {
				t.Errorf("Write = %v, want ErrGone because most of the data was lost", err)
			}
		case err := <-closed:
			if err != nil {
				t.Errorf("Close = %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Close and Write block each other")
		}
	}
}

// fakePort is the library's port to a Flipper that takes no data. It behaves
// like a real one did in experiments with pseudo-terminals.
type fakePort struct {
	serial.Port // the methods the manager does not use
	mu          sync.Mutex
	unsent      int           // bytes waiting in the output buffer
	flushed     chan struct{} // closed and replaced when the buffer is emptied
	using       int           // calls in progress that use the handle
	readTimeout time.Duration
	timeoutErr  error // what SetReadTimeout returns
	input       chan []byte
	closed      chan struct{}
	dtr         []bool        // the signals that were set
	dtrTakes    time.Duration // how long setting one takes
	err         error         // what Read, Write and SetDTR return
	accepts     int           // if set, Write takes only this many bytes
	closes      int
	closeErr    error         // what Close returns
	closeTakes  time.Duration // how long the kernel needs to close the port
	misuse      string        // how a closed handle was used
}

func newFakePort() *fakePort {
	return &fakePort{
		flushed:     make(chan struct{}),
		readTimeout: serial.NoTimeout,
		input:       make(chan []byte),
		closed:      make(chan struct{}),
	}
}

func (f *fakePort) SetReadTimeout(timeout time.Duration) error {
	f.readTimeout = timeout
	return f.timeoutErr
}

// use counts a call that uses the handle until the returned function is called.
func (f *fakePort) use() (end func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.using++
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.using--
	}
}

func (f *fakePort) SetDTR(ready bool) error {
	defer f.use()()
	f.dtr = append(f.dtr, ready)
	time.Sleep(f.dtrTakes)
	return f.err
}

// Read returns nothing when the time is up, and an error after Close.
func (f *fakePort) Read(p []byte) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	defer f.use()()
	var timeout <-chan time.Time
	if f.readTimeout != serial.NoTimeout {
		timeout = time.After(f.readTimeout)
	}
	select {
	case data := <-f.input:
		return copy(p, data), nil
	case <-timeout:
		return 0, nil
	case <-f.closed:
		return 0, errors.New("bad file descriptor")
	}
}

// Write returns once everything fits into the buffer of 1 KB.
func (f *fakePort) Write(p []byte) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	if f.accepts > 0 {
		return f.accepts, nil
	}
	defer f.use()()
	for left := len(p); ; {
		f.mu.Lock()
		fits := min(left, 1024-f.unsent)
		f.unsent += fits
		flushed := f.flushed
		f.mu.Unlock()
		if left -= fits; left == 0 {
			return len(p), nil
		}
		<-flushed
	}
}

func (f *fakePort) ResetOutputBuffer() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closes > 0 {
		f.misuse = "output discarded on a closed handle"
	}
	f.unsent = 0
	close(f.flushed)
	f.flushed = make(chan struct{})
	return nil
}

// Close waits for output that was not sent.
func (f *fakePort) Close() error {
	f.mu.Lock()
	unsent := f.unsent
	if f.using > 0 {
		f.misuse = "closed while a call was using the handle"
	}
	f.closes++
	first := f.closes == 1
	f.mu.Unlock()
	if unsent > 0 {
		time.Sleep(30 * time.Second)
	}
	time.Sleep(f.closeTakes)
	if first {
		close(f.closed)
	}
	return f.closeErr
}

// openFake opens a fake port the way the manager opens the Flipper.
func openFake(t *testing.T, f *fakePort) usb.Conn {
	t.Helper()
	conn, err := (&host{openPort: func(string, *serial.Mode) (serial.Port, error) { return f, nil }}).Open(port)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestCloseDoesNotWaitForUnsentOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := openFake(t, newFakePort())
		go conn.Write(make([]byte, 3000)) // its last part fits after two flushes
		synctest.Wait()
		start := time.Now()
		if err := conn.Close(); err != nil {
			t.Errorf("Close = %v", err)
		}
		if took := time.Since(start); took > 100*time.Millisecond {
			t.Errorf("Close took %v", took)
		}
	})
}

// Read waits for data and then takes it from the handle, whose number can
// belong to another file by then if the port is closed in between.
func TestCloseLetsReadFinishFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakePort()
		conn := openFake(t, f)
		read := make(chan error, 1)
		go func() {
			n, err := conn.Read(make([]byte, 10))
			if n != 0 {
				t.Errorf("Read returned %d bytes out of nowhere", n)
			}
			read <- err
		}()
		time.Sleep(time.Hour) // no data for a long time is not an error
		synctest.Wait()
		start := time.Now()
		if err := conn.Close(); err != nil {
			t.Errorf("Close = %v", err)
		}
		if took := time.Since(start); took > 200*time.Millisecond {
			t.Errorf("Close took %v", took)
		}
		if err := <-read; err != usb.ErrGone {
			t.Errorf("Read = %v, want ErrGone", err)
		}
		if f.misuse != "" {
			t.Error(f.misuse)
		}
	})
}

func TestClosingTwiceTouchesThePortOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakePort()
		f.closeErr = errors.New("a reason")
		conn := openFake(t, f)
		results := make(chan error, 3)
		for range 2 {
			go func() { results <- conn.Close() }()
		}
		synctest.Wait()
		time.Sleep(time.Second)
		results <- conn.Close()
		for range 3 {
			if err := <-results; !errors.Is(err, f.closeErr) || !strings.HasPrefix(err.Error(), "machost: ") {
				t.Errorf("Close = %v, want a machost error about %q every time", err, f.closeErr)
			}
		}
		if f.closes != 1 || f.misuse != "" {
			t.Errorf("the port was closed %d times, want 1. Misuse: %s", f.closes, f.misuse)
		}
	})
}

func TestCloseNeverHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakePort()
		f.closeTakes = time.Hour
		conn := openFake(t, f)
		start := time.Now()
		err := conn.Close()
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("Close took %v", took)
		}
		if err == nil || !strings.HasPrefix(err.Error(), "machost: ") {
			t.Errorf("Close = %v, want an error that says the port is not closed yet", err)
		}
		time.Sleep(time.Hour)
		if err := conn.Close(); err != nil {
			t.Errorf("Close = %v once the port is closed", err)
		}
	})
}

func TestSetDTRPassesTheSignalOn(t *testing.T) {
	f := newFakePort()
	conn := openFake(t, f)
	for _, ready := range []bool{false, true} {
		if err := conn.SetDTR(ready); err != nil {
			t.Error(err)
		}
	}
	if !slices.Equal(f.dtr, []bool{false, true}) {
		t.Errorf("the port got the signals %v, want false, true", f.dtr)
	}
}

func TestPortErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		gone bool
	}{
		{"device not configured", syscall.ENXIO, true}, // a USB device that was unplugged
		{"input/output error", syscall.EIO, true},
		{"another error", syscall.ENOMEM, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFakePort()
			f.err = test.err
			conn := openFake(t, f)
			_, readErr := conn.Read(make([]byte, 1))
			_, writeErr := conn.Write([]byte("x"))
			for action, err := range map[string]error{"Read": readErr, "Write": writeErr, "SetDTR": conn.SetDTR(false)} {
				switch {
				case test.gone && err != usb.ErrGone:
					t.Errorf("%s = %v, want ErrGone", action, err)
				case !test.gone && (!errors.Is(err, test.err) || !strings.HasPrefix(err.Error(), "machost: ")):
					t.Errorf("%s = %v, want a machost error about %q", action, err, test.err)
				}
			}
		})
	}
}

func TestCloseLetsSetDTRFinishFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakePort()
		f.dtrTakes = 50 * time.Millisecond
		conn := openFake(t, f)
		set := make(chan error, 1)
		go func() { set <- conn.SetDTR(true) }()
		synctest.Wait()
		if err := conn.Close(); err != nil {
			t.Errorf("Close = %v", err)
		}
		if err := <-set; err != nil {
			t.Errorf("SetDTR = %v, want nil because the signal was set", err)
		}
		if f.misuse != "" {
			t.Error(f.misuse)
		}
	})
}

// Without the time limit Read could never be ended safely.
func TestOpenNeedsTheReadTimeout(t *testing.T) {
	f := newFakePort()
	f.timeoutErr = errors.New("no time limits")
	conn, err := (&host{openPort: func(string, *serial.Mode) (serial.Port, error) { return f, nil }}).Open(port)
	if conn != nil || !errors.Is(err, f.timeoutErr) || !strings.HasPrefix(err.Error(), "machost: ") {
		t.Errorf("Open = %v, %v, want only a machost error about %q", conn, err, f.timeoutErr)
	}
	if f.closes != 1 {
		t.Errorf("the port was closed %d times, want 1", f.closes)
	}
}

func TestCloseWhileEverythingIsInUse(t *testing.T) {
	for range 5 {
		flipper, conn := openTerminal(t)
		var calls sync.WaitGroup
		for range 2 {
			calls.Go(func() {
				for err := error(nil); err == nil; {
					_, err = conn.Write(make([]byte, 3000))
				}
			})
			calls.Go(func() {
				for err := error(nil); err != usb.ErrGone; { // a pseudo-terminal has no such signal
					err = conn.SetDTR(true)
				}
			})
		}
		calls.Go(func() {
			if _, err := conn.Read(make([]byte, 10)); err != usb.ErrGone {
				t.Errorf("Read = %v, want ErrGone", err)
			}
		})
		if _, err := io.ReadFull(flipper, make([]byte, 5000)); err != nil { // all are at work
			t.Fatal(err)
		}
		if err := conn.Close(); err != nil {
			t.Errorf("Close = %v", err)
		}
		file, err := os.CreateTemp(t.TempDir(), "") // gets the number of the closed handle
		if err != nil {
			t.Fatal(err)
		}
		calls.Wait()
		if info, err := file.Stat(); err != nil || info.Size() != 0 {
			t.Errorf("%d bytes were written to an unrelated file, %v", info.Size(), err)
		}
		file.Close()
	}
}
