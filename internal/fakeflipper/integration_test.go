package fakeflipper_test

// These tests connect the real stream, console, session and keys to the fake
// Flipper, the way the manager does.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// link is the Mac's side of a connection.
type link struct {
	stream   *usb.Stream
	console  *console.Console // usable after connect and leave
	session  *session.Session // usable after enter
	keys     *device.Keys
	pictures []string // what the Flipper has shown in this session
}

func connect(ctx context.Context, host usb.Host) (*link, error) {
	ports, err := host.Find(ctx)
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, usb.ErrGone
	}
	conn, err := host.Open(ports[0])
	if err != nil {
		return nil, err
	}
	l := &link{stream: usb.NewStream(conn), keys: device.NewKeys()}
	if l.console, err = console.Open(ctx, l.stream); err != nil {
		l.stream.Close()
		return nil, err
	}
	return l, nil
}

// enter goes from the console to a session with a live picture and keys.
func (l *link) enter(ctx context.Context) error {
	if err := l.console.StartSession(ctx); err != nil {
		return err
	}
	l.pictures = nil
	s, err := session.Start(ctx, l.stream, func(f session.Frame) { l.pictures = append(l.pictures, string(f.Pixels[:])) })
	if err != nil {
		return err
	}
	l.session = s
	l.keys.Start(s)
	return s.StartScreen(ctx)
}

// leave goes from the session back to the console.
func (l *link) leave(ctx context.Context) (err error) {
	l.keys.Pause()
	if err := l.session.StopScreen(ctx); err != nil {
		return err
	}
	l.session.Stop()
	l.console, err = console.Open(ctx, l.stream)
	return err
}

func (l *link) close() {
	l.keys.Pause()
	if l.session != nil {
		l.session.Stop()
	}
	l.stream.Close()
}

// rest lets time pass, unless the connection breaks first, and waits until
// everything has settled.
func (l *link) rest(d time.Duration) error {
	select {
	case <-time.After(d):
	case <-l.stream.Done():
	}
	synctest.Wait()
	return l.stream.Err()
}

// visit does something with a Flipper and closes the port again.
type visit func(t *testing.T, f *fakeflipper.Flipper) error

// run makes a visit after the cable was prepared, and returns how long the visit
// took and whether the cable was pulled. synctest fails the test if anything that
// the visit started is still there at the end.
func (v visit) run(t *testing.T, prepare func(*fakeflipper.Flipper)) (took time.Duration, pulled bool) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		prepare(f)
		start := time.Now()
		err := v(t, f)
		took = time.Since(start)
		ports, findErr := f.Host().Find(t.Context())
		pulled = len(ports) == 0
		if findErr != nil || err != nil && !(pulled && errors.Is(err, usb.ErrGone)) {
			t.Errorf("the visit failed: %v", errors.Join(err, findErr))
		}
		if f.PortOpen() {
			t.Error("the port is still open after the visit")
		}
	})
	return took, pulled
}

// everyMoment makes a visit undisturbed. Then it makes the visit again and
// again, with the cable pulled a little later each time. From that moment on,
// nothing may wait any more.
func everyMoment(t *testing.T, v visit) {
	t.Helper()
	whole, _ := v.run(t, func(*fakeflipper.Flipper) {})
	if t.Failed() {
		return
	}
	for calls, pulled := 0, true; pulled && !t.Failed(); calls++ {
		var took time.Duration
		took, pulled = v.run(t, func(f *fakeflipper.Flipper) { f.UnplugAfter(calls) })
		if took > whole {
			t.Errorf("the visit took %v, want at most %v", took, whole)
		}
		if t.Failed() {
			t.Errorf("this happened with the cable pulled after %d calls on the port", calls)
		}
	}
	for moment := time.Duration(0); moment < whole && !t.Failed(); moment += 10 * time.Millisecond {
		took, _ := v.run(t, func(f *fakeflipper.Flipper) { time.AfterFunc(moment, f.Unplug) })
		if took != moment {
			t.Errorf("the visit took %v", took)
		}
		if t.Failed() {
			t.Errorf("this happened with the cable pulled after %v", moment)
		}
	}
}

