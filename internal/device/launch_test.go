package device_test

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
)

func TestLaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetApps([]fakeflipper.App{{Path: nfcPath, Name: "NFC", StartTakes: 2 * time.Second}})
		tab, other := b.open(), b.open()
		b.wait(time.Second)
		tab.Launch(nfcPath)
		b.wait(1900 * time.Millisecond)
		starting := &device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepStarting}
		tab.mustLaunch(starting)
		other.mustLaunch(starting)
		tab.mustGet()
		b.wait(100 * time.Millisecond)
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "NFC")
		tab.mustGet(focusRemote)
		other.mustGet()
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC", got)
		}
	})
}

func TestLaunchWhileLocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetKeypadLock(true)
		tab.Launch(nfcPath)
		b.wait(0)
		tab.mustLaunch(nil)
		tab.mustGet(message("locked", "The Flipper is locked.", "Press Back three times quickly on the live screen, then open NFC again.", ""))
		b.mustHaveStarted()
		if !tab.look().state.Locked {
			t.Error("the tab does not show the lock")
		}
	})
}

func TestLaunchAsksBeforeItClosesAnApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		other := b.open()
		b.flipper.OpenApp("Sub-GHz")
		tab.Launch(nfcPath)
		b.wait(100 * time.Millisecond) // the console takes 200ms
		tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepChecking})
		if got := tab.look().state.Screen; got != device.ScreenPaused {
			t.Errorf("the screen is %s while the manager uses the console, want paused", got)
		}
		b.wait(100 * time.Millisecond)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: "Sub-GHz"}))
		other.mustGet()
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "Sub-GHz")
		if got := tab.look().state.Screen; got != device.ScreenLive {
			t.Errorf("the screen is %s while the question waits, want live", got)
		}
		b.wait(time.Minute)
		tab.mustHaveApp(true, "Sub-GHz")
		if got := b.flipper.OpenAppName(); got != "Sub-GHz" {
			t.Errorf("the open app is %q, want Sub-GHz as before, because nobody said yes", got)
		}
		b.mustHaveStarted()
		if !b.flipper.Streaming() {
			t.Error("the Flipper no longer sends its screen")
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want the same connection for the console", n)
		}
	})
}

func TestLaunchOfTheOpenApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("NFC")
		tab.Launch(nfcPath)
		b.wait(200 * time.Millisecond)
		tab.mustGet(focusRemote)
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "NFC")
		b.mustHaveStarted()
		if got := b.flipper.OpenAppName(); got != "NFC" {
			t.Errorf("the open app is %q, want NFC as before", got)
		}
	})
}

func TestOpenAppClosesBeforeItIsNamed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("Sub-GHz")
		b.atCommand("loader info", 1, b.flipper.ExitApp)
		tab.Launch(nfcPath)
		b.wait(200 * time.Millisecond)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		b.mustHaveStarted(nfcPath)
	})
}

// asked launches NFC while Sub-GHz is open, and waits for question 1.
func asked(t *testing.T) (*bench, *viewer) {
	t.Helper()
	b, tab := ready(t)
	b.flipper.OpenApp("Sub-GHz")
	tab.Launch(nfcPath)
	b.wait(200 * time.Millisecond)
	tab.mustGet(confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: "Sub-GHz"}))
	return b, tab
}

func TestYesClosesTheAppAndStartsTheOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		tab.Answer("1", true)
		b.wait(100 * time.Millisecond) // the console takes 200ms
		tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepClosing})
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "NFC")
		b.mustHaveStarted(nfcPath)
		if got := tab.look().state.Screen; got != device.ScreenLive {
			t.Errorf("the screen is %s, want live", got)
		}
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want the same connection", n)
		}
	})
}

func TestYesDoesNotCountForAnotherApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.flipper.OpenApp("Infrared")
		tab.Answer("1", true)
		b.wait(time.Second)
		if got := b.flipper.OpenAppName(); got != "Infrared" {
			t.Errorf("the open app is %q, want Infrared, because nobody agreed to close it", got)
		}
		b.mustHaveStarted()
		tab.mustGet(confirm(device.Confirm{ID: "2", Target: "NFC", CloseApp: true, OpenName: "Infrared"}))
		tab.mustLaunch(nil)
		tab.mustHaveApp(true, "Infrared")

		tab.Answer("1", true) // late
		b.wait(time.Second)
		b.mustHaveStarted()

		tab.Answer("2", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		b.mustHaveStarted(nfcPath)
	})
}

func TestOpenAppIsClosedOnTheFlipperDuringTheQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.flipper.ExitApp()
		b.wait(2 * time.Second)
		tab.mustHaveApp(false, "")
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		b.mustHaveStarted(nfcPath)
	})
}

// With CloseTakes, an app stays open for a while after loader close.
func closingSlowly(takes time.Duration) []fakeflipper.App {
	return []fakeflipper.App{
		{Path: subGHzPath, Name: "Sub-GHz", CloseTakes: takes},
		{Path: nfcPath, Name: "NFC"},
	}
}

