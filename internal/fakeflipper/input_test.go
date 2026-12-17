package fakeflipper

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"

	"google.golang.org/protobuf/proto"
)

const (
	up    = flipperpb.InputKey_UP
	down  = flipperpb.InputKey_DOWN
	right = flipperpb.InputKey_RIGHT
	left  = flipperpb.InputKey_LEFT
	ok    = flipperpb.InputKey_OK
	back  = flipperpb.InputKey_BACK

	press   = flipperpb.InputType_PRESS
	release = flipperpb.InputType_RELEASE
	short   = flipperpb.InputType_SHORT
	long    = flipperpb.InputType_LONG
	repeat  = flipperpb.InputType_REPEAT
)

func event(id uint32, key flipperpb.InputKey, kind flipperpb.InputType) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_GuiSendInputEventRequest{
		GuiSendInputEventRequest: &flipperpb.SendInputEventRequest{Key: key, Type: kind},
	}}
}

func TestKeyEventsAreRecordedWithTheirTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		start := time.Now()
		m.request(event(1, back, press))
		m.expect(answered(1, flipperpb.CommandStatus_OK))
		time.Sleep(300 * time.Millisecond)
		m.request(event(2, back, long), event(3, back, release))
		m.expect(answered(2, flipperpb.CommandStatus_OK), answered(3, flipperpb.CommandStatus_OK))
		want := []KeyEvent{
			{back, press, start},
			{back, long, start.Add(300 * time.Millisecond)},
			{back, release, start.Add(300 * time.Millisecond)},
		}
		if got := f.KeyEvents(); !slices.Equal(got, want) {
			t.Errorf("KeyEvents() = %v, want %v", got, want)
		}
	})
}

func TestUnknownKeysAndEventTypesAreRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		m.request(event(1, 6, press), event(2, -1, press), event(3, ok, 5), event(4, ok, -1))
		for id := range uint32(4) {
			m.expect(answered(id+1, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS))
		}
		if got := f.KeyEvents(); len(got) != 0 {
			t.Errorf("KeyEvents() = %v, want none", got)
		}
	})
}

func TestKeysAreHeldFromPressToRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		for _, step := range []struct {
			key  flipperpb.InputKey
			kind flipperpb.InputType
			want []flipperpb.InputKey
		}{
			{left, press, []flipperpb.InputKey{left}},
			{left, long, []flipperpb.InputKey{left}},
			{up, press, []flipperpb.InputKey{up, left}},
			{down, short, []flipperpb.InputKey{up, left}}, // no press, so not held
			{left, release, []flipperpb.InputKey{up}},
			{up, release, nil},
		} {
			m.request(event(1, step.key, step.kind))
			m.expect(answered(1, flipperpb.CommandStatus_OK))
			if got := f.HeldKeys(); !slices.Equal(got, step.want) {
				t.Errorf("after %v %v: HeldKeys() = %v, want %v", step.key, step.kind, got, step.want)
			}
		}
	})
}

func TestEndOfTheSessionReleasesKeysAndStopsTheStream(t *testing.T) {
	stopSession := &flipperpb.Main{CommandId: 2, Content: &flipperpb.Main_StopSession{StopSession: &flipperpb.StopSession{}}}
	for name, end := range map[string]func(f *Flipper, m *mac){
		"stop_session": func(f *Flipper, m *mac) {
			m.do(stopSession)
			m.write("x")
			m.text()
		},
		"DTR drop": func(f *Flipper, m *mac) {
			if err := m.conn.SetDTR(false); err != nil {
				m.t.Fatal(err)
			}
		},
		"unplugging": func(f *Flipper, m *mac) { f.Unplug() },
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			m := openStream(t, f)
			m.do(event(1, ok, press), event(2, left, press))
			end(f, m)
			if got := f.HeldKeys(); len(got) != 0 {
				t.Errorf("%s: HeldKeys() = %v, want none", name, got)
			}
			if f.Streaming() {
				t.Errorf("%s: Streaming() = true", name)
			}
		})
	}
}

func TestKeyWithoutAPressDoesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		m.tap(left) // has no effect on the home screen, but that is where keys go now
		if got := m.do(event(1, ok, short), event(2, ok, release), event(3, ok, short)); got != "" {
			t.Errorf("got picture %.40q, want none", got)
		}
		if got := len(f.KeyEvents()); got != 6 {
			t.Errorf("KeyEvents() has %d events, want all 6", got)
		}
	})
}

func TestBackLeavesAnApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		m.tap(ok)
		f.OpenApp("Snake Game")
		m.message() // the app's picture
		if got := m.do(event(1, back, press), event(2, back, long), event(3, back, repeat), event(4, back, release)); got != "" {
			t.Errorf("holding Back changed the picture to %.40q, want only a click to count", got)
		}
		if got := m.tap(back); got != recorded(t, "frame_menu.bin") {
			t.Errorf("got picture %.40q, want the menu the app was opened over", got)
		}
		if got := f.OpenAppName(); got != "" {
			t.Errorf("OpenAppName() = %q, want none", got)
		}
	})
}