func TestStatusOfTheFlipper(t *testing.T) {
	everyMoment(t, func(t *testing.T, f *fakeflipper.Flipper) error {
		l, err := connect(t.Context(), f.Host())
		if err != nil {
			return err
		}
		defer l.close()

		info, err := l.console.DeviceInfo(t.Context())
		if err != nil {
			return err
		}
		if want := (console.Info{Name: "Testname", Firmware: "1.5.1"}); info != want {
			t.Errorf("DeviceInfo = %+v, want %+v", info, want)
		}

		if err := l.enter(t.Context()); err != nil {
			return err
		}
		battery, err := l.session.Battery(t.Context())
		if err != nil {
			return err
		}
		if want := (session.Battery{Level: 80, State: "discharging"}); battery != want {
			t.Errorf("Battery = %+v, want %+v", battery, want)
		}
		storage, err := l.session.Storage(t.Context())
		if err != nil {
			return err
		}
		if want := (session.Storage{Total: 16_000_000_000, Free: 12_000_000_000}); storage != want {
			t.Errorf("Storage = %+v, want %+v", storage, want)
		}

		folders, err := l.session.List(t.Context(), "/ext/apps")
		if err != nil {
			return err
		}
		var apps []string
		for _, folder := range folders {
			files, err := l.session.List(t.Context(), "/ext/apps/"+folder.Name)
			if err != nil {
				return err
			}
			for _, file := range files {
				if strings.HasSuffix(file.Name, ".fap") {
					apps = append(apps, folder.Name+"/"+file.Name)
				}
			}
		}
		want := []string{
			"Sub-GHz/subghz.fap", "RFID/lfrfid.fap", "NFC/nfc.fap", "Infrared/infrared.fap", "GPIO/gpio.fap",
			"iButton/ibutton.fap", "USB/bad_usb.fap", "USB/u2f.fap", "USB/hid_usb.fap", "Bluetooth/hid_ble.fap", "Games/snake_game.fap",
		}
		if !slices.Equal(apps, want) {
			t.Errorf("the apps are %q, want %q", apps, want)
		}
		return nil
	})
}

// tab is the browser tab that presses the keys.
const tab device.Owner = 1

