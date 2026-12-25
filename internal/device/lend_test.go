package device_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
)

// withReader starts a service and returns a ready tab whose list has the SD Card
// Reader.
func withReader(t *testing.T) (*bench, *viewer) {
	t.Helper()
	b := start(t)
	b.flipper.SetReader(true)
	tab := b.open()
	b.wait(time.Second)
	tab.mustBeReady()
	return b, tab
}

// lendQuestion asks the tab before the card is lent: the live screen and the
// apps stop until the eject.
var lendQuestion = confirm(device.Confirm{ID: "1", Target: "SD Card Reader", TakesUSB: true, Lends: true})

func TestLendAsksFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		tab.Lend()
		b.wait(time.Minute)
		tab.mustGet(lendQuestion)
		tab.mustLaunch(nil)
		b.mustHaveStarted()
		tab.Answer("1", false)
		b.wait(time.Minute)
		tab.mustGet()
		b.mustHaveStarted()
		tab.mustBeLive()
	})
}

// lending is what tabs show while the Flipper hands its SD card to the Mac.
var lending = device.State{
	Phase: device.Lent,
	Problem: &device.Message{
		Code: "lending",
		Text: "Your Flipper is handing its SD card to your Mac.",
		Next: "This takes a few seconds.",
	},
	Screen: device.ScreenOff,
}

// inFinder is what tabs show while the Mac shows the lent card in Finder.
var inFinder = device.State{
	Phase: device.Lent,
	Problem: &device.Message{
		Code: "in_finder",
		Text: "Your Flipper's SD card is in Finder as Flipper_SD.",
		Next: "Eject it in Finder or here when you're done. The Flipper takes it back, and this page connects again by itself.",
	},
	Card:   &device.Card{Open: true},
	Screen: device.ScreenOff,
}

// Once the Mac has mounted the lent card, every tab shows it in Finder, with its
// name, and can open or eject it.
func TestTabsShowTheCardInFinder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		other := b.open()
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustShow(lending)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		other.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder")
		tab.mustGet(lendQuestion)
		other.mustGet()
	})
}

// lent lends the card from a ready tab whose list has the SD Card Reader.
func lent(t *testing.T) (*bench, *viewer) {
	t.Helper()
	b, tab := withReader(t)
	tab.Lend()
	b.wait(time.Second)
	tab.Answer("1", true)
	b.wait(time.Second)
	return b, tab
}

func TestPortVanishesWhenTheCardIsLent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		other := b.open()
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(lendQuestion)
		b.mustHaveStarted(readerPath)
		tab.mustShow(lending)
		other.mustShow(lending)
		other.mustGet()
		tab.mustPassThrough("connecting", "ready", "lent lending")
		b.wait(time.Minute)
		tab.mustShow(inFinder)
		tab.mustGet()
		if n := b.flipper.Opens(); n != 1 {
			t.Errorf("the port was opened %d times, want once, because it is away while the card is lent", n)
		}
	})
}

// The reader refuses when the Flipper won't let go of the card. It stays open and
// says why on its screen, which the tab shows.
func TestReaderRefusesToLend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.RefuseLend(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(9 * time.Second)
		tab.mustGet(lendQuestion)
		tab.mustLaunch(&device.Progress{Path: readerPath, Name: "SD Card Reader", Step: device.StepStarting})
		b.wait(time.Second)
		tab.mustGet(message("not_lent", "The Flipper didn't hand over its SD card.", "Its screen says why. Press Back there, then try again.", ""))
		tab.mustLaunch(nil)
		tab.mustBeLive()
		tab.mustHaveApp(true, "SD Card Reader")
		if got := b.flipper.OpenAppName(); got != "SD Card Reader" {
			t.Errorf("the open app is %q, want SD Card Reader still open with its reason", got)
		}
	})
}

// Someone closed the reader on the Flipper before it lent the card. Its screen
// can't say why any more.
func TestReaderClosesWithoutLending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.RefuseLend(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(5 * time.Second)
		b.flipper.ExitApp()
		b.wait(5 * time.Second)
		tab.mustGet(lendQuestion, message("not_lent", "The Flipper didn't hand over its SD card.", "Try again.", ""))
		tab.mustLaunch(nil)
		tab.mustBeLive()
		tab.mustHaveApp(false, "")
	})
}