func TestAppClosesSlowly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.flipper.SetApps(closingSlowly(4900 * time.Millisecond))
		b.flipper.OpenApp("Sub-GHz")
		tab.Answer("1", true)
		b.wait(5 * time.Second)
		tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepClosing})
		b.mustHaveStarted()
		b.wait(500 * time.Millisecond)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		b.mustHaveStarted(nfcPath)
	})
}

func TestAppCannotBeClosed(t *testing.T) {
	for name, test := range map[string]struct {
		app  fakeflipper.App
		ends time.Duration // when the manager gives up
	}{
		"only by hand": {fakeflipper.App{Path: subGHzPath, Name: "Sub-GHz", Manual: true}, 200 * time.Millisecond},
		"never":        {fakeflipper.App{Path: subGHzPath, Name: "Sub-GHz", CloseTakes: time.Hour}, 5200 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := asked(t)
				b.flipper.SetApps([]fakeflipper.App{test.app, {Path: nfcPath, Name: "NFC"}})
				b.flipper.OpenApp("Sub-GHz")
				tab.Answer("1", true)
				b.wait(test.ends - time.Millisecond)
				tab.mustGet()
				b.wait(201 * time.Millisecond) // the console can end a look later
				tab.mustGet(message("cannot_close", "Sub-GHz can't be closed from here.", "Press Back on the live screen until it closes.", ""))
				tab.mustLaunch(nil)
				tab.mustHaveApp(true, "Sub-GHz")
				tab.mustShowScreen(device.ScreenLive)

				b.flipper.ExitApp()
				b.wait(time.Minute)
				b.mustHaveStarted() // never later
			})
		})
	}
}

func TestAppThatTakesUSB(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.Launch(remoteUSBPath)
		b.wait(time.Minute)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Remote (USB)", TakesUSB: true}))
		tab.mustLaunch(nil)
		b.mustHaveStarted()
	})
}

// While no app is open, the Flipper may lock itself during the question. An app
// that started then would run hidden behind the lock screen.
func TestYesToTheUSBAppAfterTheFlipperLocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.Launch(remoteUSBPath)
		b.wait(time.Second)
		b.flipper.SetKeypadLock(true)
		b.wait(10 * time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Remote (USB)", TakesUSB: true}),
			message("locked", "The Flipper is locked.", "Press Back three times quickly on the live screen, then open Remote (USB) again.", ""))
		b.mustHaveStarted()
	})
}

// The one way that both closes an app and takes the USB connection.
func TestUSBAppWhileAnotherAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("Sub-GHz")
		tab.Launch(remoteUSBPath)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Remote (USB)", CloseApp: true, OpenName: "Sub-GHz", TakesUSB: true}))
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveProblem("usb_taken")
		b.mustHaveStarted(remoteUSBPath)
	})
}

// Without an answer nobody knows whether the Flipper is locked.
func TestLockCheckWithoutAnAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.hangAt(func(request *flipperpb.Main) bool { return request.GetDesktopIsLockedRequest() != nil })
		tab.Launch(nfcPath)
		b.wait(5100 * time.Millisecond)
		tab.mustHaveProblem("not_answering")
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening NFC.",
			"If NFC isn't open when the Flipper is back, open it again.", "session: the Flipper does not answer"))
		b.mustHaveStarted()
	})
}

func TestUSBIsTakenUntilTheAppIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.Launch(remoteUSBPath)
		b.wait(0)
		tab.Answer("1", true)
		b.wait(0) // there is nothing to close, so nothing to use the console for
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Remote (USB)", TakesUSB: true}), focusRemote)
		b.mustHaveStarted(remoteUSBPath)
		b.wait(time.Minute)
		taken := device.State{
			Phase: device.Searching,
			Problem: &device.Message{
				Code: "usb_taken",
				Text: "Remote (USB) is open on the Flipper and uses the USB connection.",
				Next: "Close it on the Flipper and this page will connect by itself.",
			},
			Screen: device.ScreenOff,
		}
		tab.mustShow(taken)
		tab.mustPassThrough("connecting", "ready", "searching usb_taken") // never not_found

		b.flipper.ExitApp()
		b.wait(3 * time.Second)
		tab.mustBeReady()
		b.flipper.Unplug()
		b.wait(0)
		tab.mustShow(notFound) // the app has nothing to do with it any more
	})
}

// startFails makes every start of NFC fail.
func startFails() []fakeflipper.App {
	return []fakeflipper.App{
		{Path: subGHzPath, Name: "Sub-GHz"},
		{Path: nfcPath, Name: "NFC", StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START},
	}
}

// brokenFile is what a tab hears when the loader can't use NFC's file.
var brokenFile = message("start_failed", "NFC couldn't start.", "It may not match your firmware. Stop the manager, update the app, then start the manager again.",
	"Preload failed, /ext/apps/NFC/nfc.fap: Invalid file")

// The session only says that the app can't start. The console says why.
func TestAppFailsToStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps(startFails())
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(brokenFile)
		tab.mustLaunch(nil)
		tab.mustHaveApp(false, "")
		b.mustHaveStarted(nfcPath, nfcPath)
		b.wait(time.Minute)
		tab.mustBeReady()
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want no new connection because of the app", n)
		}
	})
}

func TestAppFailsToStartAfterAnotherWasClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.flipper.SetApps(startFails())
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(message("start_failed", "NFC couldn't start. Sub-GHz was closed.", "It may not match your firmware. Stop the manager, update the app, then start the manager again.",
			"Preload failed, /ext/apps/NFC/nfc.fap: Invalid file"))
		tab.mustHaveApp(false, "")
	})
}

// In the console, both remotes are called Remote. It can only be the one for
// Bluetooth, because the other one takes the port away.
// Whatever ends the launch, a person who agreed to close an app learns that it was
// closed, because work may have been lost there.
func TestEndOfALaunchSaysThatTheAppWasClosed(t *testing.T) {
	for name, test := range map[string]struct {
		meanwhile func(*fakeflipper.Flipper)
		want      device.Event
	}{
		"the SD card is pulled out": {
			func(f *fakeflipper.Flipper) { f.SetSDCard(false) },
			message("no_card", "There is no SD card in the Flipper. Sub-GHz was closed.", "Insert the SD card to see your apps.", ""),
		},
		"the app is deleted": {
			func(f *fakeflipper.Flipper) { f.SetApps([]fakeflipper.App{{Path: subGHzPath, Name: "Sub-GHz"}}) },
			message("app_missing", "NFC is no longer on the SD card. Sub-GHz was closed.", "Choose another app.", ""),
		},
		"too little memory is left": {
			func(f *fakeflipper.Flipper) { f.SetLargestBlock(100 << 10) },
			message("no_memory", "The Flipper doesn't have enough working memory to open NFC. Sub-GHz was closed.",
				"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.", "Preload failed, /ext/apps/NFC/nfc.fap: Not enough memory"),
		},
		"the app leaves too little memory": {
			func(f *fakeflipper.Flipper) { f.SetFreeHeap(126 << 10); f.SetLargestBlock(112 << 10) },
			message("no_memory", "The Flipper doesn't have enough working memory to open NFC. Sub-GHz was closed.",
				"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.",
				"With the app open, the Flipper had 20480 bytes free, and its largest free block was 6144 bytes. The live screen needs at least 24576 bytes free and a block of 4096 bytes."),
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.OpenApp("Sub-GHz")
				tab.Launch(nfcPath)
				b.wait(time.Second)
				test.meanwhile(b.flipper)
				tab.Answer("1", true)
				b.wait(2 * time.Second)
				tab.mustGet(confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: "Sub-GHz"}), test.want)
			})
		})
	}
}

// Names made from file names can be the same for two apps. The console can't
// tell which of them is open then.
func TestAppOfTheSameNameIsNotTakenForTheOpenOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetApps([]fakeflipper.App{{Path: nfcPath, Name: "NFC"}, {Path: "/ext/apps/Tools/nfc.fap", Name: "Nfc"}})
		tab := b.open()
		b.wait(time.Second)
		b.flipper.OpenApp(nfcPath)
		tab.Launch("/ext/apps/Tools/nfc.fap")
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Nfc", CloseApp: true, OpenName: "NFC"}))
	})
}

// Another app that opens while the first one closes is asked about at once.
func TestAnotherAppOpensWhileTheFirstCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.atCommand("loader info", 2, func() { b.flipper.OpenApp("Infrared") })
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "2", Target: "NFC", CloseApp: true, OpenName: "Infrared"}))
	})
}

// A console that falls silent is noticed within 5 seconds, as anywhere else.
func TestConsoleFallsSilentDuringALaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("Sub-GHz")
		b.atCommand("loader info", 1, func() { b.flipper.SetSilent(true) })
		tab.Launch(nfcPath)
		b.wait(5300 * time.Millisecond)
		tab.mustHaveProblem("not_answering")
	})
}

func TestBluetoothRemoteIsNamed(t *testing.T) {
	const path = "/ext/apps/Bluetooth/hid_ble.fap"
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp(path)
		tab.Launch(path)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "Remote (Bluetooth)")

		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: "Remote (Bluetooth)"}))
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		b.mustHaveStarted(nfcPath)
	})
}

// Names from the Flipper are untrusted. People see the first 100 characters.
func TestNamesThatDifferOnlyAtTheEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		long := strings.Repeat("n", 100)
		b, tab := ready(t)
		b.flipper.OpenApp(long + "1")
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: long}))
		tab.mustHaveApp(true, long)

		b.flipper.OpenApp(long + "2")
		tab.Answer("1", true)
		b.wait(time.Second)
		if got := b.flipper.OpenAppName(); got != long+"2" {
			t.Errorf("the open app is %q, want the second one as before, because the question was about the first", got)
		}
		tab.mustGet(confirm(device.Confirm{ID: "2", Target: "NFC", CloseApp: true, OpenName: long}))
		tab.Answer("2", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
	})
}

