package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// mac counts the attempts to open the port, and one of its checks can fail.
type mac struct {
	usb.Host
	opened  int
	failing string // the name of the check that fails
	fail    func(context.Context) error
	wrap    func(usb.Conn) usb.Conn // if set, gets between the program and the port
}

func (m *mac) QFlipperRunning(ctx context.Context) (bool, error) {
	if m.failing == "QFlipperRunning" {
		return false, m.fail(ctx)
	}
	return m.Host.QFlipperRunning(ctx)
}

func (m *mac) Find(ctx context.Context) ([]usb.Port, error) {
	if m.failing == "Find" {
		return nil, m.fail(ctx)
	}
	return m.Host.Find(ctx)
}

func (m *mac) Holders(ctx context.Context, p usb.Port) ([]usb.Holder, error) {
	if m.failing == "Holders" {
		return nil, m.fail(ctx)
	}
	return m.Host.Holders(ctx, p)
}

func (m *mac) Open(p usb.Port) (usb.Conn, error) {
	m.opened++
	c, err := m.Host.Open(p)
	if m.wrap != nil {
		c = m.wrap(c)
	}
	return c, err
}

// watched calls a function before everything that goes to the Flipper.
type watched struct {
	usb.Conn
	onCall func(call string)
}

func (w watched) Write(p []byte) (int, error) {
	w.onCall(string(p))
	return w.Conn.Write(p)
}

func (w watched) Close() error {
	w.onCall("close")
	return w.Conn.Close()
}

func (w watched) SetDTR(ready bool) error {
	w.onCall(fmt.Sprintf("DTR %v", ready))
	return w.Conn.SetDTR(ready)
}

// blind is a connection on which the Flipper agrees to send pictures from the
// chosen session on, but does not send any.
type blind struct {
	usb.Conn
	from     int // the session, counted from 1
	sessions int
}

func (b *blind) Write(p []byte) (int, error) {
	if string(p) == "start_rpc_session\r" {
		b.sessions++
	}
	var message flipperpb.Main
	if err := protodelim.UnmarshalFrom(bytes.NewReader(p), &message); err != nil || message.GetGuiStartScreenStreamRequest() == nil || b.sessions < b.from {
		return b.Conn.Write(p)
	}
	var ping bytes.Buffer // the Flipper answers this with OK as well
	if _, err := protodelim.MarshalTo(&ping, &flipperpb.Main{
		CommandId: message.GetCommandId(),
		Content:   &flipperpb.Main_SystemPingRequest{SystemPingRequest: &flipperpb.PingRequest{}},
	}); err != nil {
		return 0, err
	}
	_, err := b.Conn.Write(ping.Bytes())
	return len(p), err
}

// streaming is a connection on which the pictures already run when the program asks
// for them, so the Flipper refuses.
type streaming struct{ usb.Conn }

func (s streaming) Write(p []byte) (int, error) {
	if _, asks := content(string(p)).(*flipperpb.Main_GuiStartScreenStreamRequest); asks {
		var first bytes.Buffer
		if _, err := protodelim.MarshalTo(&first, &flipperpb.Main{
			CommandId: 1 << 30, // the program does not know this one
			Content:   &flipperpb.Main_GuiStartScreenStreamRequest{GuiStartScreenStreamRequest: &flipperpb.StartScreenStreamRequest{}},
		}); err != nil {
			return 0, err
		}
		if _, err := s.Conn.Write(first.Bytes()); err != nil {
			return 0, err
		}
	}
	return s.Conn.Write(p)
}

// content returns what a message asks the Flipper for, or nil if it is no message.
func content(call string) any {
	var message flipperpb.Main
	if err := protodelim.UnmarshalFrom(strings.NewReader(call), &message); err != nil {
		return nil
	}
	return message.GetContent()
}

// start runs the program and returns its exit code and what it prints.
func start(host usb.Host, args ...string) (code int, printed string) {
	var out strings.Builder
	code = run(context.Background(), host, args, &out)
	return code, out.String()
}

