package device_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

func TestOpeningATabConnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		tab.mustShow(device.State{
			Phase:   device.Ready,
			Device:  &device.Info{Name: "Testname", Firmware: "1.5.1"},
			Battery: &device.Battery{Level: 80, State: "discharging"},
			Storage: &device.Storage{Total: 16_000_000_000, Free: 12_000_000_000},
			Apps:    shippedApps(),
			Screen:  device.ScreenLive,
		})
	})
}

func TestScreenIsLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		tab.mustSee(recorded(t, "desktop.bin"))
		b.flipper.OpenApp("NFC")
		b.wait(0)
		if picture := tab.look().picture; picture == nil || picture.Pixels[3*128+7*8] != 0xff {
			t.Error("the tab does not show the picture of the app, which has a block in the middle")
		}
	})
}

func TestNewTabNeverHoldsTheKeysOfAnother(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, first := ready(t)
		second := b.open()
		first.Close()
		second.Key(flipperpb.InputKey_UP, true)
		third := b.open()
		third.Close()
		b.wait(0)
		if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{flipperpb.InputKey_UP}) {
			t.Errorf("the Flipper takes %v for pressed, want UP, which only the second tab can let go of", got)
		}
	})
}

func TestKeysWorkOnceReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		tab.Key(flipperpb.InputKey_OK, true)
		b.wait(0)
		if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{flipperpb.InputKey_OK}) {
			t.Errorf("the Flipper takes %v for pressed, want OK", got)
		}
		tab.Key(flipperpb.InputKey_OK, false)
		b.wait(0)
		tab.mustSee(recorded(t, "menu.bin"))
	})
}

func TestStoppingLetsGoOfTheFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		b.flipper.OpenApp("NFC")
		tab.Key(flipperpb.InputKey_UP, true)
		b.wait(0)
		before := time.Now()
		b.stop()
		if took := time.Since(before); took != 0 {
			t.Errorf("stopping took %v, want no wait, because the Flipper answers at once", took)
		}
		if b.flipper.PortOpen() {
			t.Error("the port is still open")
		}
		events := b.flipper.KeyEvents()
		if last := events[len(events)-1]; last.Key != flipperpb.InputKey_UP || last.Type != flipperpb.InputType_RELEASE {
			t.Errorf("the last key event was %v %v, want the release of UP", last.Key, last.Type)
		}
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC as before", got)
		}
		tab.mustShow(device.State{Phase: device.Searching, Screen: device.ScreenOff})
	})
}

func TestStoppingWhileTheFlipperHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		tab.Key(flipperpb.InputKey_UP, true)
		b.wait(0)
		b.flipper.SetSilent(true)
		before := time.Now()
		b.stop()
		if took := time.Since(before); took != time.Second {
			t.Errorf("stopping took %v, want to give up after 1s", took)
		}
		if b.flipper.PortOpen() {
			t.Error("the port is still open")
		}
	})
}

func TestStoppingWhileTheFlipperIsSilent(t *testing.T) {
	for name, goesOn := range map[string]bool{"still silent": false, "greeting": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.flipper.SetSilent(true)
				tab := b.open()
				b.wait(10 * time.Second)
				b.flipper.SetSilent(!goesOn)
				b.wait(500 * time.Millisecond)
				tab.mustHaveProblem("not_answering")
				before := time.Now()
				b.stop()
				if took := time.Since(before); took > 0 {
					t.Errorf("stopping took %v, but there was nothing to wait for", took)
				}
				tab.mustShow(device.State{Phase: device.Searching, Screen: device.ScreenOff})
			})
		})
	}
}

func TestDeadlineEndsTheWaitForASilentFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		flipper := fakeflipper.New()
		flipper.SetSilent(true)
		service := device.New(flipper.Host())
		defer service.Open().Close()
		ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
		defer cancel()
		service.Run(ctx)
		if flipper.PortOpen() {
			t.Error("the port is still open")
		}
	})
}

func TestNoFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.Unplug()
		tab := b.open()
		b.wait(0)
		tab.mustShow(notFound)
	})
}

func TestFlipperIsPluggedInLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.Unplug()
		tab := b.open()
		b.wait(time.Hour + time.Second)
		b.flipper.Plug()
		b.wait(time.Second + 300*time.Millisecond) // the next look comes 1s later, and the console takes 200ms
		tab.mustBeReady()
	})
}

func TestConnectingIsShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(100 * time.Millisecond)
		tab.mustShow(device.State{Phase: device.Connecting, Screen: device.ScreenOff})
		b.wait(time.Second)
		tab.mustPassThrough("connecting", "ready")
	})
}

func TestSilentFlipperIsNotAnswering(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true)
		tab := b.open()
		b.wait(5 * time.Second)
		tab.mustShow(device.State{
			Phase: device.Connecting,
			Problem: &device.Message{
				Code:   "not_answering",
				Text:   "The Flipper isn't answering.",
				Next:   "It may be locked or waiting for a button press. If not, unplug it and plug it back in.",
				Detail: "console: the Flipper shows no prompt",
			},
			Screen: device.ScreenOff,
		})
	})
}

func TestSilentFlipperGoesOnAtLast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true) // as with an app that takes long to load
		tab := b.open()
		b.wait(time.Hour)
		tab.mustPassThrough("connecting", "connecting not_answering")
		b.flipper.SetSilent(false)
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestGreetingAfterASilenceIsHeardOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true)
		tab := b.open()
		b.wait(10 * time.Second)
		b.mac.trickles.Store(true)
		b.flipper.SetSilent(false)
		b.wait(3 * time.Second)
		b.mac.trickles.Store(false)
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestSilentFlipperIsPluggedInAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true)
		tab := b.open()
		for range 3 { // the Flipper has not even finished with the first reset
			b.wait(10 * time.Second)
			tab.mustHaveProblem("not_answering")
			b.flipper.Unplug()
			b.wait(3 * time.Second)
			tab.mustHaveProblem("not_found")
			b.flipper.Plug()
		}
		b.wait(10 * time.Second)
		tab.mustHaveProblem("not_answering")
		b.flipper.SetSilent(false)
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