// After the 10 seconds the manager asks whether the reader is open. A Flipper that
// doesn't answer is lost.
func TestFlipperFallsSilentDuringTheHandOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.RefuseLend(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		b.hangAt(func(request *flipperpb.Main) bool { return request.GetDesktopIsLockedRequest() != nil })
		b.wait(14 * time.Second)
		tab.mustHaveProblem("not_answering")
		tab.mustGet(lendQuestion, message("launch_interrupted", "The connection was lost while opening SD Card Reader.",
			"If the card isn't in Finder once the Flipper is back, try again.", "session: the Flipper does not answer"))
	})
}

// Opening the reader from the list wouldn't lend the card, so the next step is the
// lend again.
func TestLendWhileLocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.SetKeypadLock(true)
		tab.Lend()
		b.wait(time.Second)
		tab.mustGet(message("locked", "The Flipper is locked.", "Press Back three times quickly on the live screen, then try again.", ""))
		tab.mustLaunch(nil)
		b.mustHaveStarted()
	})
}

// One question covers both: the open app closes, and the card is lent.
func TestLendWhileAnotherAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.OpenApp("Sub-GHz")
		tab.Lend()
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "SD Card Reader", CloseApp: true, OpenName: "Sub-GHz", TakesUSB: true, Lends: true}))
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet()
		b.mustHaveStarted(readerPath)
		tab.mustShow(lending)
	})
}

// For the reader, "can't start" means that it was built for other firmware.
func TestReaderDoesNotMatchTheFirmware(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.flipper.SetApps([]fakeflipper.App{{Path: readerPath, Name: "SD Card Reader", Lends: true, StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START}})
		tab := b.open()
		b.wait(time.Second)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(lendQuestion, message("start_failed", "SD Card Reader doesn't match the Flipper's firmware.",
			"Rebuild it for firmware 1.5.1, install it again, then try again.", "session: the app cannot start"))
		tab.mustLaunch(nil)
		tab.mustBeLive()
		b.mustHaveStarted(readerPath)
	})
}

// The list is older than the card: the reader has gone since it was read.
func TestReaderIsMissing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.SetReader(false)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(lendQuestion, message("app_missing", "The SD Card Reader app isn't on the Flipper's SD card.",
			"Install it as the setup guide (docs/setup.md) says, then try again.", ""))
		tab.mustLaunch(nil)
		tab.mustBeLive()
		if got := tab.look().state.Apps; !slices.Equal(got, shippedApps()) {
			t.Errorf("the tab lists %+v, want the apps without the reader", got)
		}
	})
}

// withReaderListed are the apps that a tab lists with the SD Card Reader on the card.
func withReaderListed() []device.App {
	apps := shippedApps()
	i := slices.IndexFunc(apps, func(app device.App) bool { return app.Path > readerPath && app.Category == "USB" })
	return slices.Insert(apps, i, device.App{Path: readerPath, Name: "SD Card Reader", Category: "USB", TakesUSB: true, Lends: true})
}

// The reader gives the port back after the eject, and the manager connects as
// usual and lists the apps again.
func TestFlipperIsBackAfterTheEject(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		tab.mustPassThrough("connecting", "ready", "lent lending")
		b.flipper.Eject()
		b.wait(10 * time.Second)
		tab.mustPassThrough("connecting", "ready")
		tab.mustBeLive()
		tab.mustHaveApp(false, "")
		if got := tab.look().state.Apps; !slices.Equal(got, withReaderListed()) {
			t.Errorf("the tab lists %+v, want the apps with the reader", got)
		}
		if n := b.flipper.Opens(); n != 2 {
			t.Errorf("the port was opened %d times, want twice", n)
		}
	})
}