// startMain runs main like start runs the program.
func startMain(t *testing.T, host usb.Host, args ...string) (code int, printed string) {
	t.Helper()
	oldMac, oldExit, oldArgs, oldOut := thisMac, exit, os.Args, os.Stdout
	defer func() { thisMac, exit, os.Args, os.Stdout = oldMac, oldExit, oldArgs, oldOut }()
	file, err := os.Create(filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}
	thisMac, exit, os.Args, os.Stdout = host, func(c int) { code = c }, append([]string{"probe"}, args...), file
	code = -1
	main()
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(output)
}

func TestMainPassesOnArgumentsOutputAndExitCode(t *testing.T) {
	f := fakeflipper.New()
	f.SetQFlipper(true)
	for _, test := range []struct {
		args     []string
		wantCode int
		want     string
	}{
		{nil, 1, "probe: qFlipper is open, quit it and try again\n"},
		{[]string{"-wrong"}, 2, "-menu"},
	} {
		code, printed := startMain(t, f.Host(), test.args...)
		if code != test.wantCode || !strings.Contains(printed, test.want) {
			t.Errorf("%v: exit code %d, want %d. Printed %q, want %q", test.args, code, test.wantCode, printed, test.want)
		}
	}
}

// Without this, Ctrl-C would end the program before it can close the menu.
func TestCtrlCLetsTheProgramFinish(t *testing.T) {
	pressCtrlC := func(ctx context.Context) error {
		if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	code, printed := startMain(t, &mac{failing: "QFlipperRunning", fail: pressCtrlC})
	if want := "context canceled\n"; code != 1 || printed != want {
		t.Errorf("exit code %d, printed %q, want only %q", code, printed, want)
	}
}

func TestRefusesArgumentsItDoesNotKnow(t *testing.T) {
	for _, arg := range []string{"-wrong", "menu"} { // the second one lacks its dash
		synctest.Test(t, func(t *testing.T) {
			m := &mac{Host: fakeflipper.New().Host()}
			code, printed := start(m, arg)
			if code != 2 || m.opened != 0 || !strings.Contains(printed, "\n  -menu\n") {
				t.Errorf("probe %s: exit code %d, port opened %d times, want code 2 and only an explanation of -menu. Printed\n%s", arg, code, m.opened, printed)
			}
		})
	}
}

func TestStaysOffThePortWhileQFlipperRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.SetQFlipper(true)
		m := &mac{Host: f.Host()}
		code, printed := start(m)
		if want := "probe: qFlipper is open, quit it and try again\n"; code != 1 || printed != want || m.opened != 0 {
			t.Errorf("exit code %d, port opened %d times, printed %q, want only %q", code, m.opened, printed, want)
		}
	})
}

func TestStaysOffThePortWhileAnotherProgramHoldsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.SetHolders(usb.Holder{PID: 4242, Name: "screen"}, usb.Holder{PID: 4343, Name: "a\x1bb"})
		m := &mac{Host: f.Host()}
		code, printed := start(m)
		want := "probe: the port is in use by \"screen\" (process 4242), \"a\\x1bb\" (process 4343)\n"
		if code != 1 || printed != want || m.opened != 0 {
			t.Errorf("exit code %d, port opened %d times, printed %q, want only %q", code, m.opened, printed, want)
		}
	})
}

func TestStaysOffThePortWhileOneOtherProgramHoldsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.SetHolders(usb.Holder{PID: 4242, Name: "screen"})
		m := &mac{Host: f.Host()}
		code, printed := start(m)
		if want := "probe: the port is in use by \"screen\" (process 4242)\n"; code != 1 || printed != want || m.opened != 0 {
			t.Errorf("exit code %d, port opened %d times, printed %q, want only %q", code, m.opened, printed, want)
		}
	})
}

func TestSaysWhenNoFlipperIsThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.Unplug()
		code, printed := start(f.Host())
		if want := "probe: no Flipper found, plug it in and unlock it\n"; code != 1 || printed != want {
			t.Errorf("exit code %d, printed %q, want only %q", code, printed, want)
		}
	})
}

func TestStaysOffThePortWhenACheckFails(t *testing.T) {
	for _, check := range []string{"QFlipperRunning", "Find", "Holders"} {
		synctest.Test(t, func(t *testing.T) {
			m := &mac{Host: fakeflipper.New().Host(), failing: check}
			m.fail = func(context.Context) error { return errors.New("machost: " + check + " failed") }
			code, printed := start(m)
			if want := "machost: " + check + " failed\n"; code != 1 || printed != want || m.opened != 0 {
				t.Errorf("exit code %d, port opened %d times, printed %q, want only %q", code, m.opened, printed, want)
			}
		})
	}
}