// A busy Flipper keeps every change of DTR in a small queue, and one too many
// makes it restart: the bench fails the test then. So until the Flipper speaks,
// the manager neither closes its port nor opens it again.
func TestPortOfASilentFlipperStaysAsItIs(t *testing.T) {
	for name, happens := range map[string]func(b *bench, tab **viewer){
		"the Mac sleeps": func(b *bench, _ **viewer) { b.sleep(time.Hour) },
		"the last tab closes for a while": func(b *bench, tab **viewer) {
			(*tab).Close()
			b.wait(time.Minute)
			*tab = b.open()
		},
		"qFlipper opens for a while": func(b *bench, _ **viewer) {
			b.flipper.SetQFlipper(true)
			b.wait(time.Minute)
			b.flipper.SetQFlipper(false)
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetSilent(true)
				b.wait(20 * time.Second)
				for range 5 {
					happens(b, &tab)
					b.wait(20 * time.Second)
					tab.mustHaveProblem("not_answering")
				}
				if got := b.flipper.Opens(); got != 2 {
					t.Errorf("the port was opened %d times, want twice: at first and once after the Flipper fell silent", got)
				}
				b.flipper.SetSilent(false)
				b.wait(3 * time.Second)
				tab.mustBeReady()
			})
		})
	}
}

func TestSlowGreetingIsNoProblem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true)
		tab := b.open()
		b.wait(time.Second)
		b.flipper.Unplug() // before it has answered the first reset
		b.wait(time.Second)
		b.flipper.Plug()
		b.wait(5500 * time.Millisecond) // 1s until the next look, then 4.5s without an answer
		b.flipper.SetSilent(false)
		b.wait(2 * time.Second)
		tab.mustBeReady()
		tab.mustPassThrough("connecting", "searching not_found", "connecting not_found", "ready")
	})
}

func TestProblemStaysUntilItIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetFirmware("") // the manager can do nothing with that
		tab := b.open()
		b.wait(6 * time.Second) // three attempts with 2s in between
		tab.mustPassThrough("connecting", "searching not_answering",
			"connecting not_answering", "searching not_answering",
			"connecting not_answering", "searching not_answering")
		b.flipper.SetFirmware("1.5.1")
		b.wait(3 * time.Second)
		tab.mustPassThrough("connecting not_answering", "ready")
		tab.mustBeReady()
	})
}

func TestCableIsPulledWhileReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		b.flipper.Unplug()
		b.wait(0)
		tab.mustShow(notFound)
		if b.flipper.PortOpen() {
			t.Error("the port is still open")
		}
		b.flipper.Plug()
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

// After a connection that worked for a while, the manager must not wait before it
// looks again.
func TestConnectionBreaksAndFlipperStays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Minute)
		b.flipper.LockWithPIN() // and at once unlocked again, which ends only the session
		b.flipper.UnlockPIN()
		b.wait(500 * time.Millisecond)
		tab.mustBeReady()
	})
}

// One that breaks as soon as it is ready would break again at once, for example
// with a firmware that refuses one of the checks.
func TestConnectionThatBreaksAtOnceIsTriedAgainEvery2Seconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetDesktopIsLockedRequest() != nil {
				b.flipper.LockWithPIN() // and at once unlocked again, which ends only the session
				b.flipper.UnlockPIN()
			}
		})
		b.open()
		b.wait(10 * time.Second)
		if got := b.flipper.Opens(); got > 5 {
			t.Errorf("the port was opened %d times in 10 seconds, want at most 5", got)
		}
	})
}

// The manager uses the first Flipper that the Mac finds, and checks that very port.
func TestTwoFlippers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.mac.change(faults{secondFlipper: true})
		tab := b.open()
		b.wait(time.Second)
		tab.mustBeReady()
	})
}

// If the Mac can't say whether the Flipper is still there, it may be.
func TestBothChecksFail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		failed := errors.New("machost: lsof failed")
		b.mac.change(faults{holdersError: failed, onHolders: func() {
			b.mac.change(faults{holdersError: failed, findError: failed})
		}})
		tab := b.open()
		b.wait(time.Second)
		tab.mustPassThrough("blocked check_failed")
	})
}

func TestQFlipperKeepsThePortClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetQFlipper(true)
		tab := b.open()
		b.wait(time.Minute)
		tab.mustShow(device.State{
			Phase: device.Blocked,
			Problem: &device.Message{
				Code: "qflipper",
				Text: "qFlipper is open.",
				Next: "Finish there, then quit it.",
			},
			Screen: device.ScreenOff,
		})
		if n := b.flipper.Opens(); n != 0 {
			t.Errorf("the port was opened %d times while qFlipper was running", n)
		}
		b.flipper.SetQFlipper(false)
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestPortInUse(t *testing.T) {
	for name, test := range map[string]struct {
		holders []usb.Holder
		text    string
	}{
		"named":   {[]usb.Holder{{PID: 101, Name: "Serial Tools"}, {PID: 102, Name: "screen"}}, "Serial Tools is using the Flipper."},
		"unnamed": {[]usb.Holder{{PID: 101}}, "Another program is using the Flipper."},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.flipper.SetHolders(test.holders...)
				tab := b.open()
				b.wait(time.Minute)
				tab.mustShow(device.State{
					Phase: device.Blocked,
					Problem: &device.Message{
						Code: "port_in_use",
						Text: test.text,
						Next: "Quit it and this page will connect by itself.",
					},
					Screen: device.ScreenOff,
				})
				tab.mustPassThrough("blocked port_in_use") // nobody tried to connect
				b.flipper.SetHolders()
				b.wait(3 * time.Second)
				tab.mustBeReady()
			})
		})
	}
}