// The reader gives the port back before the Flipper has mounted the card again.
// The tab says that there is no card, then lists the apps without a click.
func TestFlipperIsBackBeforeItsCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		reader := fakeflipper.App{Path: readerPath, Name: "SD Card Reader", Lends: true, MountTakes: 10 * time.Second}
		b.flipper.SetApps([]fakeflipper.App{reader})
		tab := b.open()
		b.wait(time.Second)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustShow(lending)
		b.flipper.Eject()
		b.wait(5 * time.Second)
		tab.mustBeLive()
		tab.mustHaveApp(true, "") // a new connection doesn't know its name
		if got := tab.look().state; got.AppsProblem == nil || got.AppsProblem.Code != "no_card" || len(got.Apps) != 0 {
			t.Errorf("before the card is back the tab shows the apps %+v and %+v, want none and no_card", got.Apps, got.AppsProblem)
		}
		b.wait(10 * time.Second)
		want := []device.App{{Path: readerPath, Name: "SD Card Reader", Category: "USB", TakesUSB: true, Lends: true}}
		if got := tab.look().state; got.AppsProblem != nil || !slices.Equal(got.Apps, want) {
			t.Errorf("once the card is back the tab shows the apps %+v and %+v, want the reader", got.Apps, got.AppsProblem)
		}
		tab.mustHaveApp(false, "")
	})
}

// returning is what tabs show when the card has just left the Mac, and the
// Flipper isn't back yet.
var returning = device.State{
	Phase:   device.Lent,
	Problem: &device.Message{Code: "returning", Text: "Your Flipper is taking its SD card back.", Next: "This takes a few seconds."},
	Screen:  device.ScreenOff,
}

// leftFinder is what tabs show when the card left the Mac some time ago, and the
// Flipper hasn't come back.
var leftFinder = device.State{
	Phase: device.Lent,
	Problem: &device.Message{
		Code: "left_finder",
		Text: "The card left Finder without being ejected.",
		Next: "Plug the Flipper in again. If the card shows up in Finder, eject it there.",
	},
	Screen: device.ScreenOff,
}

// Open in Finder shows the card's folder, and says nothing more.
func TestOpenCardInFinder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		tab.OpenCard()
		b.wait(0)
		if got, want := b.flipper.Opened(), []string{"/Volumes/Flipper_SD"}; !slices.Equal(got, want) {
			t.Errorf("Finder was asked to show %q, want %q", got, want)
		}
		tab.mustShow(inFinder)
		tab.mustGet(lendQuestion)
	})
}

// Eject in the page ejects the card at once. The Flipper takes it back and the
// tab lists its apps again, without a click.
func TestEjectCardFromThePage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		tab.EjectCard()
		b.wait(0)
		tab.mustShow(returning)
		b.wait(10 * time.Second)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder", "lent returning", "connecting", "ready")
		tab.mustBeLive()
		if got := tab.look().state.Apps; !slices.Equal(got, withReaderListed()) {
			t.Errorf("the tab lists %+v, want the apps with the reader", got)
		}
		tab.mustGet(lendQuestion)
	})
}

// A program that uses a file on the card stops the eject. Only the tab that asked
// hears why, and the card stays in Finder.
func TestEjectIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		other := b.open()
		b.wait(2 * time.Second)
		b.flipper.UseCard(true)
		tab.EjectCard()
		b.wait(0)
		tab.mustGet(lendQuestion, message("eject_refused", "Your Mac can't eject the card while a program uses a file on it.",
			"Close that file, then try again.", "fakeflipper: diskutil eject failed, because a program uses a file on the card"))
		other.mustGet()
		tab.mustShow(inFinder)
		b.flipper.UseCard(false)
		tab.EjectCard()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// The card can leave while the manager ejects it, such as when someone ejects it
