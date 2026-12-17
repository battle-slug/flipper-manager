package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

const (
	up   = flipperpb.InputKey_UP
	down = flipperpb.InputKey_DOWN
	ok   = flipperpb.InputKey_OK
	back = flipperpb.InputKey_BACK
)

// clicks returns the keys that were pressed and let go, in order.
func clicks(f *fakeflipper.Flipper) (keys []flipperpb.InputKey) {
	for _, e := range f.KeyEvents() {
		if e.Type == flipperpb.InputType_SHORT {
			keys = append(keys, e.Key)
		}
	}
	return keys
}

func TestMenuIsOpenedMeasuredAndClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		backs := 0
		onCall := func(call string) {
			if key, kind := input(call); key == back && kind == flipperpb.InputType_PRESS {
				if backs++; backs == 4 {
					time.Sleep(time.Second) // a slow port must not cost the last click
				}
			}
		}
		code, printed := start(&mac{
			Host: f.Host(),
			wrap: func(c usb.Conn) usb.Conn { return watched{c, onCall} },
		}, "-menu")
		want := `
Pressed 60 buttons in the main menu. Time until the picture followed:
  median: 0s
  95th percentile: 0s
  slowest: 0s
`
		if code != 0 || !strings.HasSuffix(printed, want) {
			t.Errorf("exit code %d, want this at the end:\n%sin\n%s", code, want, printed)
		}
		wantClicks := slices.Concat([]flipperpb.InputKey{back, back, back, ok}, slices.Repeat([]flipperpb.InputKey{down, up}, 30), []flipperpb.InputKey{back})
		if got := clicks(f); !slices.Equal(got, wantClicks) {
			t.Errorf("the program clicked %v, want %v", got, wantClicks)
		}
	})
}

// An open menu does not count as an open app, but OK would start one there.
func TestMenuThatWasLeftOpenStartsNoApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		openMenu(t, f)
		before := len(f.KeyEvents())
		code, printed := start(f.Host(), "-menu")
		if code != 0 {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
		if app := f.OpenAppName(); app != "" {
			t.Errorf("the program started %s", app)
		}

		// While the Flipper still closes something, a click goes there too. So
		// there has to be a pause after every click on Back.
		var first []string
		events := f.KeyEvents()[before:]
		for _, e := range events[:min(len(events), 18)] { // six releases and four clicks
			if e.Type == flipperpb.InputType_PRESS {
				first = append(first, fmt.Sprintf("%v %v", e.At.Sub(events[0].At), e.Key))
			}
		}
		if want := []string{"0s BACK", "200ms BACK", "400ms BACK", "600ms OK"}; !slices.Equal(first, want) {
			t.Errorf("the first clicks were %v, want %v", first, want)
		}
	})
}

// lazy is a connection on which everything arrives a little later, as it does on
// the real port. Closing it loses what is still on its way.
type lazy struct {
	usb.Conn
	mu      sync.Mutex
	waiting []byte
}

func (l *lazy) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waiting = append(l.waiting, p...)
	time.AfterFunc(10*time.Millisecond, l.deliver)
	return len(p), nil
}

func (l *lazy) deliver() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for len(l.waiting) > 0 {
		n, err := l.Conn.Write(l.waiting)
		if err != nil {
			return
		}
		l.waiting = l.waiting[n:]
	}
}

func (l *lazy) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waiting = nil
	return l.Conn.Close()
}

// In a menu that stays open, the next OK on the Flipper would start an app.
func TestInterruptedMenuIsClosedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		ctx, interrupt := context.WithCancel(t.Context())
		wrap := beforeClick(5, down, interrupt)
		var out strings.Builder
		code := run(ctx, &mac{
			Host: f.Host(),
			wrap: func(c usb.Conn) usb.Conn { return wrap(&lazy{Conn: c}) },
		}, []string{"-menu"}, &out)
		if code != 1 || !strings.HasSuffix(out.String(), "\ncontext canceled\n") {
			t.Errorf("exit code %d, printed\n%s", code, out.String())
		}
		want := slices.Concat([]flipperpb.InputKey{back, back, back, ok}, slices.Repeat([]flipperpb.InputKey{down, up}, 4), []flipperpb.InputKey{down, back})
		if got := clicks(f); !slices.Equal(got, want) {
			t.Errorf("the program clicked %v, want %v", got, want)
		}
	})
}

// On the home screen, Down and Up open something else. So the program must not
// press them before it has seen the menu.
func TestMenuThatDoesNotOpenIsNotMeasured(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		began := time.Now()
		code, printed := start(&mac{Host: f.Host(), wrap: beforeClick(1, ok, func() { f.SetKeypadLock(true) })}, "-menu")
		if code != 1 || !strings.HasSuffix(printed, "\nprobe: the main menu did not open\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
		// 7.2 s for everything else, three pauses and two seconds of waiting.
		if took := time.Since(began); took != 9800*time.Millisecond {
			t.Errorf("the program took %v, want 9.8s", took)
		}
		if got, want := clicks(f), []flipperpb.InputKey{back, back, back, ok, back}; !slices.Equal(got, want) {
			t.Errorf("the program clicked %v, want %v", got, want)
		}
	})
}

