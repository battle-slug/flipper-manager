package device_test

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
)

const watchPath = "/ext/apps/Tools/set_my_watch.fap"

// zone is a made-up time zone.
func zone(hours, minutes int) *time.Location {
	return time.FixedZone("", (hours*60+minutes)*60)
}

// withWatch starts a service on a Mac with this zone and returns a ready tab. The
// Flipper has Set My Watch. The time is a quarter of a second after a whole one.
func withWatch(t *testing.T, zone *time.Location) (*bench, *viewer) {
	t.Helper()
	b := startAt(t, time.Date(2026, 2, 28, 20, 59, 57, 250e6, time.UTC).In(zone))
	b.flipper.SetWatchApp(true)
	tab := b.open()
	b.wait(time.Second)
	tab.mustBeReady()
	return b, tab
}

// slowly makes each question about the Flipper's clock take this long to get
// there, beginning with the n-th, and up to the last-th.
func (b *bench) slowly(n, last int, takes time.Duration) {
	b.onRequest(func(request *flipperpb.Main) {
		if request.GetSystemGetDatetimeRequest() == nil {
			return
		}
		if n, last = n-1, last-1; n <= 0 && last >= 0 {
			time.Sleep(takes)
		}
	})
}

// The Flipper gets the Mac's local time at the start of a second, then says when
// its next one starts. Set My Watch learns from that how far this clock is ahead of UTC.
//
// Here each question takes 10 ms to get there and its answer none, and 4 ms later
// comes the next. So the first answer with the new second is to the question that is
// asked 994 ms after the clock was set. The middles of the last two are 985 and 999 ms
// after it, and the middle of those is 992. The clock shows 1,000 then, 8 ms more.
func TestSetWatch(t *testing.T) {
	for _, test := range []struct {
		zone     *time.Location
		set      *flipperpb.DateTime
		wantArgs string
	}{
		{zone(0, 0), &flipperpb.DateTime{Hour: 20, Minute: 59, Second: 59, Day: 28, Month: 2, Year: 2026, Weekday: 6}, "wwvb1,8"},
		{zone(5, 45), &flipperpb.DateTime{Hour: 2, Minute: 44, Second: 59, Day: 1, Month: 3, Year: 2026, Weekday: 7}, "wwvb1,20700008"},
		{zone(-3, -30), &flipperpb.DateTime{Hour: 17, Minute: 29, Second: 59, Day: 28, Month: 2, Year: 2026, Weekday: 6}, "wwvb1,-12599992"},
		{zone(-9, -45), &flipperpb.DateTime{Hour: 11, Minute: 14, Second: 59, Day: 28, Month: 2, Year: 2026, Weekday: 6}, "wwvb1,-35099992"},
		{zone(14, 0), &flipperpb.DateTime{Hour: 10, Minute: 59, Second: 59, Day: 1, Month: 3, Year: 2026, Weekday: 7}, "wwvb1,50400008"},
		{zone(-12, 0), &flipperpb.DateTime{Hour: 8, Minute: 59, Second: 59, Day: 28, Month: 2, Year: 2026, Weekday: 6}, "wwvb1,-43199992"},
	} {
		t.Run(test.wantArgs, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := withWatch(t, test.zone)
				var order []string
				b.onRequest(func(request *flipperpb.Main) {
					switch {
					case request.GetSystemSetDatetimeRequest() != nil:
						order = append(order, "set")
						if got := request.GetSystemSetDatetimeRequest().GetDatetime(); got.String() != test.set.String() {
							t.Errorf("the Flipper's clock is set to %v, want %v", got, test.set)
						}
						if late := b.wallClock().Nanosecond(); late != 0 {
							t.Errorf("the clock is set %d ns after the start of a second, want at the start", late)
						}
					case request.GetSystemGetDatetimeRequest() != nil:
						order = append(order, "ask")
						time.Sleep(10 * time.Millisecond)
					case request.GetAppStartRequest() != nil:
						order = append(order, "start")
					}
				})
				tab.SetWatch(test.wantArgs)
				b.wait(500 * time.Millisecond)
				tab.mustLaunch(&device.Progress{Path: watchPath, Name: "Set My Watch", Step: device.StepStarting})
				b.wait(2 * time.Second)
				tab.mustGet(device.Event{Type: device.EventFocusRemote})
				tab.mustLaunch(nil)
				tab.mustHaveApp(true, "Set My Watch")
				tab.mustBeLive()
				b.mustHaveStarted(watchPath)
				if got, want := slices.Compact(order), []string{"set", "ask", "start"}; !slices.Equal(got, want) {
					t.Errorf("the Flipper gets %v, want %v", got, want)
				}
			})
		})
	}
}