// in Finder at the same moment. Then there is nothing to tell.
func TestCardLeavesDuringTheEject(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{onEject: b.flipper.Eject, ejectError: errors.New("diskutil: no such disk")})
		tab.EjectCard()
		b.wait(0)
		tab.mustGet(lendQuestion)
		tab.mustShow(returning)
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// Finder may fail to show the card. The tab that asked hears so.
func TestOpenCardFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		other := b.open()
		b.wait(2 * time.Second)
		b.mac.change(faults{finderError: errors.New("open: exit code 1")})
		tab.OpenCard()
		b.wait(0)
		tab.mustGet(lendQuestion, message("open_failed", "Finder didn't show the card.", "Look for it in the Finder sidebar, under Locations.", "open: exit code 1"))
		other.mustGet()
		tab.mustShow(inFinder)
	})
}

// Finder may not answer. After 3 seconds the tab hears that it didn't show the
// card, and can still eject it.
func TestFinderTakesLongToShowTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{finderHangs: true})
		tab.OpenCard()
		b.wait(2 * time.Second)
		tab.mustGet(lendQuestion)
		b.wait(time.Second)
		tab.mustGet(message("open_failed", "Finder didn't show the card.", "Look for it in the Finder sidebar, under Locations.", "context deadline exceeded"))
		tab.EjectCard()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// If the Mac's answer about its disks can't be understood, the tab offers neither
// Open in Finder nor Eject. It keeps saying what it said, because nobody knows
// better, and the lend goes on.
func TestMacAnswersStrangely(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{cardError: errors.New("machost: diskutil gave an answer that makes no sense")})
		b.wait(time.Minute)
		unsure := inFinder
		unsure.Card = nil
		tab.mustShow(unsure)
		tab.EjectCard()
		tab.OpenCard()
		b.wait(time.Second)
		tab.mustShow(unsure)
		if got := b.flipper.Opened(); got != nil {
			t.Errorf("Finder was asked to show %q", got)
		}
		b.mac.change(faults{})
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder")
		tab.mustGet(lendQuestion)
		b.flipper.Eject()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// Open in Finder and Eject use only what the latest look found. If that look
// failed, they do nothing, and the tab offers neither any more.
func TestCardRequestsAfterAFailedLook(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		strange := faults{cardError: errors.New("machost: diskutil gave an answer that makes no sense")}
		unsure := inFinder
		unsure.Card = nil
		b.mac.change(strange)
		tab.EjectCard()
		b.wait(0)
		tab.mustShow(unsure)
		b.mac.change(faults{})
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		b.mac.change(strange)
		tab.OpenCard()
		b.wait(0)
		tab.mustShow(unsure)
		if got := b.flipper.Opened(); got != nil {
			t.Errorf("Finder was asked to show %q", got)
		}
		tab.mustGet(lendQuestion)
		b.mac.change(faults{})
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
	})
}

// diskutil can hang. The look ends after 3 seconds, like the other checks of the
// Mac, and the lend goes on.
func TestMacTakesLongToAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{cardHangs: true})
		b.wait(5 * time.Second)
		unsure := inFinder
		unsure.Card = nil
		tab.mustShow(unsure)
		b.flipper.Eject()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// An eject can take long while the Mac writes what it still holds for the card.
// After two minutes the manager gives up, and the tab hears that the card is
// still there.
func TestEjectTakesTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{ejectHangs: true})
		tab.EjectCard()
		b.wait(119 * time.Second)
		tab.mustGet(lendQuestion)
		b.mac.change(faults{})
		b.wait(time.Second)
		tab.mustGet(message("eject_refused", "Your Mac can't eject the card while a program uses a file on it.",
			"Close that file, then try again.", "context deadline exceeded"))
		tab.mustShow(inFinder)
	})
}

// The manager stops at once, also during an eject.
func TestStoppingDuringAnEject(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{ejectHangs: true})
		tab.EjectCard()
		b.wait(time.Second)
		stopped := time.Now()
		b.stop()
		if took := b.endedAt.Sub(stopped); took != 0 {
			t.Errorf("stopping took %v, want no time", took)
		}
		tab.mustGet(lendQuestion)
	})
}

// A manager that stops says nothing about what it was cut short in.
func TestStoppingWhileFinderOpensTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{finderHangs: true})
		tab.OpenCard()
		b.wait(time.Second)
		stopped := time.Now()
		b.stop()
		if took := b.endedAt.Sub(stopped); took != 0 {
			t.Errorf("stopping took %v, want no time", took)
		}
		tab.mustGet(lendQuestion)
	})
}

