package device_test

import (
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
)

// noMemory is what a tab hears when NFC can't get the memory that it needs.
var noMemory = message("no_memory", "The Flipper doesn't have enough working memory to open NFC.",
	"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.",
	"Preload failed, /ext/apps/NFC/nfc.fap: Not enough memory")

// NFC needs one free block of 106 KB. After hours of use the Flipper may not have
// one, and over a session it only says that the app can't start. The console says
// why.
func TestAppThatNeedsMoreMemoryThanIsFreeSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLargestBlock(100 << 10)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(noMemory)
		tab.mustLaunch(nil)
		tab.mustHaveApp(false, "")
		tab.mustShowScreen(device.ScreenLive)
		b.mustHaveStarted(nfcPath, nfcPath) // in the session, then in the console
		if !b.flipper.Streaming() {
			t.Error("the Flipper no longer sends its screen")
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want the same connection for the console", n)
		}
		b.wait(time.Minute)
		tab.mustBeReady()
	})
}

// noReason is what a tab is told to do when nobody knows why an app didn't start.
const noReason = "Restart the Flipper to free working memory: on the Flipper itself, hold Left and Back for 5 seconds. If that fails, stop the manager, update the app or the firmware, then start the manager again."

// The console is not asked about an app that takes the USB connection, which would
// end it, or about a path that it can't take. Nobody knows the reason then, and
// the advice names the likeliest one first.
func TestAppFailsToStartWithoutAReason(t *testing.T) {
	const cantStart = flipperpb.CommandStatus_ERROR_APP_CANT_START
	longPath := "/ext/apps/" + strings.Repeat("c", 190) + "/long.fap"
	for name, test := range map[string]struct {
		app  fakeflipper.App
		yes  bool   // to the question about the USB connection
		text string // what happened
	}{
		"it takes the USB connection": {fakeflipper.App{Path: remoteUSBPath, Name: "Remote", TakesUSB: true, StartError: cantStart}, true, "Remote (USB) couldn't start."},
		"its path is too long":        {fakeflipper.App{Path: longPath, Name: "Long", StartError: cantStart}, false, "Long couldn't start."},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetApps([]fakeflipper.App{test.app})
				tab.RefreshApps()
				b.wait(time.Second)
				tab.Launch(test.app.Path)
				b.wait(time.Second)
				if test.yes {
					tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Remote (USB)", TakesUSB: true}))
					tab.Answer("1", true)
					b.wait(time.Second)
				}
				tab.mustGet(message("start_failed", test.text, noReason, "session: the app cannot start"))
				b.mustHaveStarted(test.app.Path) // only in the session
				tab.mustShowScreen(device.ScreenLive)
			})
		})
	}
}

// The console leaves the largest free block 10 KB larger than a session with its
// screen does, which can be just enough.
func TestLargeAppStartsInTheConsoleWhenTheSessionLeavesTooLittleMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLargestBlock(110 << 10)
		tab.Launch(nfcPath)
		b.wait(2 * time.Second) // a second for NFC to take memory for its start
		tab.mustGet(focusRemote)
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "NFC")
		tab.mustShowScreen(device.ScreenLive)
		b.mustHaveStarted(nfcPath, nfcPath)
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC", got)
		}
		if n := b.flipper.Opens(); n != 1 || !b.flipper.Streaming() {
			t.Errorf("the port was opened %d times, streaming: %t, want the same connection, live again", n, b.flipper.Streaming())
		}
		tab.Key(flipperpb.InputKey_DOWN, true)
		b.wait(0)
		if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{flipperpb.InputKey_DOWN}) {
			t.Errorf("the Flipper takes %v for pressed, want DOWN, because the keys work again", got)
		}
	})
}