func TestAnotherPictureDoesNotPassForTheMenu(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		code, printed := start(&mac{Host: f.Host(), wrap: beforeClick(1, ok, func() { f.OpenApp("Passport") })}, "-menu")
		if code != 1 || !strings.HasSuffix(printed, "\nprobe: the main menu did not open\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
		if got, want := clicks(f), []flipperpb.InputKey{back, back, back, ok, back}; !slices.Equal(got, want) {
			t.Errorf("the program clicked %v, want %v", got, want)
		}
	})
}

// Down opens something else on the home screen, so nothing but the menu may pass
// for the menu.
func TestMenuIsRecognizedByTheBoxAroundTheEntry(t *testing.T) {
	recorded := func(name string) []byte {
		picture, err := os.ReadFile("../../testdata/flipper-1.5.1/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return picture
	}
	for name, want := range map[string]bool{"frame_menu.bin": true, "frame_menu_moved.bin": true, "frame_desktop.bin": false} {
		if got := isMenu(recorded(name)); got != want {
			t.Errorf("isMenu(%s) = %v, want %v", name, got, want)
		}
	}
	for _, pixel := range []struct {
		column, row int
		want        bool // still a menu without this pixel
	}{
		{24, 21, false}, {119, 21, false}, {24, 41, false}, {119, 41, false}, {24, 42, false}, {119, 42, false},
		{23, 21, true}, {120, 21, true}, {23, 41, true}, {120, 41, true}, {23, 42, true}, {120, 42, true},
	} {
		picture := recorded("frame_menu.bin")
		at, bit := pixel.row/8*128+pixel.column, byte(1)<<(pixel.row%8)
		if picture[at]&bit == 0 {
			t.Fatalf("the pixel in column %d, row %d is light in the recording", pixel.column, pixel.row)
		}
		picture[at] &^= bit
		if got := isMenu(picture); got != pixel.want {
			t.Errorf("without the pixel in column %d, row %d: isMenu = %v, want %v", pixel.column, pixel.row, got, pixel.want)
		}
	}
}

// To the left are the icons, which move by themselves, to the right the scroll bar.
func TestOnlyTheLabelsOfTheMenuCount(t *testing.T) {
	blank := make([]byte, 1024)
	for column, want := range map[int]bool{0: false, 23: false, 24: true, 119: true, 120: false, 127: false} {
		for row := range 8 {
			changed := make([]byte, 1024)
			changed[row*128+column] = 0x10
			if got := !bytes.Equal(labels(changed), labels(blank)); got != want {
				t.Errorf("a change in column %d, row %d counts: %v, want %v", column, row, got, want)
			}
		}
	}
}

// The icon moves before the click arrives, and that must not count.
func TestMenuStatistics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		count := 0
		onCall := func(call string) {
			if key, kind := input(call); kind == flipperpb.InputType_SHORT && (key == up || key == down) {
				// Every number from 1 to 60 comes once, and not in order.
				time.Sleep(time.Duration(count*7%60+1) * time.Millisecond)
				count++
			}
		}
		code, printed := start(&mac{
			Host: fakeflipper.New().Host(),
			wrap: func(c usb.Conn) usb.Conn { return watched{c, onCall} },
		}, "-menu")
		want := "\n  median: 30ms\n  95th percentile: 57ms\n  slowest: 60ms\n"
		if code != 0 || !strings.HasSuffix(printed, want) {
			t.Errorf("exit code %d, want %q at the end of\n%s", code, want, printed)
		}
	})
}

func TestMenuThatStopsFollowingEndsTheMeasurement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		began := time.Now()
		code, printed := start(&mac{Host: f.Host(), wrap: beforeClick(2, up, func() { f.SetKeypadLock(true) })}, "-menu")
		if code != 1 || !strings.HasSuffix(printed, "\nprobe: the main menu did not follow a button\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
		if took := time.Since(began); took != 9800*time.Millisecond {
			t.Errorf("the program took %v, want 9.8s", took)
		}
		if got, want := clicks(f), []flipperpb.InputKey{back, back, back, ok, down, up, down, up, back}; !slices.Equal(got, want) {
			t.Errorf("the program clicked %v, want %v", got, want)
		}
	})
}