// Requests for the card count only while the tab shows it, and Open in Finder only
// while Finder can show it.
func TestCardRequestsThatDoNotCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		tab.EjectCard()
		tab.OpenCard()
		b.wait(time.Second)
		tab.mustBeLive()
		b.flipper.SetCardUnreadable(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(4 * time.Second)
		tab.OpenCard()
		b.wait(time.Second)
		if got := b.flipper.Opened(); got != nil {
			t.Errorf("Finder was asked to show %q", got)
		}
		closed := b.open()
		b.wait(0)
		closed.Close()
		closed.EjectCard()
		b.wait(time.Second)
		if card, _ := b.flipper.Host().LentCard(context.Background()); card == nil {
			t.Error("a closed tab ejected the card")
		}
		tab.mustGet(lendQuestion)
	})
}

// An eject counts only for the card that the tab shows. One that comes before,
// such as from an old page, does nothing, even if the card shows right then.
func TestEjectBeforeTheCardShows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.HideCard(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(4 * time.Second)
		tab.mustShow(lending)
		b.flipper.HideCard(false)
		tab.EjectCard()
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		tab.mustGet(lendQuestion)
	})
}

// The reader gives the port back only when its lend is over. If the cable is
// pulled right then, the Flipper is gone, and nothing is lent.
func TestCableIsPulledWhenTheFlipperIsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.mu.Lock()
		b.mac.onCall = map[int]func(){b.mac.calls: b.flipper.Unplug}
		b.mac.mu.Unlock()
		b.flipper.Eject()
		b.wait(time.Minute)
		tab.mustShow(notFound)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder", "searching not_found")
	})
}

// People unplug the Flipper right after Eject. Then it isn't back, but the card was
// ejected, so nothing is lent any more. If the cable is out before the eject, the
// card leaves without it, as in TestCableIsPulledWhileLent.
func TestUnpluggedRightAfterTheEject(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{afterEject: b.flipper.Unplug})
		tab.EjectCard()
		b.wait(time.Minute)
		tab.mustShow(notFound)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder", "lent returning", "searching not_found")
	})
}

// After Eject in the page the Flipper can take a few seconds to come back. Until
// then the tab says that it takes its card back, never "No Flipper found".
func TestFlipperComesBackSlowlyAfterTheEject(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.mac.change(faults{afterEject: b.flipper.Unplug})
		tab.EjectCard()
		b.wait(3 * time.Second)
		tab.mustShow(returning)
		b.flipper.Plug()
		b.wait(10 * time.Second)
		tab.mustBeLive()
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder", "lent returning", "connecting", "ready")
	})
}

// qFlipper can be open while the card is lent. It can't be updating the Flipper
// then, so the tab keeps offering the card.
func TestQFlipperOpensWhileTheCardIsInFinder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		b.flipper.SetQFlipper(true)
		b.wait(time.Minute)
		tab.mustShow(inFinder)
		b.flipper.Eject()
		b.wait(time.Minute)
		tab.mustHaveProblem("qflipper")
	})
}

// The card's name can tell about the person. It shows only in the text that says
// where the card is, at most 100 characters of it, and never in a detail, which
// people copy into bug reports.
func TestCardNameShowsOnlyWhereTheCardIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.NameCard("Zebra 7 " + strings.Repeat("ä", 200))
		b.flipper.UseCard(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(4 * time.Second)
		tab.EjectCard()
		b.wait(0)
		tab.mu.Lock()
		seen, err := json.Marshal([]any{tab.seen.states, tab.seen.events})
		tab.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		shown := "Your Flipper's SD card is in Finder as Zebra 7 " + strings.Repeat("ä", 92) + "."
		if names, texts := strings.Count(string(seen), "Zebra"), strings.Count(string(seen), shown); texts == 0 || names != texts {
			t.Errorf("the name shows %d times, %d of them in the text %q", names, texts, shown)
		}
		tab.mustGet(lendQuestion, message("eject_refused", "Your Mac can't eject the card while a program uses a file on it.",
			"Close that file, then try again.", "fakeflipper: diskutil eject failed, because a program uses a file on the card"))
	})
}