func recorded(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/flipper-1.5.1/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// events returns what the Flipper got from the keys, with the time since start.
func events(f *fakeflipper.Flipper, start time.Time) (events []string) {
	for _, e := range f.KeyEvents() {
		events = append(events, fmt.Sprintf("%v %v %v", e.At.Sub(start), e.Key, e.Type))
	}
	return events
}

func TestPicturesFollowTheKeys(t *testing.T) {
	everyMoment(t, func(t *testing.T, f *fakeflipper.Flipper) error {
		start := time.Now()
		l, err := connect(t.Context(), f.Host())
		if err != nil {
			return err
		}
		defer l.close()
		if err := l.enter(t.Context()); err != nil {
			return err
		}
		for _, press := range []struct {
			key  flipperpb.InputKey
			held time.Duration
		}{
			{flipperpb.InputKey_OK, 60 * time.Millisecond},
			{flipperpb.InputKey_DOWN, 700 * time.Millisecond},
			{flipperpb.InputKey_BACK, 60 * time.Millisecond},
		} {
			l.keys.Down(tab, press.key)
			if err := l.rest(press.held); err != nil {
				return err
			}
			l.keys.Up(tab, press.key)
			if err := l.rest(40 * time.Millisecond); err != nil {
				return err
			}
		}

		wantEvents := []string{
			"200ms UP RELEASE", "200ms DOWN RELEASE", "200ms RIGHT RELEASE",
			"200ms LEFT RELEASE", "200ms OK RELEASE", "200ms BACK RELEASE",
			"200ms OK PRESS", "260ms OK SHORT", "260ms OK RELEASE",
			"300ms DOWN PRESS", "600ms DOWN LONG", "750ms DOWN REPEAT", "900ms DOWN REPEAT", "1s DOWN RELEASE",
			"1.04s BACK PRESS", "1.1s BACK SHORT", "1.1s BACK RELEASE",
		}
		if got := events(f, start); !slices.Equal(got, wantEvents) {
			t.Errorf("the Flipper got\n%q, want\n%q", got, wantEvents)
		}

		home, menu, icon := recorded(t, "frame_desktop.bin"), recorded(t, "frame_menu.bin"), recorded(t, "frame_menu_moved.bin")
		var shown []string
		for _, picture := range l.pictures {
			switch picture {
			case home:
				shown = append(shown, "home")
			case menu:
				shown = append(shown, "menu")
			case icon:
				shown = append(shown, "icon")
			default:
				shown = append(shown, "other")
			}
		}
		// A key only moves the icon at first. "other" is the menu with another
		// entry. Each REPEAT moves it on.
		if want := []string{"home", "menu", "icon", "other", "icon", "menu", "home"}; !slices.Equal(shown, want) {
			t.Errorf("the pictures were %q, want %q", shown, want)
		}
		return nil
	})
}

// rounds goes from the console to a session and back this many times.
func rounds(count int) visit {
	return func(t *testing.T, f *fakeflipper.Flipper) error {
		l, err := connect(t.Context(), f.Host())
		if err != nil {
			return err
		}
		defer l.close()
		start, sent := time.Now(), 0
		for round := 1; round <= count; round++ {
			if err := l.enter(t.Context()); err != nil {
				return err
			}
			l.keys.Down(tab, flipperpb.InputKey_RIGHT) // still held when the session ends
			if err := l.rest(0); err != nil {
				return err
			}
			if len(l.pictures) != 1 {
				t.Errorf("round %d: got %d pictures, want 1", round, len(l.pictures))
			}
			if err := l.leave(t.Context()); err != nil {
				return err
			}
			all := events(f, start)
			want := []string{
				"0s UP RELEASE", "0s DOWN RELEASE", "0s RIGHT RELEASE", "0s LEFT RELEASE", "0s OK RELEASE", "0s BACK RELEASE",
				"0s RIGHT PRESS", "0s RIGHT SHORT", "0s RIGHT RELEASE",
			}
			if got := all[sent:]; !slices.Equal(got, want) {
				t.Errorf("round %d: the Flipper got\n%q, want\n%q", round, got, want)
			}
			start, sent = time.Now(), len(all)
			if name, open, err := l.console.OpenApp(t.Context()); err != nil {
				return err
			} else if open {
				t.Errorf("round %d: the app %q is open", round, name)
			}
		}
		if got := f.Opens(); got != 1 {
			t.Errorf("the port was opened %d times, want once", got)
		}
		return nil
	}
}

func TestTwentyRoundsBetweenConsoleAndSession(t *testing.T) {
	rounds(20).run(t, func(*fakeflipper.Flipper) {})
	everyMoment(t, rounds(3))
}

func TestOpenNameAndCloseAnApp(t *testing.T) {
	everyMoment(t, func(t *testing.T, f *fakeflipper.Flipper) error {
		const path = "/ext/apps/NFC/nfc.fap"
		f.SetApps([]fakeflipper.App{{Path: path, Name: "NFC", StartTakes: 500 * time.Millisecond, CloseTakes: 250 * time.Millisecond}})
		l, err := connect(t.Context(), f.Host())
		if err != nil {
			return err
		}
		defer l.close()
		if err := l.enter(t.Context()); err != nil {
			return err
		}
		if open, err := l.session.AppOpen(t.Context()); err != nil {
			return err
		} else if open {
			t.Error("an app is open before one was started")
		}
		if err := l.session.StartApp(t.Context(), path, ""); err != nil {
			return err
		}
		if open, err := l.session.AppOpen(t.Context()); err != nil {
			return err
		} else if !open {
			t.Error("no app is open after the start")
		}

		if err := l.leave(t.Context()); err != nil {
			return err
		}
		if name, open, err := l.console.OpenApp(t.Context()); err != nil {
			return err
		} else if name != "NFC" || !open {
			t.Errorf("OpenApp = %q, %v, want NFC, true", name, open)
		}
		if result, err := l.console.CloseApp(t.Context()); err != nil {
			return err
		} else if result != console.CloseAsked {
			t.Errorf("CloseApp = %v, want CloseAsked", result)
		}
		var waited time.Duration
		for open := true; open; waited += 100 * time.Millisecond {
			if err := l.rest(100 * time.Millisecond); err != nil {
				return err
			}
			if _, open, err = l.console.OpenApp(t.Context()); err != nil {
				return err
			}
		}
		if waited != 300*time.Millisecond {
			t.Errorf("the app closed after %v, want 300ms", waited)
		}

		if err := l.enter(t.Context()); err != nil {
			return err
		}
		if open, err := l.session.AppOpen(t.Context()); err != nil {
			return err
		} else if open {
			t.Error("the app is still open in the next session")
		}
		return nil
	})
}

func TestAppThatOnlyClosesByHand(t *testing.T) {
	everyMoment(t, func(t *testing.T, f *fakeflipper.Flipper) error {
		l, err := connect(t.Context(), f.Host())
		if err != nil {
			return err
		}
		defer l.close()
		if err := l.enter(t.Context()); err != nil {
			return err
		}
		if err := l.session.StartApp(t.Context(), "/ext/apps/Games/snake_game.fap", ""); err != nil {
			return err
		}
		if err := l.leave(t.Context()); err != nil {
			return err
		}
		if result, err := l.console.CloseApp(t.Context()); err != nil {
			return err
		} else if result != console.CloseManual {
			t.Errorf("CloseApp = %v, want CloseManual", result)
		}
		if name, open, err := l.console.OpenApp(t.Context()); err != nil {
			return err
		} else if name != "Snake Game" || !open {
			t.Errorf("OpenApp = %q, %v, want Snake Game, true", name, open)
		}

		if err := l.enter(t.Context()); err != nil {
			return err
		}
		l.keys.Down(tab, flipperpb.InputKey_BACK)
		l.keys.Up(tab, flipperpb.InputKey_BACK)
		if err := l.rest(0); err != nil {
			return err
		}
		if open, err := l.session.AppOpen(t.Context()); err != nil {
			return err
		} else if open {
			t.Error("the app is still open after a click on Back")
		}
		return nil
	})
}

func TestSessionEndsWithTheCableAndWorksAgainAfterReplugging(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := fakeflipper.New()
		for range 2 {
			l, err := connect(t.Context(), f.Host())
			if err != nil {
				t.Fatal(err)
			}
			if err := l.enter(t.Context()); err != nil {
				t.Fatal(err)
			}
			if held := f.HeldKeys(); len(held) != 0 {
				t.Errorf("a new session starts with %v held", held)
			}
			l.keys.Down(tab, flipperpb.InputKey_RIGHT)
			if err := l.rest(time.Second); err != nil {
				t.Fatal(err)
			}
			if err := l.session.Err(); err != nil {
				t.Fatalf("the session ended by itself: %v", err)
			}

			f.Unplug()
			start := time.Now()
			<-l.session.Done()
			if err := l.session.Err(); !errors.Is(err, usb.ErrGone) {
				t.Errorf("the session ended with %v, want usb.ErrGone", err)
			}
			l.close()
			if took := time.Since(start); took != 0 {
				t.Errorf("ending and closing took %v, want no time", took)
			}
			f.Plug()
		}
	})
}