func TestOpenAppWithoutAName(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps(startFails())
		b.flipper.OpenApp("")
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: ""}))
		tab.mustHaveApp(true, "")
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(message("start_failed", "NFC couldn't start. The open app was closed.", "It may not match your firmware. Stop the manager, update the app, then start the manager again.",
			"Preload failed, /ext/apps/NFC/nfc.fap: Invalid file"))
	})
}

func TestAppIsMissing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps([]fakeflipper.App{{Path: subGHzPath, Name: "Sub-GHz"}})
		tab.Launch(nfcPath)
		b.wait(0)
		tab.mustGet(message("app_missing", "NFC is no longer on the SD card.", "Choose another app.", ""))
		tab.mustLaunch(nil)
		if got := tab.look().state.Apps; len(got) != 1 || got[0].Name != "Sub-GHz" {
			t.Errorf("the list is %+v, want only Sub-GHz, because that is what is left", got)
		}
	})
}

func TestCableIsPulledWhileLookingForAMissingApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps(nil)
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetStorageInfoRequest() != nil { // is the app gone, or the whole card?
				b.flipper.Unplug()
			}
		})
		tab.Launch(nfcPath)
		b.wait(0)
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", "usb: port is gone"))
		tab.mustShow(notFound)
	})
}

func TestLaunchWithoutACard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetSDCard(false) // the next look at the card is up to a minute away
		tab.Launch(nfcPath)
		b.wait(0)
		tab.mustGet(message("no_card", "There is no SD card in the Flipper.", "Insert the SD card to see your apps.", ""))
		tab.mustLaunch(nil)
		if got := tab.look().state; len(got.Apps) != 0 || got.Storage != nil || got.AppsProblem == nil || got.AppsProblem.Code != "no_card" {
			t.Errorf("the tab shows\n\t%s\nwant no apps, because the card is gone", stateText(got))
		}
	})
}

// startingSlowly returns an app that loads for this long. Meanwhile the Flipper
// answers nothing.
func startingSlowly(takes time.Duration) []fakeflipper.App {
	return []fakeflipper.App{{Path: nfcPath, Name: "NFC", StartTakes: takes}}
}

func TestAppLoadsForALongTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps(startingSlowly(14 * time.Second))
		tab.Launch(nfcPath)
		b.wait(13 * time.Second)
		tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepStarting})
		tab.mustShowScreen(device.ScreenPaused) // so that nobody presses keys, which are off
		tab.mustGet()
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		tab.mustShowScreen(device.ScreenLive)
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want the same connection", n)
		}
	})
}

func TestAppLoadsForTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps(startingSlowly(20 * time.Second))
		tab.Launch(nfcPath)
		b.wait(14 * time.Second)
		tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepStarting})
		b.wait(2*time.Second + 100*time.Millisecond) // up to a second for the goodbye
		tab.mustHaveProblem("not_answering")
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", "session: the Flipper does not answer"))
		b.wait(10 * time.Second)
		if got := tab.look().state; got.Phase != device.Ready || !got.AppOpen {
			t.Errorf("the tab shows\n\t%s\nwant it ready, with the app that has loaded in the end", stateText(got))
		}
	})
}

// launchNFC launches NFC while Sub-GHz is open, says yes to the question after a
// second, and takes 3 seconds in all.
func launchNFC(b *bench, tab *viewer) {
	b.flipper.SetApps(closingSlowly(500 * time.Millisecond))
	b.flipper.OpenApp("Sub-GHz")
	tab.Launch(nfcPath)
	b.wait(time.Second)
	tab.Answer("1", true)
	b.wait(2 * time.Second)
}

// launchIntoLowMemory launches NFC, which leaves too little memory for the session:
// the session can't start it, the console can, and the manager closes it again. It
// takes 3 seconds in all.
func launchIntoLowMemory(b *bench, tab *viewer) {
	b.flipper.SetFreeHeap(126 << 10)
	b.flipper.SetLargestBlock(112 << 10)
	tab.Launch(nfcPath)
	b.wait(3 * time.Second)
}

// duringALaunch runs launchNFC and launchIntoLowMemory again and again. Each time,
// something happens at a later call on the port, until the launch is over before
// that call.
func duringALaunch(t *testing.T, happens func(b *bench), test func(b *bench, tab *viewer)) {
	t.Helper()
	for name, launch := range map[string]struct {
		run  func(b *bench, tab *viewer)
		want []device.Event // when nothing happens
	}{
		"after a yes":     {launchNFC, []device.Event{confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: "Sub-GHz"}), focusRemote}},
		"into low memory": {launchIntoLowMemory, []device.Event{leftTooLittle(20<<10, 6<<10)}},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				before := b.mac.callCount()
				launch.run(b, tab)
				tab.mustGet(launch.want...)
				calls = b.mac.callCount() - before
			})
			for n := range calls {
				synctest.Test(t, func(t *testing.T) {
					b, tab := ready(t)
					t.Cleanup(func() {
						if t.Failed() {
							t.Logf("this happened at call %d of %d on the port", n, calls)
						}
					})
					var happened atomic.Bool
					b.mac.mu.Lock()
					b.mac.onCall = map[int]func(){b.mac.calls + n: func() {
						happened.Store(true)
						happens(b)
					}}
					b.mac.mu.Unlock()
					launch.run(b, tab)
					if happened.Load() { // the Flipper's answers come in more pieces at times
						test(b, tab)
					}
				})
			}
		})
	}
}