// A manager that starts while the card is lent, such as after a restart, finds
// the card on the Mac, and never says "No Flipper found".
func TestManagerStartsWhileTheCardIsLent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		b.restart()
		again := b.open()
		b.wait(time.Second)
		again.mustShow(inFinder)
		again.mustPassThrough("lent in_finder")
		b.flipper.Eject()
		b.wait(10 * time.Second)
		again.mustBeLive()
	})
}

// notShown is what tabs show when the Mac hasn't shown the card 20 seconds after
// the lend.
var notShown = device.State{
	Phase: device.Lent,
	Problem: &device.Message{
		Code: "not_shown",
		Text: "Your Mac hasn't shown the card yet.",
		Next: "If your Mac asks whether to allow the accessory, choose Allow. If not, press Back on the Flipper.",
	},
	Screen: device.ScreenOff,
}

// macOS can ask first whether to allow the accessory.
func TestMacHasNotShownTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.HideCard(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(19 * time.Second)
		tab.mustShow(lending)
		b.wait(3 * time.Second)
		tab.mustShow(notShown)
		b.flipper.HideCard(false)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent not_shown", "lent in_finder")
	})
}

// A card that the Mac can't read is a disk without a volume. The page can eject
// it, but Finder can't show it. macOS may say that it can't read the card, and
// offer to initialize it.
func TestMacCantReadTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.SetCardUnreadable(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(4 * time.Second)
		tab.mustShow(ejectOnly)
		b.wait(20 * time.Second)
		tab.mustShow(notMounted)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent not_mounted")
	})
}

// ejectOnly is what tabs show while the Mac has the lent card but hasn't mounted
// it yet: the page can eject it, but Finder can't show it.
var ejectOnly = device.State{
	Phase:   device.Lent,
	Problem: lending.Problem,
	Card:    &device.Card{},
	Screen:  device.ScreenOff,
}

// notMounted is what tabs show when the Mac has had the lent card for 20 seconds
// without mounting it.
var notMounted = device.State{
	Phase: device.Lent,
	Problem: &device.Message{
		Code: "not_mounted",
		Text: "Your Mac has the card but doesn't show its files.",
		Next: "If your Mac says that it can't read the card, choose Eject, never Initialize.",
	},
	Card:   &device.Card{},
	Screen: device.ScreenOff,
}

// The Mac can get the card late, such as after asking whether to allow the
// accessory. Then it may check the card before it shows the files, which takes a
// while on a card that it didn't finish with. So "doesn't show its files" comes
// only 20 seconds after the Mac got the card, as for a card that it got at once.
func TestMacGetsTheCardLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.HideCard(true)
		b.flipper.SetCardUnreadable(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(30 * time.Second)
		tab.mustShow(notShown)
		b.flipper.HideCard(false)
		b.wait(2 * time.Second)
		tab.mustShow(ejectOnly)
		b.wait(17 * time.Second)
		tab.mustShow(ejectOnly)
		b.wait(5 * time.Second)
		tab.mustShow(notMounted)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent not_shown", "lent lending", "lent not_mounted")
	})
}

// When the cable is back, the reader offers the card to the Mac again, which may
// check it first, because it left without an eject. The 20 seconds count from
// then.
func TestMacGetsTheCardAgainAfterTheCable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		b.flipper.Unplug()
		b.wait(time.Minute)
		tab.mustShow(leftFinder)
		b.flipper.SetCardUnreadable(true)
		b.flipper.Plug()
		b.wait(4 * time.Second)
		tab.mustShow(ejectOnly)
		b.wait(14 * time.Second)
		tab.mustShow(ejectOnly)
		b.wait(6 * time.Second)
		tab.mustShow(notMounted)
	})
}