// Between the session's try and the console's, someone may open another app on the
// Flipper, or the app may go.
func TestSomethingChangesBeforeTheConsoleTries(t *testing.T) {
	for name, test := range map[string]struct {
		happens func(f *fakeflipper.Flipper)
		want    device.Event
	}{
		"another app is opened": {func(f *fakeflipper.Flipper) { f.OpenApp("Sub-GHz") },
			message("busy", "The Flipper is busy and can't open NFC now.", "Wait a moment, then try again.", "")},
		"the app is deleted": {func(f *fakeflipper.Flipper) { f.SetApps([]fakeflipper.App{{Path: subGHzPath, Name: "Sub-GHz"}}) },
			message("app_missing", "NFC is no longer on the SD card.", "Choose another app.", "")},
		"the SD card is taken out": {func(f *fakeflipper.Flipper) { f.SetSDCard(false) },
			message("no_card", "There is no SD card in the Flipper.", "Insert the SD card to see your apps.", "")},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetLargestBlock(100 << 10)
				b.atCommand(`loader open "`+nfcPath+`"`, 1, func() { test.happens(b.flipper) })
				tab.Launch(nfcPath)
				b.wait(time.Second)
				tab.mustGet(test.want)
				tab.mustLaunch(nil)
				tab.mustShowScreen(device.ScreenLive)
				b.mustHaveStarted(nfcPath, nfcPath)
			})
		})
	}
}

// The console may answer loader open with words that the manager doesn't know: a
// firmware with another loader, or the name of an app over two lines. The session
// has said that the app can't start, and the console hasn't said why. So the
// reason stays unknown.
func TestConsoleAnswersLoaderOpenStrangely(t *testing.T) {
	for name, happens := range map[string]func(f *fakeflipper.Flipper){
		"another firmware":      func(f *fakeflipper.Flipper) { f.SetFirmware("0.103.0") },
		"a name over two lines": func(f *fakeflipper.Flipper) { f.OpenApp("Two\r\nlines") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetLargestBlock(100 << 10)
				b.atCommand(`loader open "`+nfcPath+`"`, 1, func() { happens(b.flipper) })
				tab.Launch(nfcPath)
				b.wait(time.Second)
				events := tab.look().events
				if len(events) != 1 {
					t.Fatalf("the tab got %d events, want one", len(events))
				}
				const detail = "console: unexpected answer to loader open: "
				if got := events[0].Message; got == nil || got.Code != "start_failed" || got.Text != "NFC couldn't start." ||
					got.Next != noReason || !strings.HasPrefix(got.Detail, detail) {
					t.Errorf("the tab got %+v, want start_failed without a reason, with a detail that begins with %q", got, detail)
				}
				tab.mustLaunch(nil)
				tab.mustShowScreen(device.ScreenLive)
				if n := b.flipper.Opens(); n != 1 {
					t.Errorf("the port was opened %d times, want the same connection", n)
				}
			})
		})
	}
}

// interrupted is what a tab hears when the connection is lost while NFC starts.
func interrupted(detail string) device.Event {
	return message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", detail)
}

// The console waits 15 seconds for an app to load, like the session, and then
// gives up on the Flipper.
func TestFlipperFallsSilentAtLoaderOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLargestBlock(100 << 10)
		var typed atomic.Int64 // when the command went to the Flipper
		b.atCommand(`loader open "`+nfcPath+`"`, 1, func() {
			typed.Store(time.Now().UnixNano())
			b.flipper.SetSilent(true)
		})
		tab.Launch(nfcPath)
		b.wait(time.Second)
		b.wait(time.Until(time.Unix(0, typed.Load()).Add(15*time.Second - time.Millisecond)))
		tab.mustGet()
		tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepStarting})
		tab.mustShowScreen(device.ScreenPaused)
		b.wait(1100 * time.Millisecond) // up to a second for the goodbye
		tab.mustHaveProblem("not_answering")
		tab.mustGet(interrupted("console: the Flipper shows no prompt"))
		b.flipper.SetSilent(false)
		b.wait(time.Minute)
		tab.mustBeReady()
		b.mustHaveStarted(nfcPath, nfcPath) // a silent Flipper still reads
	})
}

func TestCableIsPulledAtLoaderOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLargestBlock(100 << 10)
		b.atCommand(`loader open "`+nfcPath+`"`, 1, func() { b.flipper.Unplug() })
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(interrupted("usb: port is gone"))
		tab.mustShow(notFound)
	})
}

// Hours can pass while an app fails to load, and nobody waits for it then.
func TestSleepingBeforeTheConsoleTries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetLargestBlock(100 << 10)
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetAppStartRequest() != nil {
				b.sleep(8 * time.Hour)
				b.onRequest(nil)
			}
		})
		tab.Launch(nfcPath)
		b.wait(10 * time.Second)
		b.mustHaveStarted(nfcPath) // only in the session
		tab.mustGet(interrupted("device: the Mac was asleep"))
		tab.mustBeReady()
	})
}