// mustHaveEnded checks that a launch by duringALaunch is over, and that its tab
// knows how it ended.
func (v *viewer) mustHaveEnded() {
	v.t.Helper()
	v.mustLaunch(nil)
	var got []string
	v.mu.Lock()
	for _, event := range v.seen.events {
		text := string(event.Type)
		if event.Message != nil {
			text = event.Message.Code
		}
		got = append(got, text)
	}
	v.seen.events = nil
	v.mu.Unlock()
	switch strings.Join(got, ", ") {
	case "launch_interrupted", "confirm, confirm_closed", "confirm, launch_interrupted", "confirm, focus_remote", "no_memory":
	default:
		v.t.Errorf("the tab got the events %q, want one that says how the launch ended", got)
	}
}

func TestCableIsPulledDuringALaunch(t *testing.T) {
	t.Parallel()
	pull := func(b *bench) { b.flipper.Unplug() }
	duringALaunch(t, pull, func(b *bench, tab *viewer) {
		tab.mustShow(notFound)
		tab.mustHaveEnded()
		started := b.flipper.Started()
		b.flipper.Plug()
		b.wait(time.Minute)
		if got := tab.look().state; got.Phase != device.Ready || got.Launch != nil {
			b.t.Errorf("the tab shows\n\t%s\nwant it ready without a launch", stateText(got))
		}
		b.mustHaveStarted(started...) // never later
		tab.mustGet()
	})
}

// While the manager waits for an answer that never comes, people can still click.
func TestLaunchWhileTheConnectionIsBeingLost(t *testing.T) {
	interrupted := message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", "session: the Flipper does not answer")
	for name, test := range map[string]struct {
		prepare func(t *testing.T) (*bench, *viewer)
		click   func(tab *viewer)
	}{
		"a click": {ready, func(tab *viewer) { tab.Launch(nfcPath) }},
		"a yes":   {asked, func(tab *viewer) { tab.Answer("1", true) }},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := test.prepare(t)
				b.flipper.SetSilent(true)
				b.wait(3 * time.Second) // now a check waits for its answer
				test.click(tab)
				b.wait(5 * time.Second)
				tab.mustHaveProblem("not_answering")
				tab.mustLaunch(nil)
				tab.mustGet(interrupted)
				b.flipper.SetSilent(false)
				b.wait(time.Minute)
				b.mustHaveStarted() // never later
				tab.mustGet()
			})
		})
	}
}

func TestFlipperHangsDuringALaunch(t *testing.T) {
	t.Parallel()
	hang := func(b *bench) { b.flipper.SetSilent(true) }
	duringALaunch(t, hang, func(b *bench, tab *viewer) {
		b.wait(20 * time.Second) // the longest wait is for the start of an app
		tab.mustHaveProblem("not_answering")
		tab.mustHaveEnded()
		b.flipper.SetSilent(false)
		b.wait(10 * time.Second)
		started := b.flipper.Started() // the Flipper still reads what it had got before
		b.wait(time.Minute)
		if got := tab.look().state; got.Phase != device.Ready || got.Launch != nil {
			b.t.Errorf("the tab shows\n\t%s\nwant it ready without a launch", stateText(got))
		}
		b.mustHaveStarted(started...)
		tab.mustGet()
	})
}

// After hours of sleep the manager connects again, at every moment of a launch.
func TestMacSleepsDuringALaunch(t *testing.T) {
	t.Parallel()
	sleep := func(b *bench) { b.sleep(8 * time.Hour) }
	duringALaunch(t, sleep, func(b *bench, tab *viewer) {
		b.wait(10 * time.Second)
		tab.mustHaveEnded()
		started := b.flipper.Started()
		b.wait(time.Minute)
		tab.mustBeLive()              // the app may be open
		b.mustHaveStarted(started...) // never later
		tab.mustGet()
	})
}

func TestStoppingDuringALaunch(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		fault func(*fakeflipper.Flipper)
		limit time.Duration
	}{
		"while the Flipper answers":        {func(*fakeflipper.Flipper) {}, 0},
		"while the Flipper hangs":          {func(f *fakeflipper.Flipper) { f.SetSilent(true) }, time.Second},
		"while the Flipper takes no input": {func(f *fakeflipper.Flipper) { f.StopReading(true) }, 3 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var stopped time.Time
			stop := func(b *bench) {
				test.fault(b.flipper)
				stopped = time.Now()
				b.cancel()
			}
			duringALaunch(t, stop, func(b *bench, tab *viewer) {
				b.stop()
				if took := b.endedAt.Sub(stopped); took > test.limit {
					b.t.Errorf("stopping took %v, want at most %v", took, test.limit)
				}
				if b.flipper.PortOpen() {
					b.t.Error("the port is still open")
				}
				tab.mustShow(device.State{Phase: device.Searching, Screen: device.ScreenOff})
			})
		})
	}
}