// The clock may begin its first second late, but not as late as 3 seconds. And an
// answer that takes longer than 200 ms doesn't say well enough when it was right.
func TestSetWatchNeedsAClockThatRuns(t *testing.T) {
	stands := message("clock_failed", "The Flipper's clock stands still.",
		"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.",
		"device: the Flipper's clock showed the same second for 3 seconds")
	slow := message("clock_failed", "The Flipper answered too slowly, so its clock can't be checked.",
		"Try again.", "device: the Flipper took longer than 200 ms to say what its clock shows")
	for _, test := range []struct {
		name     string
		held     time.Duration
		slowly   time.Duration // for the second question
		wantArgs string        // empty if the app must not start
		want     device.Event
	}{
		{"late", 1900 * time.Millisecond, 0, "wwvb1,20698102", device.Event{Type: device.EventFocusRemote}},
		{"too late", 2100 * time.Millisecond, 0, "", stands},
		{"never", time.Hour, 0, "", stands},
		{"slow answer", 0, 200 * time.Millisecond, "wwvb1,20700002", device.Event{Type: device.EventFocusRemote}},
		{"too slow answer", 0, 201 * time.Millisecond, "", slow},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := withWatch(t, zone(5, 45))
				b.flipper.HoldClock(test.held)
				b.slowly(2, 2, test.slowly)
				tab.SetWatch(test.wantArgs)
				b.wait(5 * time.Second)
				tab.mustGet(test.want)
				tab.mustLaunch(nil)
				tab.mustBeLive()
				if test.wantArgs == "" {
					b.mustHaveStarted()
				} else {
					b.mustHaveStarted(watchPath)
				}
			})
		})
	}
}

// Opened from the list, the app gets the time too. Without it, it could only say
// that the manager must start it, which the manager just did.
func TestSetWatchFromTheList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(5, 45))
		tab.wantWatch("wwvb1,20700002")
		tab.Tab.Launch(watchPath)
		b.wait(3 * time.Second)
		tab.mustGet(device.Event{Type: device.EventFocusRemote})
		b.mustHaveStarted(watchPath)
	})
}

// While the Mac sleeps, the Flipper's clock runs on. The next answer is quick, but
// nobody knows when the second began that it shows.
func TestSetWatchAfterAPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(5, 45))
		questions := 0
		b.onRequest(func(request *flipperpb.Main) {
			if request.GetSystemGetDatetimeRequest() == nil {
				return
			}
			if questions++; questions == 2 {
				b.flipper.HoldClock(-2 * time.Second)
			}
		})
		tab.SetWatch("")
		b.wait(5 * time.Second)
		tab.mustGet(message("clock_failed", "The Flipper answered too slowly, so its clock can't be checked.",
			"Try again.", "device: the Flipper took longer than 200 ms to say what its clock shows"))
		b.mustHaveStarted()
	})
}

// The Flipper's clock begins with the year 2000. In this zone the Mac's hasn't come
// to that yet.
func TestSetWatchWhenTheFlipperRefusesTheTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startAt(t, time.Now().In(zone(-3, -30)))
		b.flipper.SetWatchApp(true)
		tab := b.open()
		b.wait(time.Second)
		asked := false
		b.onRequest(func(request *flipperpb.Main) { asked = asked || request.GetSystemGetDatetimeRequest() != nil })
		tab.SetWatch("")
		b.wait(2 * time.Second)
		tab.mustGet(message("clock_failed", "The Flipper didn't accept your Mac's time.",
			"Check the date and time on your Mac, then try again.", "session: set the clock: the Flipper answered ERROR_INVALID_PARAMETERS"))
		tab.mustLaunch(nil)
		tab.mustBeLive()
		b.mustHaveStarted()
		if asked {
			t.Error("the manager asks for the time that the Flipper refused")
		}
	})
}