func TestDoesNotWaitForeverForACheck(t *testing.T) {
	for _, check := range []string{"QFlipperRunning", "Find", "Holders"} {
		synctest.Test(t, func(t *testing.T) {
			began := time.Now()
			m := &mac{Host: fakeflipper.New().Host(), failing: check}
			m.fail = func(ctx context.Context) error {
				select {
				case <-ctx.Done():
					return errors.New("machost: " + check + " was too slow")
				case <-time.After(time.Hour):
					return nil
				}
			}
			code, printed := start(m)
			took := time.Since(began)
			if want := "machost: " + check + " was too slow\n"; code != 1 || printed != want || m.opened != 0 || took != 10*time.Second {
				t.Errorf("after %v: exit code %d, port opened %d times, printed %q, want only %q after 10s", took, code, m.opened, printed, want)
			}
		})
	}
}

func TestInterruptEndsEveryWaitAtOnce(t *testing.T) {
	hang := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	mute := func(c usb.Conn) usb.Conn { return &blind{Conn: c, from: 1} }
	for name, c := range map[string]struct {
		after time.Duration
		mac   mac
	}{
		"a check hangs":            {time.Second, mac{failing: "QFlipperRunning", fail: hang}},
		"the console starts":       {100 * time.Millisecond, mac{}},
		"no picture comes":         {time.Second, mac{wrap: mute}},
		"the pictures are counted": {time.Second, mac{}},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, interrupt := context.WithCancel(t.Context())
			time.AfterFunc(c.after, interrupt)
			c.mac.Host = fakeflipper.New().Host()
			began := time.Now()
			var out strings.Builder
			code := run(ctx, &c.mac, nil, &out)
			if took := time.Since(began); code != 1 || took != c.after || !strings.HasSuffix(out.String(), "context canceled\n") {
				t.Errorf("%s: after %v: exit code %d, printed\n%s", name, took, code, out.String())
			}
		})
	}
}

// This is everything the program prints. Nothing else may ever appear, because
// device_info also shows hardware IDs and the Bluetooth address.
func TestPrintsWhatItFinds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		began := time.Now()
		code, printed := start(f.Host())
		want := `Flipper "Testname", firmware "1.5.1"
Battery: 80%, "discharging"
SD card: 12.0 GB free of 16.0 GB
Apps: 11
  "/ext/apps/Sub-GHz/subghz.fap"
  "/ext/apps/RFID/lfrfid.fap"
  "/ext/apps/NFC/nfc.fap"
  "/ext/apps/Infrared/infrared.fap"
  "/ext/apps/GPIO/gpio.fap"
  "/ext/apps/iButton/ibutton.fap"
  "/ext/apps/USB/bad_usb.fap"
  "/ext/apps/USB/u2f.fap"
  "/ext/apps/USB/hid_usb.fap"
  "/ext/apps/Bluetooth/hid_ble.fap"
  "/ext/apps/Games/snake_game.fap"
Pictures: 1 in 3 seconds
Switched between console and session 20 times
  slowest way to the console: 200ms
  slowest way to the session: 0s
`
		if code != 0 || printed != want {
			t.Errorf("exit code %d, printed\n%swant\n%s", code, printed, want)
		}
		if f.PortOpen() {
			t.Error("the port is still open at the end")
		}
		if events := f.KeyEvents(); len(events) != 0 {
			t.Errorf("the program sent %d key events without -menu", len(events))
		}
		// Three seconds of pictures, and 21 consoles that take 200 ms each.
		if took := time.Since(began); took != 7200*time.Millisecond {
			t.Errorf("the program took %v, want 7.2s", took)
		}
	})
}