// A request that the Flipper has not read yet can block its next console until
// the cable is plugged in again.
func TestNoConsoleAfterASessionThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("Sub-GHz")
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetGuiStopScreenStreamRequest() != nil {
				b.flipper.SetSilent(true)
				time.AfterFunc(1100*time.Millisecond, func() { b.flipper.SetSilent(false) })
			}
		})
		tab.Launch(nfcPath)
		b.wait(1050 * time.Millisecond)
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", "session: the Flipper does not answer"))
		b.wait(time.Second)
		if n := b.flipper.Opens(); n != 2 {
			t.Errorf("the port was opened %d times, want a new connection instead of a console on the old one", n)
		}
	})
}

func TestStoppingBetweenTwoLooksAtAClosingApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.flipper.SetApps(closingSlowly(time.Minute))
		b.flipper.OpenApp("Sub-GHz")
		tab.Answer("1", true)
		b.wait(300 * time.Millisecond) // the console took 200ms, and the next look comes at 400ms
		before := time.Now()
		b.stop()
		if took := b.endedAt.Sub(before); took != 0 {
			t.Errorf("stopping took %v, want no wait", took)
		}
	})
}

// Between the question whether an app is open and the start, somebody can open
// one on the Flipper.
func TestAnotherAppOpensJustBeforeTheStart(t *testing.T) {
	for name, test := range map[string]struct {
		times int // how often an app gets in between
		want  []device.Event
	}{
		"once":  {1, []device.Event{confirm(device.Confirm{ID: "1", Target: "NFC", CloseApp: true, OpenName: "Infrared"})}},
		"twice": {2, []device.Event{message("busy", "The Flipper is busy and can't open NFC now.", "Wait a moment, then try again.", "")}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				left := test.times
				b.onRequest(func(request *flipperpb.Main) {
					switch {
					case request.GetAppStartRequest() != nil && left > 0:
						left--
						b.flipper.OpenApp("Infrared")
					case request.GetAppLockStatusRequest() != nil && left > 0:
						b.flipper.ExitApp()
					}
				})
				tab.Launch(nfcPath)
				b.wait(100 * time.Millisecond) // in the first case, the console takes 200ms
				if test.times == 1 {
					tab.mustLaunch(&device.Progress{Path: nfcPath, Name: "NFC", Step: device.StepChecking})
				}
				b.wait(time.Second)
				tab.mustGet(test.want...)
				tab.mustLaunch(nil)
				if got := b.flipper.OpenAppName(); got != "Infrared" {
					t.Errorf("the open app is %q, want Infrared as before", got)
				}
				if n := b.flipper.Opens(); n != 1 {
					t.Errorf("the port was opened %d times, want the same connection", n)
				}
			})
		})
	}
}

func TestConsoleAnswerMakesNoSense(t *testing.T) {
	for name, test := range map[string]struct {
		command string
		n       int    // which of these commands gets the strange answer
		detail  string // how the technical details begin
	}{
		"naming the app":              {"loader info", 1, "console: unexpected answer to loader info: "},
		"naming it again after a yes": {"loader info", 2, "console: unexpected answer to loader info: "},
		"closing it":                  {"loader close", 1, "console: unexpected answer to loader close: "},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.OpenApp("Sub-GHz")
				b.atCommand(test.command, test.n, func() { b.flipper.SetFirmware("0.103.0") }) // knows neither
				tab.Launch(nfcPath)
				b.wait(time.Second)
				tab.Answer("1", true)
				b.wait(time.Second)
				events := tab.look().events
				if len(events) == 0 {
					t.Fatal("the tab got no event")
				}
				last := events[len(events)-1].Message
				if last == nil || last.Code != "unexpected" || last.Text != "The Flipper gave an answer the manager doesn't understand." ||
					last.Next != "Close the open app on the live screen, then try again." || !strings.HasPrefix(last.Detail, test.detail) {
					t.Errorf("the last event was %+v, want the message unexpected with a detail that begins with %q", last, test.detail)
				}
				tab.mustLaunch(nil)
				tab.mustShowScreen(device.ScreenLive)
				b.mustHaveStarted()
				if got := b.flipper.OpenAppName(); got != "Sub-GHz" {
					t.Errorf("the open app is %q, want Sub-GHz as before", got)
				}
				if n := b.flipper.Opens(); n != 1 {
					t.Errorf("the port was opened %d times, want the same connection", n)
				}
			})
		})
	}
}

// The Flipper can disappear before it has answered that the app has started.
func TestUSBIsTakenBeforeTheAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetAppStartRequest() != nil {
				b.flipper.SetSilent(true) // the answer never gets out
				time.AfterFunc(time.Second, func() {
					b.flipper.OpenApp(remoteUSBPath)
					b.flipper.SetSilent(false)
				})
			}
		})
		tab.Launch(remoteUSBPath)
		b.wait(0)
		tab.Answer("1", true)
		b.wait(time.Minute)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Remote (USB)", TakesUSB: true}), focusRemote)
		tab.mustHaveProblem("usb_taken")
	})
}