// The keys stay paused from the session's try to the end of the console's: no key
// event goes to the Flipper, and the tab doesn't see the screen live in between.
// The step can show starting a moment before the keys pause, and the screen goes
// live a moment before the launch ends.
func TestKeysStayPausedThroughBothTries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps([]fakeflipper.App{{Path: nfcPath, Name: "NFC", Memory: 106 << 10, StartTakes: time.Second}})
		b.flipper.SetLargestBlock(110 << 10)
		var loading atomic.Bool // from the start in the session until the next session
		var keys atomic.Int32   // key events meanwhile
		b.onRequest(func(request *flipperpb.Main) {
			switch {
			case request.GetAppStartRequest() != nil:
				loading.Store(true)
			case request.GetGuiSendInputEventRequest() != nil && loading.Load():
				keys.Add(1)
			}
		})
		b.atCommand("start_rpc_session", 1, func() { loading.Store(false) })
		since, launched := len(tab.look().states), time.Now()
		tab.Launch(nfcPath)
		for range 8 {
			b.wait(500 * time.Millisecond)
			tab.Key(flipperpb.InputKey_OK, true)
			tab.Key(flipperpb.InputKey_OK, false)
		}
		tab.mustGet(focusRemote)
		b.mustHaveStarted(nfcPath, nfcPath)
		if n := keys.Load(); n != 0 {
			t.Errorf("%d key events went to the Flipper while NFC loaded, want none", n)
		}
		paused, live := false, false
		for _, seen := range tab.look().states[since:] {
			state := seen.State
			switch {
			case state.Launch == nil && paused:
				return // the launch is over
			case state.Launch == nil:
			case state.Screen == device.ScreenPaused && live:
				t.Errorf("%v after the click the screen was live and is paused again, want it paused from the first try to the end of the second",
					seen.at.Sub(launched))
			case state.Screen == device.ScreenPaused && state.Launch.Step == device.StepStarting:
				paused = true
			case paused:
				live = true
			}
		}
		t.Error("the tab never showed that NFC starts with the screen paused, and then the end of the launch")
	})
}

// leftTooLittle is what a tab hears when NFC opened in the console, but left less
// free memory than the live screen needs.
func leftTooLittle(free, largest int) device.Event {
	return message("no_memory", "The Flipper doesn't have enough working memory to open NFC.",
		"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.",
		"With the app open, the Flipper had "+strconv.Itoa(free)+" bytes free, and its largest free block was "+strconv.Itoa(largest)+
			" bytes. The live screen needs at least 24576 bytes free and a block of 4096 bytes.")
}

// stillOpen is what a tab hears when NFC left too little memory and the manager
// couldn't close it again.
func stillOpen(free, largest int) device.Event {
	event := leftTooLittle(free, largest)
	event.Message.Detail += " The manager couldn't close the app again, so it may still be open."
	return event
}

// NFC holds 106 KB once open. The console can open it with a largest free block
// 10 KB smaller than a session needs, and when the session comes back, its memory
// may be missing. Then firmware 1.5.1 restarts the Flipper. So the manager asks how
// much is left, and closes the app again if that is too little.
func TestAppThatLeavesTooLittleMemoryIsClosedAgain(t *testing.T) {
	for name, test := range map[string]struct {
		free, largest int // with NFC open
	}{
		"too little in all":    {24575, 6 << 10},
		"too small a block":    {44 << 10, 4095},
		"too little of either": {0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetFreeHeap(106<<10 + test.free)
				b.flipper.SetLargestBlock(106<<10 + test.largest)
				tab.Launch(nfcPath)
				b.wait(2 * time.Second)
				tab.mustGet(leftTooLittle(test.free, test.largest))
				tab.mustLaunch(nil)
				tab.mustHaveApp(false, "")
				tab.mustShowScreen(device.ScreenLive)
				b.mustHaveStarted(nfcPath, nfcPath) // in the session, then in the console
				if got := b.flipper.OpenAppName(); got != "" {
					t.Errorf("the open app is %q, want none", got)
				}
				if n := b.flipper.Opens(); n != 1 || !b.flipper.Streaming() {
					t.Errorf("the port was opened %d times, streaming: %t, want the same connection, live again", n, b.flipper.Streaming())
				}
				b.wait(time.Minute)
				tab.mustBeReady()
			})
		})
	}
}