// Some programs do not show up in the list, for example those of the system.
func TestPortCannotBeOpened(t *testing.T) {
	for name, test := range map[string]struct {
		err  error
		want device.State
	}{
		"claimed by an unknown program": {usb.ErrBusy, device.State{
			Phase: device.Blocked,
			Problem: &device.Message{
				Code: "port_in_use",
				Text: "Another program is using the Flipper.",
				Next: "Quit it and this page will connect by itself.",
			},
			Screen: device.ScreenOff,
		}},
		"just unplugged": {usb.ErrGone, notFound},
		"any other error": {errors.New("machost: open port: made up"), device.State{
			Phase: device.Searching,
			Problem: &device.Message{
				Code:   "not_answering",
				Text:   "The Flipper isn't answering.",
				Next:   "It may be locked or waiting for a button press. If not, unplug it and plug it back in.",
				Detail: "machost: open port: made up",
			},
			Screen: device.ScreenOff,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.mac.openError = test.err
				tab := b.open()
				b.wait(time.Second)
				tab.mustShow(test.want)
			})
		})
	}
}

// A Flipper that takes no input can hold up the Mac when it closes the port. Then
// no other program is to blame for a port in use.
func TestPortIsStillClosing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.mac.change(faults{closeError: errors.New("machost: the port is still closing"), openError: usb.ErrBusy})
		b.flipper.SetSilent(true)
		b.wait(10 * time.Second)
		tab.mustShow(device.State{
			Phase: device.Searching,
			Problem: &device.Message{
				Code:   "not_answering",
				Text:   "The Flipper isn't answering.",
				Next:   "It may be locked or waiting for a button press. If not, unplug it and plug it back in.",
				Detail: "usb: close port: machost: the port is still closing",
			},
			Screen: device.ScreenOff,
		})
		b.mac.change(faults{openError: usb.ErrGone})
		b.wait(2 * time.Second)
		tab.mustShow(notFound)
		b.mac.change(faults{})
		b.flipper.SetSilent(false)
		b.wait(4 * time.Second)
		tab.mustBeReady()

		b.mac.change(faults{openError: usb.ErrBusy})
		b.sleep(time.Minute)
		b.wait(4 * time.Second)
		tab.mustHaveProblem("port_in_use")
	})
}

func TestFailedCheckKeepsThePortClosed(t *testing.T) {
	failure := errors.New("machost: made up")
	for name, fail := range map[string]func(*mac){
		"ports":          func(m *mac) { m.findError = failure },
		"other programs": func(m *mac) { m.holdersError = failure },
		"qFlipper":       func(m *mac) { m.qFlipperError = failure },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				fail(b.mac)
				tab := b.open()
				b.wait(time.Minute)
				tab.mustShow(device.State{
					Phase: device.Blocked,
					Problem: &device.Message{
						Code:   "check_failed",
						Text:   "Your Mac didn't say whether another program is using the Flipper.",
						Next:   "This page keeps trying. If nothing changes, restart your Mac.",
						Detail: "machost: made up",
					},
					Screen: device.ScreenOff,
				})
				if n := b.flipper.Opens(); n != 0 {
					t.Errorf("the port was opened %d times without knowing who uses it", n)
				}
			})
		})
	}
}

// The Mac cannot list the programs on a port that is not there any more.
func TestCableIsPulledDuringTheChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.mac.onHolders = b.flipper.Unplug
		tab := b.open()
		b.wait(0)
		tab.mustShow(notFound)
		tab.mustPassThrough("searching not_found") // and nothing about a check that failed
	})
}

func TestQFlipperStartsDuringTheChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.mac.onHolders = func() { b.flipper.SetQFlipper(true) }
		tab := b.open()
		b.wait(0)
		tab.mustPassThrough("blocked qflipper")
		if n := b.flipper.Opens(); n != 0 {
			t.Errorf("the port was opened %d times while qFlipper was running", n)
		}
	})
}

func TestCheckThatHangs(t *testing.T) {
	for name, hang := range map[string]func(*mac){
		"other programs": func(m *mac) { m.holdersHang = true },
		"qFlipper":       func(m *mac) { m.qFlipperHangs = true },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				hang(b.mac)
				tab := b.open()
				b.wait(3 * time.Second)
				tab.mustPassThrough("searching", "blocked check_failed")
				b.wait(3 * time.Second) // in the middle of the next check
				before := time.Now()
				b.stop()
				if took := time.Since(before); took != 0 {
					t.Errorf("stopping took %v, want no wait", took)
				}
				if n := b.flipper.Opens(); n != 0 {
					t.Errorf("the port was opened %d times without knowing who uses it", n)
				}
			})
		})
	}
}

func TestStoppingIsNoProblemToShow(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(*bench)
		want    []string
	}{
		"while the Mac is checking":    {func(b *bench) { b.mac.holdersHang = true }, []string{"searching"}},
		"while the Flipper is silent":  {func(b *bench) { b.flipper.SetSilent(true) }, []string{"connecting", "searching"}},
		"while everything is in order": {func(b *bench) {}, []string{"connecting", "ready", "searching"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				test.prepare(b)
				tab := b.open()
				b.wait(time.Second)
				before := time.Now()
				b.stop()
				if took := time.Since(before); took != 0 {
					t.Errorf("stopping took %v, want no wait", took)
				}
				tab.mustPassThrough(test.want...)
			})
		})
	}
}