// Only a launch that was cut off hears of it.
func TestUSBAppIsCutOffBeforeItStarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("Sub-GHz")
		b.atCommand("loader info", 1, b.flipper.Unplug)
		tab.Launch(remoteUSBPath)
		b.wait(time.Second)
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening Remote (USB).", "If Remote (USB) isn't open when the Flipper is back, open it again.", "usb: port is gone"))
		tab.mustShow(notFound)
	})
}

// An app that did not start, or was closed before it took the USB connection, has
// nothing to do with a cable that is pulled later.
func TestUSBAppIsForgotten(t *testing.T) {
	for name, test := range map[string]struct {
		app  fakeflipper.App
		wait time.Duration // until the manager must know
	}{
		"after a failed start": {fakeflipper.App{Path: remoteUSBPath, Name: "Remote", StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START}, 0},
		"after it was closed":  {fakeflipper.App{Path: remoteUSBPath, Name: "Remote"}, 2 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				b.flipper.SetApps([]fakeflipper.App{test.app})
				tab.Launch(remoteUSBPath)
				b.wait(0)
				tab.Answer("1", true)
				b.wait(0)
				b.flipper.ExitApp()
				b.wait(test.wait)
				tab.mustBeReady()
				b.flipper.Unplug()
				b.wait(0)
				tab.mustShow(notFound)
			})
		})
	}
}

// The Flipper is back, even if another app is open on it now.
func TestUSBAppIsReplacedByAnother(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		tab.Launch(remoteUSBPath)
		b.wait(0)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustHaveProblem("usb_taken")
		b.flipper.OpenApp("NFC")
		b.wait(3 * time.Second)
		tab.mustHaveApp(true, "")
		b.flipper.Unplug()
		b.wait(0)
		tab.mustShow(notFound)
	})
}

// While an app loads, the Flipper answers nothing and loses input that does not
// fit into its buffer.
func TestNothingIsSentWhileAnAppLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.SetApps(startingSlowly(10 * time.Second))
		tab.Key(flipperpb.InputKey_UP, true) // and holds it
		b.wait(time.Second)
		loaded := time.Now().Add(10 * time.Second)
		var loading atomic.Bool
		var sent atomic.Int32
		b.onRequest(func(request *flipperpb.Main) {
			if loading.Load() && time.Now().Before(loaded) {
				sent.Add(1)
			}
			if request.GetAppStartRequest() != nil {
				loading.Store(true)
			}
		})
		tab.Launch(nfcPath)
		b.wait(5 * time.Second)
		tab.RefreshApps()
		for range 100 {
			tab.Key(flipperpb.InputKey_OK, true)
			tab.Key(flipperpb.InputKey_OK, false)
		}
		b.wait(5 * time.Second)
		if !loading.Load() || sent.Load() != 0 {
			t.Errorf("loading: %t, requests meanwhile: %d, want none", loading.Load(), sent.Load())
		}
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		if got := len(tab.look().state.Apps); got != 1 {
			t.Errorf("the list has %d apps, want the 1 that is there now, because of Refresh", got)
		}
		tab.Key(flipperpb.InputKey_DOWN, true)
		b.wait(0)
		if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{flipperpb.InputKey_DOWN}) {
			t.Errorf("the Flipper takes %v for pressed, want DOWN, because the app is open now", got)
		}
	})
}

// Hours can pass between two steps then, and another app can be open. Nobody has
// agreed to close that one, or still expects the chosen one to start.
func TestSleepingBeforeTheStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetDesktopIsLockedRequest() != nil { // the last question before the start
				b.sleep(8 * time.Hour)
				b.onRequest(nil)
			}
		})
		tab.Launch(nfcPath)
		b.wait(10 * time.Second)
		b.mustHaveStarted()
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", "device: the Mac was asleep"))
		tab.mustBeReady()
	})
}

func TestSleepingBeforeTheAppIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		b.atCommand("loader info", 1, func() { b.sleep(8 * time.Hour) })
		tab.Answer("1", true)
		b.wait(10 * time.Second)
		if got := b.flipper.OpenAppName(); got != "Sub-GHz" {
			t.Errorf("the open app is %q, want Sub-GHz as before", got)
		}
		b.mustHaveStarted()
		tab.mustGet(message("launch_interrupted", "The connection was lost while opening NFC.", "If NFC isn't open when the Flipper is back, open it again.", "device: the Mac was asleep"))
	})
}