// While the program only waits, it makes no call that could fail.
func TestStopsWaitingWhenTheCableIsPulled(t *testing.T) {
	for _, moment := range []time.Duration{
		100 * time.Millisecond,  // it waits for the console
		1700 * time.Millisecond, // it counts pictures
	} {
		synctest.Test(t, func(t *testing.T) {
			f := fakeflipper.New()
			time.AfterFunc(moment, f.Unplug)
			began := time.Now()
			code, printed := start(f.Host())
			if took := time.Since(began); took != moment || code != 1 || !strings.HasSuffix(printed, "usb: port is gone\n") {
				t.Errorf("cable pulled after %v: exit code %d after %v, printed\n%s", moment, code, took, printed)
			}
		})
	}
}

func TestStopsAtOnceWhenTheCableIsPulled(t *testing.T) {
	var complete string
	synctest.Test(t, func(t *testing.T) { _, complete = start(fakeflipper.New().Host()) })
	// After two switches the calls repeat, so a few of the many are enough.
	for calls, pulled := 0, true; pulled && !t.Failed(); calls += 1 + calls/150*17 {
		synctest.Test(t, func(t *testing.T) {
			f := fakeflipper.New()
			f.UnplugAfter(calls)
			code, printed := start(f.Host())
			ports, err := f.Host().Find(t.Context())
			pulled = err == nil && len(ports) == 0
			before, gone := strings.CutSuffix(printed, "usb: port is gone\n")
			switch {
			case code == 1 && gone && strings.HasPrefix(complete, before):
			case code == 0 && printed == complete: // the cable was no longer needed
			default:
				t.Errorf("after %d calls on the port: exit code %d, printed\n%s", calls, code, printed)
			}
			if f.PortOpen() {
				t.Errorf("after %d calls on the port: it is still open at the end", calls)
			}
		})
	}
}

func TestListsOnlyAppFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.SetApps([]fakeflipper.App{
			{Path: "/ext/apps/loose.fap"},            // a file where the folders are
			{Path: "/ext/apps/NFC/._nfc.fap"},        // a Mac leaves such files next to the ones it copies
			{Path: "/ext/apps/NFC/folder.fap/x.txt"}, // a folder with the name of an app
			{Path: "/ext/apps/NFC/nfc.fap"},
			{Path: "/ext/apps/NFC/nfc.txt"},
		})
		code, printed := start(f.Host())
		if want := "Apps: 1\n  \"/ext/apps/NFC/nfc.fap\"\n"; code != 0 || !strings.Contains(printed, want) {
			t.Errorf("exit code %d, printed\n%swant only this app:\n%s", code, printed, want)
		}
	})
}

func TestCountsThePicturesOfThreeSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		// The console needs 200 ms, so the three seconds end after 3200 ms. The
		// first picture comes at once, and the last change is too late.
		time.AfterFunc(300*time.Millisecond, func() { f.OpenApp("NFC") })
		time.AfterFunc(3190*time.Millisecond, f.ExitApp)
		time.AfterFunc(3210*time.Millisecond, func() { f.OpenApp("NFC") })
		code, printed := start(f.Host())
		if want := "\nPictures: 3 in 3 seconds\n"; code != 0 || !strings.Contains(printed, want) {
			t.Errorf("exit code %d, want %q in\n%s", code, want, printed)
		}
	})
}

func TestFindsTheSlowestSwitch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		count := make(map[string]int)
		onCall := func(call string) {
			count[call]++
			switch {
			case call == "DTR false" && count[call] == 1, call == "start_rpc_session\r" && count[call] == 1:
				time.Sleep(time.Second) // the first connection is not a switch
			case call == "DTR false" && count[call] == 8:
				time.Sleep(30 * time.Millisecond)
			case call == "start_rpc_session\r" && count[call] == 6:
				time.Sleep(40 * time.Millisecond)
			}
			if _, ok := content(call).(*flipperpb.Main_GuiStartScreenStreamRequest); ok && count["start_rpc_session\r"] == 6 {
				time.Sleep(25 * time.Millisecond)
			}
		}
		code, printed := start(&mac{
			Host: fakeflipper.New().Host(),
			wrap: func(c usb.Conn) usb.Conn { return watched{c, onCall} },
		})
		want := "\n  slowest way to the console: 230ms\n  slowest way to the session: 65ms\n"
		if code != 0 || !strings.Contains(printed, want) {
			t.Errorf("exit code %d, want %q in\n%s", code, want, printed)
		}
	})
}