func TestNothingHappensWithoutATab(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		mustStayClosed := func(when string) {
			t.Helper()
			b.wait(time.Hour)
			if n := b.flipper.Opens(); n != 0 {
				t.Errorf("the port was opened %d times %s", n, when)
			}
		}
		mustStayClosed("before the first tab was open")
		b.flipper.Unplug()
		tab := b.open()
		b.wait(time.Minute)
		tab.mustShow(notFound)
		tab.Close()
		b.wait(0)
		b.flipper.Plug()
		mustStayClosed("after the last tab was closed")

		again := b.open()
		b.wait(300 * time.Millisecond)
		again.mustBeReady()
		again.mustPassThrough("connecting", "ready") // without the old problem
	})
}

func TestLastTabCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Minute)
		tab.Close()
		b.wait(29 * time.Second)
		second := b.open() // in time
		b.wait(0)
		second.mustBeReady()
		b.wait(time.Minute)
		second.mustBeReady()
		second.Close()
		b.wait(30*time.Second - time.Millisecond)
		if !b.flipper.PortOpen() {
			t.Error("the port was closed before the 30 seconds were over")
		}
		b.wait(time.Millisecond)
		if b.flipper.PortOpen() {
			t.Error("the port is still open 30 seconds after the last tab was closed")
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want once for all that time", n)
		}
		third := b.open()
		b.wait(300 * time.Millisecond)
		third.mustBeReady()
	})
}

func TestLastTabClosesWhileTheFlipperIsSilent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true)
		tab := b.open()
		b.wait(10 * time.Second)
		tab.mustHaveProblem("not_answering")
		tab.Close()
		b.wait(time.Hour)
		if !b.flipper.PortOpen() {
			t.Error("the port was closed while the Flipper was silent")
		}
		b.flipper.SetSilent(false)
		b.wait(33 * time.Second) // 3s to connect, then 30s without a tab
		if b.flipper.PortOpen() {
			t.Error("the port is still open 30 seconds after the Flipper answered")
		}
		tab = b.open()
		b.wait(0)
		tab.mustPassThrough("connecting") // nothing is left of the old problem
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestOldFirmwareIsNotTriedAgainForANewTab(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetFirmware("1.4.3")
		tab := b.open()
		b.wait(time.Second)
		tab.Close()
		b.wait(time.Minute)
		b.open()
		b.wait(time.Minute)
		if got := b.flipper.Opens(); got != 1 {
			t.Errorf("the port was opened %d times, want once until someone asks to check again", got)
		}
	})
}

func TestOldFirmware(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetFirmware("1.4.3")
		tab := b.open()
		b.wait(time.Hour)
		tab.mustShow(device.State{
			Phase: device.UpdateNeeded,
			Problem: &device.Message{
				Code: "old_firmware",
				Text: "Firmware 1.4.3 is too old.",
				Next: "Stop the manager, update with qFlipper, then start it again.",
			},
			Device: &device.Info{Name: "Testname", Firmware: "1.4.3"},
			Screen: device.ScreenOff,
		})
		if b.flipper.PortOpen() {
			t.Error("the port is still open")
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want no second time without being asked", n)
		}
	})
}

func TestRetryAfterAnUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetFirmware("1.4.3")
		tab := b.open()
		b.wait(time.Hour)
		tab.mustPassThrough("connecting", "update_needed old_firmware")
		tab.Retry() // too early
		b.wait(time.Hour)
		tab.mustPassThrough("connecting old_firmware", "update_needed old_firmware")
		if n := b.flipper.Opens(); n != 2 {
			t.Errorf("the port was opened %d times, want one more time", n)
		}
		b.flipper.SetFirmware("1.5.1")
		tab.Retry()
		b.wait(300 * time.Millisecond)
		tab.mustBeReady()
	})
}

func TestOtherFirmwareConnectsWithANote(t *testing.T) {
	for _, version := range []string{"1.5.2", "2.0.0-rc", "dev"} {
		t.Run(version, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.flipper.SetFirmware(version)
				tab := b.open()
				b.wait(time.Second)
				tab.mustBeReady()
				want := &device.Message{
					Code: "untested_firmware",
					Text: "Not tested with firmware " + version + ".",
					Next: "Some things may not work.",
				}
				if got := tab.look().state.Note; !reflect.DeepEqual(got, want) {
					t.Errorf("the note is %+v, want %+v", got, want)
				}
			})
		})
	}
}

// The Flipper's answer is untrusted. The text after the version stands for
// another line of it.
func TestNameOfTheFlipper(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		version string
		want    device.Info
	}{
		"none": {"1.5.1\r\nhardware_name : ", device.Info{Name: "Flipper", Firmware: "1.5.1"}},
		"without end": {
			"9" + strings.Repeat("0", 100_000) + "\r\nhardware_name : " + strings.Repeat("N", 100_000),
			device.Info{Name: strings.Repeat("N", 100), Firmware: "9" + strings.Repeat("0", 99)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.flipper.SetFirmware(test.version)
				tab := b.open()
				b.wait(time.Second)
				if got := tab.look().state.Device; got == nil || *got != test.want {
					t.Errorf("the tab shows %.300v, want %v", got, test.want)
				}
			})
		})
	}
}

// whileConnecting runs a test again and again. Each time, something happens at a
// later call on the port, until the Flipper is ready before that call.
func whileConnecting(t *testing.T, happens func(*fakeflipper.Flipper), test func(b *bench, tab *viewer)) {
	t.Helper()
	for n, ready := 0, false; !ready; n++ {
		atCall(t, n, happens, func(b *bench) {
			tab := b.open()
			b.wait(200 * time.Millisecond)
			if ready = tab.look().state.Phase == device.Ready; !ready {
				test(b, tab)
			} else if n < 20 {
				b.t.Errorf("the Flipper was ready after %d calls, which is too early to prove anything", n)
			}
		})
	}
}