// The card leaves Finder with the cable. The reader keeps it, and offers it to
// the Mac again when the cable is back. The manager never says "No Flipper found"
// meanwhile.
func TestCableIsPulledWhileLent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		b.flipper.Unplug()
		b.wait(2 * time.Second)
		tab.mustShow(returning)
		b.wait(time.Minute)
		tab.mustShow(leftFinder)
		b.flipper.Plug()
		b.wait(4 * time.Second)
		tab.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder", "lent returning", "lent left_finder", "lent in_finder")
		b.flipper.Eject()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// The card stays lent while the Mac sleeps.
func TestMacSleepsWhileLent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		b.sleep(time.Hour)
		b.wait(time.Minute)
		tab.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "lent lending", "lent in_finder")
		b.flipper.Eject()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// Opened from the list, the reader shows its start screen, where a person can
// choose to lend the card read-only. It keeps the port until OK there, so opening
// it needs no question. Once it lends the card, the tab shows that.
func TestReaderFromTheListLendsTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		tab.Launch(readerPath)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustBeLive()
		tab.mustHaveApp(true, "SD Card Reader")
		tab.Key(flipperpb.InputKey_OK, true)
		tab.Key(flipperpb.InputKey_OK, false)
		b.wait(time.Second)
		tab.mustShow(lending)
		tab.mustGet()
	})
}

// The question before closing another app for the reader doesn't say that opening
// the reader drops the connection: only OK on its start screen does.
func TestReaderFromTheListWhileAnotherAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.OpenApp("Sub-GHz")
		tab.Launch(readerPath)
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "SD Card Reader", CloseApp: true, OpenName: "Sub-GHz"}))
		tab.Answer("1", true)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "SD Card Reader")
	})
}

// searching is what tabs show while the manager looks for the Flipper, and nothing
// is known to be wrong.
var searching = device.State{Phase: device.Searching, Screen: device.ScreenOff}

// SD Card Reader also lends the card when someone opens it on the Flipper and
// presses OK there. The manager doesn't know which app is open then, so until the
// Mac shows the card it can't tell the lend from a pulled cable. Meanwhile it says
// that nothing is wrong, never "No Flipper found", whose advice to close the open
// app would end the lend.
func TestReaderOpenedOnTheFlipperLendsTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.LoadApp(readerPath)
		b.wait(2 * time.Second)
		tab.mustHaveApp(true, "")
		b.flipper.Click(flipperpb.InputKey_OK)
		b.wait(time.Second)
		tab.mustShow(searching)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "searching", "lent in_finder")
		tab.mustGet()
		b.flipper.Eject()
		b.wait(10 * time.Second)
		tab.mustBeLive()
	})
}

// With SD Card Reader already open, Show SD card in Finder can't start it with
// "lend". The tab hears that the reader's screen decides. OK there lends the
// card, which the manager then knows only from the Mac, as above.
func TestLendWhileTheReaderIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.LoadApp(readerPath)
		b.wait(2 * time.Second)
		tab.Lend()
		b.wait(time.Second)
		tab.mustGet(message("not_lent", "SD Card Reader is already open on the Flipper.",
			"If its screen asks whether to show the card on the computer, press OK there. If not, press Back there, then try again.", ""))
		b.mustHaveStarted()
		tab.mustBeLive()
		tab.mustHaveApp(true, "SD Card Reader")
		b.flipper.Click(flipperpb.InputKey_OK) // the manager still knows which app is open
		b.wait(time.Second)
		tab.mustShow(searching)
		b.wait(2 * time.Second)
		tab.mustShow(inFinder)
		tab.mustPassThrough("connecting", "ready", "searching", "lent in_finder")
	})
}

// Opened from the list while it is open already, the reader gets the keyboard, as
// any app does. Only a lend needs it started with "lend".
func TestReaderFromTheListWhileItIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.LoadApp(readerPath)
		b.wait(2 * time.Second)
		tab.Launch(readerPath)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		b.mustHaveStarted()
		tab.mustHaveApp(true, "SD Card Reader")
	})
}