// Whatever happens while a key is down, the Flipper must not take it for pressed
// in the end, on no connection.
func TestNoKeyStaysPressed(t *testing.T) {
	for name, test := range map[string]struct {
		happens func(b *bench, tab, other *viewer)
		wait    time.Duration // until the key must be up, with a connection that works
	}{
		"the tab closes":      {func(_ *bench, tab, _ *viewer) { tab.Close() }, 0},
		"the tab loses focus": {func(_ *bench, tab, _ *viewer) { tab.ReleaseKeys() }, 0},
		"the cable is pulled": {func(b *bench, _, _ *viewer) { b.flipper.Unplug(); b.wait(time.Second); b.flipper.Plug() }, 3 * time.Second},
		"the app is switched": {func(_ *bench, _, other *viewer) { other.Launch(nfcPath) }, 0},
		"the Mac sleeps":      {func(b *bench, _, _ *viewer) { b.sleep(time.Hour) }, 3 * time.Second},
		"the Flipper hangs": {func(b *bench, _, _ *viewer) {
			b.flipper.SetSilent(true)
			b.wait(30 * time.Second)
			b.flipper.SetSilent(false)
		}, 10 * time.Second},
		"the Flipper is stuck": {func(b *bench, _, _ *viewer) {
			b.flipper.StopReading(true)
			b.wait(30 * time.Second)
			b.flipper.StopReading(false)
		}, 10 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				other := b.open()
				b.flipper.OpenApp("Sub-GHz")
				tab.Key(flipperpb.InputKey_UP, true)
				b.wait(time.Second)
				if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{flipperpb.InputKey_UP}) {
					t.Fatalf("the Flipper takes %v for pressed, want UP at first", got)
				}
				test.happens(b, tab, other)
				b.wait(test.wait)
				if got := b.flipper.HeldKeys(); len(got) > 0 {
					t.Errorf("the Flipper still takes %v for pressed", got)
				}
				events := b.flipper.KeyEvents()
				last := events[len(events)-1]
				if last.Type != flipperpb.InputType_RELEASE {
					t.Errorf("the last event was %v of %v, want a release", last.Type, last.Key)
				}
				b.wait(time.Minute)
				if got := b.flipper.KeyEvents()[len(events):]; slices.ContainsFunc(got, func(e fakeflipper.KeyEvent) bool { return e.Type != flipperpb.InputType_RELEASE }) {
					t.Errorf("the key went on: %v", got)
				}
			})
		})
	}
}

func TestKeysWorkAfterALaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		press := func(key flipperpb.InputKey) {
			t.Helper()
			tab.Key(key, true)
			b.wait(0)
			if got := b.flipper.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{key}) {
				t.Errorf("the Flipper takes %v for pressed, want %v", got, key)
			}
			tab.Key(key, false)
			b.wait(0)
		}
		press(flipperpb.InputKey_UP) // while the question waits
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		press(flipperpb.InputKey_DOWN)
	})
}

func TestSecondTabLaunchesWhileTheFirstIsAsked(t *testing.T) {
	const infraredPath = "/ext/apps/Infrared/infrared.fap"
	synctest.Test(t, func(t *testing.T) {
		b, tab := asked(t)
		other := b.open()
		b.wait(0)
		other.Launch(infraredPath)
		b.wait(time.Second)
		tab.mustGet(device.Event{Type: device.EventConfirmClosed, ID: "1"})
		other.mustGet(confirm(device.Confirm{ID: "2", Target: "Infrared", CloseApp: true, OpenName: "Sub-GHz"}))

		tab.Answer("1", true) // too late
		tab.Answer("2", true) // not its question
		b.wait(time.Minute)
		b.mustHaveStarted()

		other.Answer("2", true)
		b.wait(time.Second)
		other.mustGet(focusRemote)
		tab.mustGet()
		b.mustHaveStarted(infraredPath)
		tab.mustHaveApp(true, "Infrared")
	})
}

// A launch that needs no more answers goes on without its tab.
func TestLaunchingTabCloses(t *testing.T) {
	for name, test := range map[string]struct {
		closes  time.Duration // after the click. The yes comes after a second
		started []string
	}{
		"while the manager checks": {100 * time.Millisecond, nil},
		"while the question waits": {500 * time.Millisecond, nil},
		"while an app closes":      {1500 * time.Millisecond, []string{nfcPath}},
		"while the app loads":      {3 * time.Second, []string{nfcPath}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := ready(t)
				other := b.open()
				b.flipper.SetApps([]fakeflipper.App{
					{Path: subGHzPath, Name: "Sub-GHz", CloseTakes: time.Second},
					{Path: nfcPath, Name: "NFC", StartTakes: 5 * time.Second},
				})
				b.flipper.OpenApp("Sub-GHz")
				time.AfterFunc(test.closes, tab.Close)
				tab.Launch(nfcPath)
				b.wait(time.Second)
				tab.Answer("1", true)
				b.wait(10 * time.Second)
				b.mustHaveStarted(test.started...)
				other.mustLaunch(nil)
				other.mustGet()
				wantOpen := "Sub-GHz"
				if test.started != nil {
					wantOpen = "NFC"
				}
				if got := b.flipper.OpenAppName(); got != wantOpen {
					t.Errorf("the open app is %q, want %q", got, wantOpen)
				}
				other.Launch("/ext/apps/NFC/nfc.fap") // others can go on
				b.wait(time.Second)
				if got := other.look().events; len(got) != 1 {
					t.Errorf("another tab got %d events for its own launch, want 1", len(got))
				}
			})
		})
	}
}