// loader open answers as soon as the app runs, but the app goes on taking memory
// for its start in its own thread for a moment. The manager asks how much is left
// only after that.
func TestMemoryIsCheckedOnceTheAppHasStarted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetFreeHeap(106<<10 + 30<<10) // 30 KB with NFC open
		b.flipper.SetLargestBlock(106<<10 + 9<<10)
		b.atCommand(`loader open "`+nfcPath+`"`, 1, func() {
			time.AfterFunc(900*time.Millisecond, func() { // NFC takes 8 KB for its start
				b.flipper.SetFreeHeap(106<<10 + 22<<10)
				b.flipper.SetLargestBlock(106<<10 + 1<<10)
			})
		})
		tab.Launch(nfcPath)
		b.wait(3 * time.Second)
		tab.mustGet(leftTooLittle(22<<10, 1<<10))
		if got := b.flipper.OpenAppName(); got != "" {
			t.Errorf("the open app is %q, want none", got)
		}
	})
}

// The manager can be stopped while it gives the app that moment.
func TestStoppingWhileTheAppTakesMemoryForItsStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetFreeHeap(126 << 10)
		b.flipper.SetLargestBlock(112 << 10)
		var stopped atomic.Int64 // when the manager was told to stop
		b.atCommand(`loader open "`+nfcPath+`"`, 1, func() {
			time.AfterFunc(500*time.Millisecond, func() {
				stopped.Store(time.Now().UnixNano())
				b.cancel()
			})
		})
		tab.Launch(nfcPath)
		b.wait(time.Second)
		b.stop()
		if took := b.endedAt.Sub(time.Unix(0, stopped.Load())); stopped.Load() == 0 || took != 0 {
			t.Errorf("stopping took %v, want no wait", took)
		}
		if b.flipper.PortOpen() {
			t.Error("the port is still open")
		}
	})
}

// The detail names the numbers that the Flipper gave, as it gave them.
func TestDetailOfTooLittleMemoryShowsTheNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetFreeHeap(126 << 10)
		b.flipper.SetLargestBlock(112 << 10)
		tab.Launch(nfcPath)
		b.wait(2 * time.Second)
		tab.mustGet(message("no_memory", "The Flipper doesn't have enough working memory to open NFC.",
			"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.",
			"With the app open, the Flipper had 20480 bytes free, and its largest free block was 6144 bytes. The live screen needs at least 24576 bytes free and a block of 4096 bytes."))
	})
}

// Exactly at both limits the app stays open.
func TestAppThatLeavesJustEnoughMemoryStaysOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetFreeHeap(106<<10 + 24576)
		b.flipper.SetLargestBlock(106<<10 + 4096)
		tab.Launch(nfcPath)
		b.wait(2 * time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		b.mustHaveStarted(nfcPath, nfcPath)
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC", got)
		}
	})
}

// Other firmware may answer free in other words. Then the manager knows no more
// than before it asked, and goes on as it did before.
func TestFreeMemoryThatCantBeReadLeavesTheAppOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetFreeHeap(107 << 10) // 1 KB with NFC open
		b.flipper.SetLargestBlock(107 << 10)
		b.rewrite("free", lowerCase)
		tab.Launch(nfcPath)
		b.wait(2 * time.Second)
		tab.mustGet(focusRemote)
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "NFC")
		tab.mustShowScreen(device.ScreenLive)
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC", got)
		}
	})
}

// If the app doesn't close, the session comes back all the same, and the Flipper
// may restart. The message is the same, and a restart is what it advises. Only
// the detail says that the app may still be open, which the live screen shows.
func TestAppThatDoesNotCloseAgainStillEndsWithTooLittleMemory(t *testing.T) {
	nfc := fakeflipper.App{Path: nfcPath, Name: "NFC", Memory: 106 << 10}
	manual, slow := nfc, nfc
	manual.Manual, slow.CloseTakes = true, 10*time.Second
	for name, test := range map[string]struct {
		app         fakeflipper.App
		unknownInfo bool // the console doesn't understand the answer to loader info
	}{
		"it has to be closed on the Flipper": {app: manual},
		"it takes longer than 5 seconds":     {app: slow},
		"loader info gets a strange answer":  {app: nfc, unknownInfo: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetApps([]fakeflipper.App{test.app})
				tab.RefreshApps()
				b.wait(time.Second)
				b.flipper.SetFreeHeap(126 << 10)
				b.flipper.SetLargestBlock(112 << 10)
				if test.unknownInfo {
					b.rewrite("loader info", lowerCase)
				}
				tab.Launch(nfcPath)
				b.wait(7 * time.Second)
				tab.mustGet(stillOpen(20<<10, 6<<10))
				tab.mustLaunch(nil)
				tab.mustShowScreen(device.ScreenLive)
				if got := b.flipper.OpenAppName(); got != "NFC" {
					t.Errorf("the open app is %q, want NFC still", got)
				}
				if n := b.flipper.Opens(); n != 1 || !b.flipper.Streaming() {
					t.Errorf("the port was opened %d times, streaming: %t, want the same connection, live again", n, b.flipper.Streaming())
				}
			})
		})
	}
}