// A pulled cable looks the same as such a lend while an app is open that may be
// SD Card Reader. If the Mac shows no card within 20 seconds, the Flipper is gone.
func TestCableIsPulledWhileAnAppThatMayLendIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.OpenApp("Sub-GHz")
		b.wait(2 * time.Second)
		tab.mustHaveApp(true, "")
		b.flipper.Unplug()
		b.wait(19 * time.Second)
		tab.mustShow(searching)
		b.wait(3 * time.Second)
		tab.mustShow(notFound)
		tab.mustPassThrough("connecting", "ready", "searching", "searching not_found")
	})
}

// Only a port that vanishes can be such a lend. A Flipper that stops answering
// while an app is open isn't lending its card.
func TestFlipperFallsSilentWhileAnAppThatMayLendIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.OpenApp("Sub-GHz")
		b.wait(2 * time.Second)
		tab.mustHaveApp(true, "")
		b.flipper.SetSilent(true)
		b.wait(15 * time.Second)
		tab.mustHaveProblem("not_answering")
		tab.mustPassThrough("connecting", "ready", "searching not_answering", "connecting not_answering")
	})
}

// An app that the manager opened, and so knows by name, isn't SD Card Reader. A
// port that vanishes then is a pulled cable at once, as before.
func TestCableIsPulledWhileAKnownAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		tab.mustGet(focusRemote)
		tab.mustHaveApp(true, "NFC")
		b.flipper.Unplug()
		b.wait(time.Second)
		tab.mustShow(notFound)
		tab.mustPassThrough("connecting", "ready", "searching not_found")
	})
}

// Without SD Card Reader on the card, no open app can lend it.
func TestCableIsPulledWhileAnAppIsOpenWithoutTheReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := ready(t)
		b.flipper.OpenApp("Sub-GHz")
		b.wait(2 * time.Second)
		tab.mustHaveApp(true, "")
		b.flipper.Unplug()
		b.wait(time.Second)
		tab.mustShow(notFound)
		tab.mustPassThrough("connecting", "ready", "searching not_found")
	})
}

// With no app open, nothing can be lending the card.
func TestCableIsPulledWhileNoAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.Unplug()
		b.wait(time.Second)
		tab.mustShow(notFound)
		tab.mustPassThrough("connecting", "ready", "searching not_found")
	})
}

// The manager can stop while it waits for the reader to take the port.
func TestStoppingDuringTheHandOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.RefuseLend(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		stopped := time.Now()
		b.stop()
		if took := b.endedAt.Sub(stopped); took != 0 {
			t.Errorf("stopping took %v, want no time", took)
		}
		if b.flipper.PortOpen() {
			t.Error("the port is still open")
		}
		tab.mustShow(device.State{Phase: device.Searching, Screen: device.ScreenOff})
		tab.mustGet(lendQuestion, message("launch_interrupted", "The connection was lost while opening SD Card Reader.",
			"If the card isn't in Finder once the Flipper is back, try again.", ""))
	})
}

// Only a port that vanishes is a lend. A session that breaks otherwise during the
// hand-over is a lost connection, as during any launch.
func TestSessionBreaksDuringTheHandOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withReader(t)
		b.flipper.RefuseLend(true)
		tab.Lend()
		b.wait(time.Second)
		tab.Answer("1", true)
		b.wait(time.Second)
		b.rewrite("", func(sent []byte) { copy(sent, bytes.Repeat([]byte{0xff}, len(sent))) })
		tab.Key(flipperpb.InputKey_RIGHT, true)
		tab.Key(flipperpb.InputKey_RIGHT, false)
		b.wait(0)
		tab.mustHaveProblem("not_answering")
		tab.mustGet(lendQuestion, message("launch_interrupted", "The connection was lost while opening SD Card Reader.",
			"If the card isn't in Finder once the Flipper is back, try again.", "session: the Flipper announced a message that is too long"))
	})
}

// A tab that opens while the card is lent, such as after a reload, shows the lend,
// and never "No Flipper found".
func TestNewTabWhileLent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := lent(t)
		tab.Close()
		b.wait(time.Minute)
		again := b.open()
		b.wait(time.Minute)
		again.mustShow(inFinder)
		again.mustPassThrough("lent in_finder")
	})
}