// The page offers this without the app too, so the message says how to install it.
func TestSetWatchWithoutTheApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(-3, -30))
		b.flipper.SetWatchApp(false)
		tab.SetWatch("wwvb1,-12599998")
		b.wait(3 * time.Second)
		tab.mustGet(message("app_missing", "The Set My Watch app isn't on the Flipper's SD card.",
			"Install it as the setup guide (docs/setup.md) says, then try again.", ""))
		tab.mustLaunch(nil)
		tab.mustBeLive()
	})
}

// The console could say why the app can't start, but it would start it without the time.
func TestSetWatchDoesNotMatchTheFirmware(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(0, 0))
		b.flipper.SetApps([]fakeflipper.App{{Path: watchPath, Name: "Set My Watch", StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START}})
		tab.SetWatch("wwvb1,2")
		b.wait(3 * time.Second)
		tab.mustGet(message("start_failed", "Set My Watch doesn't match the Flipper's firmware.",
			"Rebuild it for firmware 1.5.1, install it again, then try again.", "session: the app cannot start"))
		tab.mustLaunch(nil)
		tab.mustBeLive()
		b.mustHaveStarted(watchPath)
	})
}

func TestSetWatchWhileLocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(0, 0))
		b.flipper.SetKeypadLock(true)
		tab.SetWatch("")
		b.wait(3 * time.Second)
		tab.mustGet(message("locked", "The Flipper is locked.", "Press Back three times quickly on the live screen, then try again.", ""))
		tab.mustLaunch(nil)
		b.mustHaveStarted()
	})
}

func TestSetWatchWhileAnotherAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(0, 0))
		b.flipper.OpenApp("Sub-GHz")
		tab.SetWatch("wwvb1,2")
		b.wait(time.Second)
		tab.mustGet(confirm(device.Confirm{ID: "1", Target: "Set My Watch", CloseApp: true, OpenName: "Sub-GHz"}))
		tab.Answer("1", true)
		b.wait(4 * time.Second)
		tab.mustGet(device.Event{Type: device.EventFocusRemote})
		tab.mustHaveApp(true, "Set My Watch")
		b.mustHaveStarted(watchPath)
	})
}

// The app takes the time only when it starts.
func TestSetWatchWhileItIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withWatch(t, zone(0, 0))
		b.flipper.OpenApp("Set My Watch")
		tab.SetWatch("")
		b.wait(3 * time.Second)
		tab.mustGet(message("cannot_close", "Set My Watch is already open on the Flipper.",
			"Press Back on the live screen until it closes, then try again.", ""))
		tab.mustLaunch(nil)
		b.mustHaveStarted()
	})
}

// The connection may be lost while the manager looks at the clock.
func TestSetWatchIsInterrupted(t *testing.T) {
	for name, happens := range map[string]func(*bench){
		"unplugged":       func(b *bench) { b.flipper.Unplug() },
		"silent":          func(b *bench) { b.flipper.SetSilent(true) },
		"manager stopped": func(b *bench) { b.cancel() },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, tab := withWatch(t, zone(0, 0))
				b.onRequest(func(request *flipperpb.Main) {
					if request.GetSystemGetDatetimeRequest() != nil {
						happens(b)
					}
				})
				tab.SetWatch("")
				b.wait(7 * time.Second)
				got := tab.look().events
				if len(got) != 1 || got[0].Message == nil || got[0].Message.Code != "launch_interrupted" ||
					got[0].Message.Next != "If Set My Watch isn't open when the Flipper is back, try again." {
					t.Errorf("the tab gets %s, want a message that the launch was interrupted", fmt.Sprint(plainJSON(got)))
				}
				b.mustHaveStarted()
			})
		})
	}
}