func TestFlipperHangsWhileConnecting(t *testing.T) {
	t.Parallel()
	hang := func(f *fakeflipper.Flipper) { f.SetSilent(true) }
	whileConnecting(t, hang, func(b *bench, tab *viewer) {
		b.wait(5300 * time.Millisecond) // no step waits longer than 5s
		tab.mustHaveProblem("not_answering")
		b.flipper.SetSilent(false)
		b.wait(7 * time.Second)
		tab.mustBeReady()
	})
}

func TestCableIsPulledWhileConnecting(t *testing.T) {
	t.Parallel()
	whileConnecting(t, (*fakeflipper.Flipper).Unplug, func(b *bench, tab *viewer) {
		tab.mustShow(notFound) // at once, because nothing waits for a port that is gone
		if b.flipper.PortOpen() {
			b.t.Error("the port is still open")
		}
		b.flipper.Plug()
		b.wait(4 * time.Second) // 2s until the next look, and more if the last reset has no answer yet
		tab.mustBeReady()
	})
}

func TestStoppingWhileConnecting(t *testing.T) {
	t.Parallel()
	hang := func(f *fakeflipper.Flipper) { f.SetSilent(true) }
	whileConnecting(t, hang, func(b *bench, tab *viewer) {
		before := time.Now()
		b.stop()
		if took := time.Since(before); took > time.Second {
			b.t.Errorf("stopping took %v, want at most the second for the goodbye", took)
		}
		if b.flipper.PortOpen() {
			b.t.Error("the port is still open")
		}
		tab.mustShow(device.State{Phase: device.Searching, Screen: device.ScreenOff})
	})
}

func TestOpenAppIsShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.OpenApp("NFC")
		tab := b.open()
		mustShowApp := func(open bool) {
			t.Helper()
			if got := tab.look().state; got.AppOpen != open || got.AppName != "" {
				t.Errorf("app open: %t, name %q, want %t and no name, because the Flipper does not say it", got.AppOpen, got.AppName, open)
			}
		}
		b.wait(200 * time.Millisecond)
		mustShowApp(true) // it was open before
		b.flipper.ExitApp()
		b.wait(2 * time.Second)
		mustShowApp(false)
		b.wait(time.Minute)
		b.flipper.OpenApp("Sub-GHz")
		b.wait(2 * time.Second)
		mustShowApp(true)
	})
}

func TestKeypadLockIsShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetKeypadLock(true)
		tab := b.open()
		b.wait(200 * time.Millisecond)
		if !tab.look().state.Locked {
			t.Error("the keypad is locked, but the tab does not show it")
		}
		for range 3 { // this is how people unlock it
			tab.Key(flipperpb.InputKey_BACK, true)
			tab.Key(flipperpb.InputKey_BACK, false)
		}
		b.wait(2 * time.Second)
		if tab.look().state.Locked {
			t.Error("the keypad was unlocked, but the tab still shows the lock")
		}
	})
}

func TestFlipperFallsSilentWhileReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Minute)
		tab.mustBeReady()
		tab.mustPassThrough("connecting", "ready")
		b.flipper.SetSilent(true)
		b.wait(8 * time.Second) // 2s until the next check, 5s for its answer, 1s for the goodbye
		tab.mustHaveProblem("not_answering")
		tab.mustPassThrough("searching not_answering", "connecting not_answering")
		b.wait(time.Minute)
		b.flipper.SetSilent(false)
		b.wait(10 * time.Second)
		tab.mustBeReady()
	})
}

// openFromMenu presses OK twice. The first click opens the menu, the second an app.
func (b *bench) openFromMenu(tab *viewer) {
	for range 2 {
		tab.Key(flipperpb.InputKey_OK, true)
		b.wait(100 * time.Millisecond)
		tab.Key(flipperpb.InputKey_OK, false)
		b.wait(100 * time.Millisecond)
	}
}

// Until the app has loaded, the Flipper does not say whether one is open. That
// does not mean that the connection is lost.
func TestAppFromTheMenuLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.mustPassThrough("connecting", "ready")
		b.flipper.SetLoadTime(14 * time.Second)
		b.openFromMenu(tab)
		b.wait(14 * time.Second)
		tab.mustPassThrough("ready")
		tab.mustHaveApp(true, "")
	})
}

// Keys that wait behind an answer that the Flipper holds back would reach a screen
// that nobody has seen yet, here the app that has loaded meanwhile.
func TestKeysStopWhileTheFlipperHoldsAnAnswerBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLoadTime(5 * time.Second)
		b.openFromMenu(tab)
		b.wait(2500 * time.Millisecond) // the next check waits for the app
		tab.mustShowScreen(device.ScreenPaused)
		tab.Key(flipperpb.InputKey_DOWN, true)
		b.wait(100 * time.Millisecond)
		tab.Key(flipperpb.InputKey_DOWN, false)
		b.wait(5 * time.Second)
		tab.mustShowScreen(device.ScreenLive)
		for _, event := range b.flipper.KeyEvents() {
			if event.Key == flipperpb.InputKey_DOWN && event.Type == flipperpb.InputType_PRESS {
				t.Error("DOWN reached the Flipper after the app had loaded")
			}
		}
		tab.Key(flipperpb.InputKey_UP, true)
		b.wait(0)
		if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{flipperpb.InputKey_UP}) {
			t.Errorf("the Flipper takes %v for pressed, want UP, because keys work again", got)
		}
	})
}

// Keys from a tab can close the app and open another, faster than the next check.
func TestKeysMakeTheNameOfTheOpenAppUncertain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustHaveApp(true, "NFC")
		tab.Key(flipperpb.InputKey_BACK, true)
		b.wait(100 * time.Millisecond)
		tab.Key(flipperpb.InputKey_BACK, false)
		b.openFromMenu(tab) // Sub-GHz
		b.wait(time.Minute)
		tab.mustHaveApp(true, "")
	})
}