// While the manager asks for free memory and closes the app, the Flipper can fall
// silent or the cable can be pulled, as at every other moment of a launch.
func TestConnectionIsLostWhileTheAppIsClosedAgain(t *testing.T) {
	for _, at := range []struct {
		command string
		n       int // the n-th time from the click on
	}{
		{"free", 1},
		{"loader info", 1}, // which app is open
		{"loader close", 1},
		{"loader info", 2}, // whether it has gone
	} {
		t.Run(at.command+" "+strconv.Itoa(at.n)+" silent", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetFreeHeap(126 << 10)
				b.flipper.SetLargestBlock(112 << 10)
				b.atCommand(at.command, at.n, func() { b.flipper.SetSilent(true) })
				tab.Launch(nfcPath)
				b.wait(2 * time.Second)
				tab.mustGet()
				b.wait(6 * time.Second) // 5 for the answer, up to 1 for the goodbye
				tab.mustGet(interrupted("console: the Flipper shows no prompt"))
				tab.mustHaveProblem("not_answering")
				b.flipper.SetSilent(false)
				b.wait(time.Minute)
				tab.mustBeLive() // NFC may still be open
			})
		})
		t.Run(at.command+" "+strconv.Itoa(at.n)+" unplugged", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetFreeHeap(126 << 10)
				b.flipper.SetLargestBlock(112 << 10)
				b.atCommand(at.command, at.n, b.flipper.Unplug)
				tab.Launch(nfcPath)
				b.wait(2 * time.Second)
				tab.mustGet(interrupted("usb: port is gone"))
				tab.mustShow(notFound)
			})
		})
	}
}

// Someone can open another app on the Flipper while memory is low: just as the
// console types loader open, which the loader then refuses, or after NFC has
// opened, just before the manager closes it again. The manager closes only the
// app that the console has opened. Nobody agreed to close another one.
func TestOnlyTheAppThatTheConsoleOpenedIsClosedAgain(t *testing.T) {
	for name, test := range map[string]struct {
		free, largest int    // while no app is open
		command       string // just before the Flipper gets it, someone opens Sub-GHz
		want          device.Event
	}{
		"at loader open": {20 << 10, 100 << 10, `loader open "` + nfcPath + `"`,
			message("busy", "The Flipper is busy and can't open NFC now.", "Wait a moment, then try again.", "")},
		"before the close": {126 << 10, 112 << 10, "loader info", leftTooLittle(20<<10, 6<<10)},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetFreeHeap(test.free) // Sub-GHz takes no memory in the made-up Flipper
				b.flipper.SetLargestBlock(test.largest)
				b.atCommand(test.command, 1, func() { b.flipper.OpenApp("Sub-GHz") })
				tab.Launch(nfcPath)
				b.wait(10 * time.Second)
				tab.mustGet(test.want)
				tab.mustBeLive()
				if got := b.flipper.OpenAppName(); got != "Sub-GHz" {
					t.Errorf("the open app is %q, want Sub-GHz, which nobody agreed to close", got)
				}
			})
		})
	}
}

// After hours of sleep, another app may be open. The manager doesn't close it.
func TestSleepingBeforeTheAppIsClosedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetFreeHeap(126 << 10)
		b.flipper.SetLargestBlock(112 << 10)
		b.atCommand("free", 1, func() { b.sleep(8 * time.Hour) })
		tab.Launch(nfcPath)
		b.wait(10 * time.Second)
		tab.mustGet(interrupted("device: the Mac was asleep"))
		tab.mustBeLive()
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC still", got)
		}
	})
}