func TestPressOnlyCountsInTheWindowItBeganIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		m.do(event(1, back, press))
		f.OpenApp("NFC")
		m.message() // the app's picture
		if got := m.do(event(2, back, short)); got != "" || f.OpenAppName() != "NFC" {
			t.Errorf("a Back from before the app opened closed it")
		}
		if got := m.tap(right); got != "" {
			t.Errorf("another key got through before Back was released")
		}
		m.do(event(3, back, release))
		if got := m.tap(right); got != drawnApp(64, 24) {
			t.Errorf("Right did nothing although all keys were up before")
		}
		// Pressing the only held key once more counts as a new press.
		f.ExitApp()
		m.do(event(4, right, press))
		f.OpenApp("NFC")
		if got := m.do(event(5, right, press), event(6, right, short)); got != drawnApp(64, 24) {
			t.Errorf("a second press did not reach the app")
		}
	})
}

func TestKeysGoToTheOldScreenUntilAStartedAppShowsItsOwn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		m.do(start(1, "/ext/apps/NFC/nfc.fap"))
		m.tap(back)
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q, want NFC, because Back went to the home screen", got)
		}
		m.quiet(50*time.Millisecond - time.Nanosecond)
		time.Sleep(time.Nanosecond)
		m.expect(frame(drawnApp(56, 24)))
		m.tap(back)
		if got := f.OpenAppName(); got != "" {
			t.Errorf("OpenAppName() = %q, want none, because the app got Back this time", got)
		}
	})
}

func TestLockedKeypadShowsTheHomeScreenAndIgnoresKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("NFC")
		m := openStream(t, f)
		f.SetKeypadLock(true)
		m.expect(frame(recorded(t, "frame_desktop.bin")))
		for _, key := range []flipperpb.InputKey{ok, right, back} {
			if got := m.tap(key); got != "" {
				t.Errorf("%v changed the picture to %.40q", key, got)
			}
		}
		f.SetKeypadLock(false)
		m.expect(frame(drawnApp(56, 24)))
	})
}

func TestThreeQuickBacksUnlockTheKeypad(t *testing.T) {
	type tap struct {
		pause time.Duration // before the key
		key   flipperpb.InputKey
		hold  time.Duration
	}
	const ms = time.Millisecond
	for name, c := range map[string]struct {
		taps []tap
		want flipperpb.CommandStatus // OK means still locked
	}{
		"three":               {[]tap{{0, back, 0}, {0, back, 0}, {0, back, 0}}, flipperpb.CommandStatus_ERROR},
		"two":                 {[]tap{{0, back, 0}, {0, back, 0}}, flipperpb.CommandStatus_OK},
		"600 ms apart":        {[]tap{{0, back, 0}, {600 * ms, back, 0}, {600 * ms, back, 0}}, flipperpb.CommandStatus_ERROR},
		"601 ms apart":        {[]tap{{0, back, 0}, {0, back, 0}, {601 * ms, back, 0}}, flipperpb.CommandStatus_OK},
		"slow fingers":        {[]tap{{0, back, 200 * ms}, {500 * ms, back, 200 * ms}, {500 * ms, back, 200 * ms}}, flipperpb.CommandStatus_ERROR},
		"another key between": {[]tap{{0, back, 0}, {0, back, 0}, {0, up, 0}, {0, back, 0}}, flipperpb.CommandStatus_OK},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			m := openSession(t, f)
			f.SetKeypadLock(true)
			for _, tap := range c.taps {
				time.Sleep(tap.pause)
				m.do(event(1, tap.key, press))
				time.Sleep(tap.hold)
				m.do(event(2, tap.key, short), event(3, tap.key, release))
			}
			m.request(&flipperpb.Main{CommandId: 4, Content: &flipperpb.Main_DesktopIsLockedRequest{DesktopIsLockedRequest: &flipperpb.IsLockedRequest{}}})
			if got, want := m.message(), answered(4, c.want); !proto.Equal(got, want) {
				t.Errorf("%s: is-locked says %v, want %v", name, got, want)
			}
		})
	}
}

func TestLockingAgainNeedsThreeNewBacks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("NFC")
		m := openStream(t, f)
		for round := range 2 {
			f.SetKeypadLock(true)
			m.message() // the home screen
			for click := range 3 {
				unlocked := m.tap(back) != ""
				if unlocked != (click == 2) {
					t.Errorf("round %d: click %d: unlocked = %v", round+1, click+1, unlocked)
				}
			}
		}
	})
}