// Only an app that loads makes the Flipper hold its answer back.
func TestAppThatLoadsMayBeAnotherOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustHaveApp(true, "NFC")
		b.flipper.SetLoadTime(3 * time.Second)
		b.flipper.ExitApp() // on the Flipper itself, where the manager can't see it
		b.flipper.LoadApp(subGHzPath)
		b.wait(time.Minute)
		tab.mustHaveApp(true, "")
	})
}

func TestAppFromTheMenuLoadsForALongTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLoadTime(time.Minute)
		b.openFromMenu(tab)
		b.wait(50 * time.Second)
		tab.mustHaveProblem("not_answering") // nothing real takes that long
		b.wait(20 * time.Second)
		tab.mustHaveApp(true, "")
		tab.mustShowScreen(device.ScreenLive)
	})
}

func TestBatteryIsShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		mustShowBattery := func(want device.Battery) {
			t.Helper()
			if got := tab.look().state.Battery; got == nil || *got != want {
				t.Errorf("the battery is %+v, want %+v", got, want)
			}
		}
		b.wait(200 * time.Millisecond)
		mustShowBattery(device.Battery{Level: 80, State: "discharging"})
		b.wait(time.Second)
		b.flipper.SetBattery(81, "charging")
		b.wait(30 * time.Second)
		mustShowBattery(device.Battery{Level: 81, State: "charging"})
		b.flipper.SetBattery(100, "charged")
		b.wait(30 * time.Second)
		mustShowBattery(device.Battery{Level: 100, State: "charged"})
	})
}

func TestSDCardIsShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(200 * time.Millisecond)
		want := device.Storage{Total: 16_000_000_000, Free: 12_000_000_000}
		if got := tab.look().state.Storage; got == nil || *got != want {
			t.Errorf("the SD card is %+v, want %+v", got, want)
		}
	})
}

func TestAppsAreListed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(200 * time.Millisecond)
		if got, want := tab.look().state.Apps, shippedApps(); !slices.Equal(got, want) {
			t.Errorf("the list is\n\t%+v\nwant\n\t%+v", got, want)
		}
	})
}

func TestSDCardIsMissing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSDCard(false)
		tab := b.open()
		mustShowNoCard := func() {
			t.Helper()
			tab.mustShow(device.State{
				Phase:   device.Ready,
				Device:  &device.Info{Name: "Testname", Firmware: "1.5.1"},
				Battery: &device.Battery{Level: 80, State: "discharging"},
				AppsProblem: &device.Message{
					Code: "no_card",
					Text: "There is no SD card in the Flipper.",
					Next: "Insert the SD card to see your apps.",
				},
				Screen: device.ScreenLive,
			})
		}
		for range 2 {
			b.wait(90 * time.Second)
			mustShowNoCard()
			b.flipper.SetSDCard(true)
			b.wait(5 * time.Second)
			if got := tab.look().state; got.Storage == nil || len(got.Apps) != 11 || got.AppsProblem != nil {
				t.Errorf("the tab shows\n\t%s\nwant the space and the apps of the new card", stateText(got))
			}
			b.flipper.SetSDCard(false)
		}
	})
}

func TestSDCardWithoutApps(t *testing.T) {
	want := &device.Message{
		Code: "no_apps",
		Text: "The Flipper's apps are missing from the SD card.",
		Next: "Stop the manager, run the firmware update again in qFlipper, then start the manager again.",
	}
	for name, apps := range map[string][]fakeflipper.App{
		"no folder":     nil,
		"only a script": {{Path: "/ext/apps/Scripts/console.js"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.flipper.SetApps(apps)
				tab := b.open()
				b.wait(time.Minute)
				tab.mustBeReady()
				got := tab.look().state
				if got.Storage == nil || len(got.Apps) != 0 || !reflect.DeepEqual(got.AppsProblem, want) {
					t.Errorf("the tab shows\n\t%s\nwant the space on the card, no apps and the problem no_apps", stateText(got))
				}
			})
		})
	}
}

// untilAllIsRead runs a test again and again. Each time, something happens at a
// later call on the port, until the manager has read everything before that call.
func untilAllIsRead(t *testing.T, happens func(*fakeflipper.Flipper), test func(b *bench, tab *viewer)) {
	t.Helper()
	for n, done := 0, false; !done; n++ {
		atCall(t, n, happens, func(b *bench) {
			tab := b.open()
			b.wait(250 * time.Millisecond)
			if done = b.mac.callCount() <= n; !done {
				test(b, tab)
			} else if n < 100 {
				b.t.Errorf("there were only %d calls on the port, which is too few to prove anything", n)
			}
		})
	}
}

func TestSDCardIsPulledWhileReading(t *testing.T) {
	t.Parallel()
	pull := func(f *fakeflipper.Flipper) { f.SetSDCard(false) }
	untilAllIsRead(t, pull, func(b *bench, tab *viewer) {
		if problem := tab.look().state.AppsProblem; problem != nil && problem.Code != "no_card" {
			b.t.Errorf("the tab shows the problem %+v, want no_card or a part of the list", problem)
		}
		b.wait(time.Minute)
		tab.mustBeReady()
		got := tab.look().state
		if got.Storage != nil || len(got.Apps) != 0 || got.AppsProblem == nil || got.AppsProblem.Code != "no_card" {
			b.t.Errorf("the tab shows\n\t%s\nwant no space, no apps and the problem no_card", stateText(got))
		}
		if n := b.flipper.Opens(); n != 1 {
			b.t.Errorf("the port was opened %d times, want no new connection", n)
		}
	})
}