func TestStopsThePicturesBeforeItLeavesASession(t *testing.T) {
	for app, wantCode := range map[string]int{"": 0, "NFC": 1} { // with an open app, -menu fails
		synctest.Test(t, func(t *testing.T) {
			f := fakeflipper.New()
			if app != "" {
				f.OpenApp(app)
			}
			onCall := func(call string) {
				if (call == "DTR false" || call == "close") && f.Streaming() {
					t.Errorf("open app %q: the program ended a session while the Flipper was sending pictures", app)
				}
			}
			code, printed := start(&mac{
				Host: f.Host(),
				wrap: func(c usb.Conn) usb.Conn { return watched{c, onCall} },
			}, "-menu")
			if code != wantCode {
				t.Errorf("open app %q: exit code %d, want %d. Printed\n%s", app, code, wantCode, printed)
			}
		})
	}
}

func TestSaysWhyThePicturesDoNotStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		code, printed := start(&mac{
			Host: fakeflipper.New().Host(),
			wrap: func(c usb.Conn) usb.Conn { return streaming{c} },
		})
		if code != 1 || !strings.HasSuffix(printed, "the Flipper answered ERROR_VIRTUAL_DISPLAY_ALREADY_STARTED\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
	})
}

// Outdated pictures would make the buttons look slower than they are.
// stuck is a connection that the Mac cannot close in time.
type stuck struct{ usb.Conn }

func (s stuck) Close() error { return errors.Join(s.Conn.Close(), errors.New("still closing")) }

// Otherwise the next start would say that an unknown program uses the port.
func TestSaysWhenThePortCouldNotBeClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		code, printed := start(&mac{
			Host: fakeflipper.New().Host(),
			wrap: func(c usb.Conn) usb.Conn { return stuck{c} },
		})
		if code != 1 || !strings.HasSuffix(printed, "\nusb: close port: still closing\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
	})
}

// With the setting for left-handed people every picture arrives upside down.
func TestPicturesOfALeftHandedFlipperAreTurned(t *testing.T) {
	menu, err := os.ReadFile("../../testdata/flipper-1.5.1/frame_menu.bin")
	if err != nil {
		t.Fatal(err)
	}
	turned := session.Frame{Orientation: flipperpb.ScreenOrientation_HORIZONTAL_FLIP}
	for y := range 64 {
		for x := range 128 {
			if menu[y/8*128+x]>>(y%8)&1 == 1 {
				turned.Pixels[(63-y)/8*128+127-x] |= 1 << ((63 - y) % 8)
			}
		}
	}
	f := &flipper{newest: make(chan []byte, 1)}
	f.show(turned)
	if got := <-f.newest; !bytes.Equal(got, menu) {
		t.Errorf("got picture %.40q, want the recorded menu", got)
	}
}

func TestOnlyTheNewestPictureWaits(t *testing.T) {
	f := &flipper{newest: make(chan []byte, 1)}
	f.show(session.Frame{Pixels: [1024]byte{1}})
	f.show(session.Frame{Pixels: [1024]byte{2}})
	if picture := <-f.newest; picture[0] != 2 {
		t.Errorf("picture %d waits, want the second one", picture[0])
	}
}

func TestSaysWhenNoPictureComes(t *testing.T) {
	for session, want := range map[int]time.Duration{
		1: 2200 * time.Millisecond, // the first console, then two seconds without a picture
		2: 5400 * time.Millisecond, // the same after three seconds of pictures and another console
	} {
		synctest.Test(t, func(t *testing.T) {
			f := fakeflipper.New()
			time.AfterFunc(time.Second, func() { f.OpenApp("NFC") }) // a picture that nobody waits for
			began := time.Now()
			code, printed := start(&mac{
				Host: f.Host(),
				wrap: func(c usb.Conn) usb.Conn { return &blind{Conn: c, from: session} },
			})
			took := time.Since(began)
			if code != 1 || took != want || !strings.HasSuffix(printed, "\nprobe: the Flipper sent no picture\n") {
				t.Errorf("no picture in session %d: exit code %d after %v, want 1 after %v. Printed\n%s", session, code, took, want, printed)
			}
		})
	}
}