func TestMenuStopsAtOnceWhenTheCableIsPulled(t *testing.T) {
	for _, from := range []struct {
		count int
		key   flipperpb.InputKey
	}{
		{1, back}, // the first click of all, so this covers the opening of the menu
		{30, up},  // the last click in the menu, so this covers the end
	} {
		for calls := 0; calls < 60; calls += 3 { // a picture alone takes 17 calls
			synctest.Test(t, func(t *testing.T) {
				f := fakeflipper.New()
				began := time.Now()
				code, printed := start(&mac{
					Host: f.Host(),
					wrap: beforeClick(from.count, from.key, func() { f.UnplugAfter(calls) }),
				}, "-menu")
				took := time.Since(began)
				gone := code == 1 && strings.HasSuffix(printed, "\nusb: port is gone\n")
				complete := code == 0 && strings.HasSuffix(printed, "\n  slowest: 0s\n") // the cable was no longer needed
				if !gone && !complete || took > 7800*time.Millisecond {
					t.Errorf("cable pulled %d calls after click %d on %v: exit code %d after %v, printed\n%s", calls, from.count, from.key, code, took, printed)
				}
				if f.PortOpen() {
					t.Error("the port is still open at the end")
				}
			})
		}
	}
}

// The pauses between the first clicks end early too.
func TestMenuStopsWaitingWhenTheCableIsPulled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		const moment = 7500 * time.Millisecond // 7.2 s for everything else, and 0.3 s into the pauses
		time.AfterFunc(moment, f.Unplug)
		began := time.Now()
		code, printed := start(f.Host(), "-menu")
		if took := time.Since(began); took != moment || code != 1 || !strings.HasSuffix(printed, "\nusb: port is gone\n") {
			t.Errorf("exit code %d after %v, printed\n%s", code, took, printed)
		}
	})
}

// beforeClick calls do before the count-th click of a key reaches the Flipper.
func beforeClick(count int, key flipperpb.InputKey, do func()) func(usb.Conn) usb.Conn {
	onCall := func(call string) {
		if got, kind := input(call); got != key || kind != flipperpb.InputType_SHORT {
			return
		}
		if count--; count == 0 {
			do()
		}
	}
	return func(c usb.Conn) usb.Conn { return watched{c, onCall} }
}

// input returns what a key event says, or -1 twice for anything else.
func input(call string) (flipperpb.InputKey, flipperpb.InputType) {
	event, isInput := content(call).(*flipperpb.Main_GuiSendInputEventRequest)
	if !isInput {
		return -1, -1
	}
	return event.GuiSendInputEventRequest.GetKey(), event.GuiSendInputEventRequest.GetType()
}

// openMenu clicks OK on the home screen, in a connection of its own.
func openMenu(t *testing.T, f *fakeflipper.Flipper) {
	t.Helper()
	ports, err := f.Host().Find(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := f.Host().Open(ports[0])
	if err != nil {
		t.Fatal(err)
	}
	link := &flipper{stream: usb.NewStream(conn)}
	defer link.stream.Close()
	if link.console, err = console.Open(t.Context(), link.stream); err != nil {
		t.Fatal(err)
	}
	if err := link.enter(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer link.session.Stop()
	for _, event := range []flipperpb.InputType{flipperpb.InputType_PRESS, flipperpb.InputType_SHORT, flipperpb.InputType_RELEASE} {
		if err := link.session.SendKey(ok, event); err != nil {
			t.Fatal(err)
		}
	}
	synctest.Wait()
}

func TestMenuIsNotMeasuredWhileAnAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.OpenApp("NFC")
		code, printed := start(f.Host(), "-menu")
		if code != 1 || !strings.HasSuffix(printed, "\nprobe: an app is open, close it to measure the buttons\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
		if events := f.KeyEvents(); len(events) != 0 {
			t.Errorf("the open app got %d key events", len(events))
		}
	})
}

// Without an answer nobody knows where the buttons would go.
func TestMenuGetsNoButtonsWithoutAnAnswer(t *testing.T) {
	for _, question := range []any{&flipperpb.Main_AppLockStatusRequest{}, &flipperpb.Main_DesktopIsLockedRequest{}} {
		synctest.Test(t, func(t *testing.T) {
			f := fakeflipper.New()
			onCall := func(call string) {
				if reflect.TypeOf(content(call)) == reflect.TypeOf(question) {
					f.SetSilent(true)
					time.AfterFunc(16*time.Second, func() { f.SetSilent(false) }) // the program waits 15 s at most
				}
			}
			code, printed := start(&mac{
				Host: f.Host(),
				wrap: func(c usb.Conn) usb.Conn { return watched{c, onCall} },
			}, "-menu")
			if code != 1 || !strings.HasSuffix(printed, "\nsession: the Flipper does not answer\n") {
				t.Errorf("no answer to %T: exit code %d, printed\n%s", question, code, printed)
			}
			if events := f.KeyEvents(); len(events) != 0 {
				t.Errorf("no answer to %T: the Flipper got %d key events", question, len(events))
			}
		})
	}
}

func TestMenuIsNotMeasuredWhileTheFlipperIsLocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		f.SetKeypadLock(true)
		code, printed := start(f.Host(), "-menu")
		if code != 1 || !strings.HasSuffix(printed, "\nprobe: the Flipper is locked, unlock it to measure the buttons\n") {
			t.Errorf("exit code %d, printed\n%s", code, printed)
		}
		if events := f.KeyEvents(); len(events) != 0 {
			t.Errorf("the locked Flipper got %d key events", len(events))
		}
	})
}