func TestFolderDisappearsWhileReading(t *testing.T) {
	t.Parallel()
	nfc := fakeflipper.App{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"}
	clean := func(f *fakeflipper.Flipper) { f.SetApps([]fakeflipper.App{nfc}) }
	untilAllIsRead(t, clean, func(b *bench, tab *viewer) {
		got := tab.look().state
		if got.Phase != device.Ready || got.AppsProblem != nil || len(got.Apps) == 0 || !slices.ContainsFunc(got.Apps, func(app device.App) bool { return app.Name == "NFC" }) {
			b.t.Errorf("the tab shows\n\t%s\nwant at least NFC and no problem, because its folder stayed", stateText(got))
		}
	})
}

// A folder that the Flipper reports without end must not fill the memory or keep
// the manager from its other work.
func TestTooManyApps(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		var apps []fakeflipper.App
		for folder := range 150 {
			for file := range 30 {
				path := fmt.Sprintf("/ext/apps/%03d/%02d.fap", folder, file)
				apps = append(apps, fakeflipper.App{Path: path, Name: path})
			}
		}
		b.flipper.SetApps(apps)
		tab := b.open()
		b.wait(time.Second)
		tab.mustBeReady()
		if n := len(tab.look().state.Apps); n != 2000 {
			t.Errorf("the list has %d apps, want the first 2000", n)
		}
	})
}

func TestTooManyFolders(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		var apps []fakeflipper.App
		for i := range 300 { // loose files are no folders, so they must not count as such
			apps = append(apps, fakeflipper.App{Path: fmt.Sprintf("/ext/apps/%03d.fap", i)})
		}
		for i := range 300 {
			apps = append(apps, fakeflipper.App{Path: fmt.Sprintf("/ext/apps/%03d/app.fap", i)})
		}
		b.flipper.SetApps(apps)
		tab := b.open()
		b.wait(time.Second)
		tab.mustBeReady()
		if n := len(tab.look().state.Apps); n != 100 {
			t.Errorf("the list has %d apps, want one from each of the first 100 folders", n)
		}
		if n := b.mac.calls; n > 1000 {
			t.Errorf("the manager used the port %d times, want it to stop after 100 folders", n)
		}
	})
}

// The file system of the card allows 255 characters. Longer names come from a
// broken Flipper.
func TestNamesThatAreTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		long := strings.Repeat("n", 251) + ".fap" // the longest name that counts
		b.flipper.SetApps([]fakeflipper.App{
			{Path: "/ext/apps/Games/" + long},
			{Path: "/ext/apps/Games/x" + long},
			{Path: "/ext/apps/" + strings.Repeat("f", 256) + "/app.fap"},
		})
		tab := b.open()
		b.wait(time.Second)
		tab.mustBeReady()
		if got := tab.look().state.Apps; len(got) != 1 || got[0].Path != "/ext/apps/Games/"+long {
			t.Errorf("the list has %d apps, want only the one whose name may be that long", len(got))
		}
	})
}

func TestBatteryCannotBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Second)
		b.flipper.SetBattery(101, "charging") // makes no sense
		b.wait(30 * time.Second)
		tab.mustBeReady()
		if got := tab.look().state.Battery; got != nil {
			t.Errorf("the battery is %+v, want nothing instead of an old value", *got)
		}
		b.flipper.SetBattery(42, "charging")
		b.wait(30 * time.Second)
		if got := tab.look().state.Battery; got == nil || got.Level != 42 {
			t.Errorf("the battery is %+v, want 42 percent", got)
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want no new connection because of the battery", n)
		}
	})
}

func TestSpaceCannotBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		isSpace := func(request *flipperpb.Main) bool { return request.GetStorageInfoRequest() != nil }
		b := start(t)
		b.hangAt(isSpace)
		tab := b.open()
		mustHaveSpace := func(want bool) {
			t.Helper()
			b.wait(time.Minute)
			tab.mustBeReady()
			if got := tab.look().state; (got.Storage != nil) != want || len(got.Apps) != 11 || got.AppsProblem != nil {
				t.Errorf("the tab shows\n\t%s\nwant the space on the card: %t, and its apps in any case", stateText(got), want)
			}
		}
		mustHaveSpace(false)
		mustHaveSpace(true)
		b.hangAt(isSpace)
		mustHaveSpace(false) // and not the old one
		mustHaveSpace(true)
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want no new connection because of the card", n)
		}
	})
}

func TestAppsCannotBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.hangAt(func(request *flipperpb.Main) bool {
			return request.GetStorageListRequest().GetPath() == "/ext/apps/NFC"
		})
		tab := b.open()
		b.wait(10 * time.Second)
		tab.mustBeReady()
		want := &device.Message{
			Code:   "apps_failed",
			Text:   "The app list couldn't be read.",
			Next:   "Refresh the list.",
			Detail: "session: the Flipper does not answer",
		}
		if got := tab.look().state; got.Storage == nil || len(got.Apps) != 0 || !reflect.DeepEqual(got.AppsProblem, want) {
			t.Errorf("the tab shows\n\t%s\nwant the space on the card, no apps and the problem apps_failed", stateText(got))
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want no new connection because of the list", n)
		}
	})
}

// Reading the list takes the Flipper a while, so it must not happen all the time.
func TestAppsAreReadOnlyOnce(t *testing.T) {
	for name, apps := range map[string][]fakeflipper.App{
		"with apps":    {{Path: nfcPath, Name: "NFC"}},
		"without apps": nil,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				b.flipper.SetApps(apps)
				b.open()
				b.wait(time.Second)
				b.onRequest(func(request *flipperpb.Main) {
					if list := request.GetStorageListRequest(); list != nil {
						t.Errorf("the manager reads %s again", list.Path)
					}
				})
				b.wait(10 * time.Minute)
			})
		})
	}
}

func TestRefreshReadsTheAppsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(10 * time.Second)
		b.flipper.SetApps([]fakeflipper.App{{Path: "/ext/apps/Games/tetris.fap", Name: "Tetris"}})
		tab.RefreshApps()
		b.wait(0)
		want := []device.App{{Path: "/ext/apps/Games/tetris.fap", Name: "Tetris", Category: "Games"}}
		if got := tab.look().state.Apps; !slices.Equal(got, want) {
			t.Errorf("the list is %+v, want the new app", got)
		}
	})
}

// A card with many apps takes a moment, and the page must be able to show that.
func TestTabsSeeThatTheAppsAreBeingRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		listing := func(request *flipperpb.Main) bool { return request.GetStorageListRequest() != nil }
		b.hangAt(listing)
		tab := b.open()
		mustBe := func(when string, loading, listed bool) {
			t.Helper()
			if got := tab.look().state; got.AppsLoading != loading || (len(got.Apps) > 0) != listed {
				t.Errorf("%s, the tab shows\n\t%s", when, stateText(got))
			}
		}
		b.wait(time.Second)
		mustBe("while the first list is being read", true, false)
		b.wait(10 * time.Second)
		mustBe("after that has failed", false, false)
		tab.RefreshApps()
		b.wait(time.Second)
		mustBe("with a list", false, true)
		b.hangAt(listing)
		tab.RefreshApps()
		b.wait(0)
		mustBe("while the list is being read again", true, true)
	})
}

func TestWakingFromSleepConnectsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		tab := b.open()
		b.wait(time.Minute)
		tab.mustPassThrough("connecting", "ready")
		b.sleep(8 * time.Hour)
		b.wait(3 * time.Second)
		tab.mustBeReady()
		tab.mustPassThrough("connecting", "ready")
		if n := b.flipper.Opens(); n != 2 {
			t.Errorf("the port was opened %d times, want a new connection after waking up", n)
		}
		for range 10 { // the Mac sets its clock now and then
			b.sleep(5 * time.Second)
			b.wait(time.Minute)
		}
		if n := b.flipper.Opens(); n != 2 {
			t.Errorf("the port was opened %d times, want no new connection because the clock was set", n)
		}
	})
}

func TestSleepingWhileConnecting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.mac.onCall = map[int]func(){3: func() { b.sleep(8 * time.Hour) }}
		tab := b.open()
		b.wait(time.Second)
		tab.mustBeReady()
		if n := b.flipper.Opens(); n != 2 {
			t.Errorf("the port was opened %d times, want a new connection after waking up", n)
		}
	})
}

func TestStoppingWhileTheFlipperTakesOneByteAtATime(t *testing.T) {
	for name, busy := range map[string]func(tab *viewer){
		"with a key down":       func(tab *viewer) { tab.Key(flipperpb.InputKey_UP, true) },
		"while an app starts":   func(tab *viewer) { tab.Launch("/ext/apps/NFC/nfc.fap") },
		"while nothing happens": func(*viewer) {},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := start(t)
				tab := b.open()
				b.wait(1100 * time.Millisecond)
				b.mac.drips.Store(true)
				busy(tab)
				b.wait(100 * time.Millisecond)
				before := time.Now()
				b.stop()
				if took := b.endedAt.Sub(before); took > 5*time.Second {
					t.Errorf("stopping took %v, want at most 5s", took)
				}
				if b.flipper.PortOpen() {
					t.Error("the port is still open")
				}
			})
		})
	}
}

func TestLockWithPIN(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.LockWithPIN() // the Flipper turns its port off then
		tab := b.open()
		b.wait(time.Hour)
		tab.mustShow(notFound)
		tab.mustPassThrough("searching not_found")
		b.flipper.UnlockPIN()
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestLockWithPINWhileReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.mustPassThrough("connecting", "ready")
		b.flipper.LockWithPIN() // the port stays, because a session uses it, but nothing answers there
		b.wait(time.Hour)
		tab.mustHaveProblem("not_answering")
		tab.mustPassThrough("searching not_answering", "connecting not_answering")
		b.flipper.UnlockPIN()
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

// The Flipper disappears while qFlipper updates it, and comes back with another
// port in between.
func TestQFlipperUpdatesTheFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetFirmware("") // the manager can do nothing with that
		tab := b.open()
		b.wait(time.Second) // between two attempts
		tab.mustHaveProblem("not_answering")
		opens := b.flipper.Opens()
		b.flipper.SetQFlipper(true)
		b.flipper.SetFirmware("1.5.1")
		for range 10 {
			b.wait(5 * time.Second)
			tab.mustHaveProblem("qflipper")
			b.flipper.Unplug()
			b.wait(5 * time.Second)
			tab.mustHaveProblem("qflipper")
			b.flipper.Plug()
		}
		if got := b.flipper.Opens(); got != opens {
			t.Errorf("the port was opened %d times while qFlipper was running", got-opens)
		}
		b.flipper.SetQFlipper(false)
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestFailedCheckWhileTheFlipperIsSilent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetSilent(true)
		tab := b.open()
		b.wait(10 * time.Second)
		b.mac.change(faults{qFlipperError: errors.New("machost: pgrep failed")})
		b.wait(time.Minute)
		tab.mustPassThrough("connecting", "connecting not_answering") // the port is open anyway
		b.flipper.SetSilent(false)
		b.wait(3 * time.Second)
		tab.mustBeReady()
	})
}

func TestNoFlipperAndAFailedCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.Unplug()
		b.mac.qFlipperError = errors.New("machost: ps failed")
		tab := b.open()
		b.wait(0)
		tab.mustShow(notFound)
	})
}
