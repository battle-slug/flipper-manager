package device

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// next waits for what is new for a tab.
func next(t *testing.T, tab *Tab) Update {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()
	update, err := tab.Next(ctx)
	if err != nil {
		t.Fatalf("Next = %v, want something new", err)
	}
	return update
}

// mustGet compares everything that is new for a tab.
func mustGet(t *testing.T, tab *Tab, want Update) {
	t.Helper()
	if got := next(t, tab); !reflect.DeepEqual(got, want) {
		t.Errorf("the tab got\n\t%s\nwant\n\t%s", text(got), text(want))
	}
}

func text(u Update) string {
	state, _ := json.Marshal(u.State)
	events, _ := json.Marshal(u.Events)
	return fmt.Sprintf("state %s, picture %s, events %s", state, pictureText(u.Frame), events)
}

func pictureText(f *session.Frame) string {
	if f == nil {
		return "none"
	}
	return fmt.Sprintf("%v %d...", f.Orientation, f.Pixels[:3])
}

// picture returns a picture that differs from those for other numbers.
func picture(n byte) *session.Frame {
	return &session.Frame{Orientation: 2, Pixels: [1024]byte{n, 0xff, n}}
}

func TestNewTabGetsTheStateAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		mustGet(t, New(nil).Open(), Update{State: &State{Phase: Searching, Apps: []App{}, Screen: ScreenOff}})
		if waited := time.Since(start); waited != 0 {
			t.Errorf("Next took %v, want no wait", waited)
		}
	})
}

// mustWait fails the test if anything is new for a tab.
func mustWait(t *testing.T, tab *Tab) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()
	if got, err := tab.Next(ctx); err != context.DeadlineExceeded {
		t.Errorf("Next = %s, %v, want it to wait", text(got), err)
	}
}

func TestNextWaitsWhileNothingIsNew(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := New(nil).Open()
		next(t, tab)
		mustWait(t, tab)
	})
}

func TestChangedStateReachesAWaitingTab(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		tab := s.Open()
		next(t, tab)
		time.AfterFunc(time.Second, func() {
			s.update(func(state *State) { state.Phase = Connecting })
		})
		mustGet(t, tab, Update{State: &State{Phase: Connecting, Apps: []App{}, Screen: ScreenOff}})
	})
}

func TestUnchangedStateIsNotSentAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		full := func(state *State) {
			*state = State{
				Phase:       Ready,
				Problem:     &Message{Code: "a"},
				Note:        &Message{Code: "b"},
				Device:      &Info{Name: "Testname", Firmware: "1.5.1"},
				Battery:     &Battery{Level: 80, State: "charging"},
				Storage:     &Storage{Total: 2, Free: 1},
				Apps:        []App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"}},
				AppsProblem: &Message{Code: "c"},
				AppOpen:     true,
				AppName:     "NFC",
				Locked:      true,
				Screen:      ScreenLive,
				Launch:      &Progress{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", Step: StepStarting},
			}
		}
		s.update(full)
		tab := s.Open()
		next(t, tab)
		s.update(full) // equal, but made anew
		mustWait(t, tab)
	})
}

// The worker may write through the pointers in the state, and it may go on using
// a list that it put in.
func TestWhatATabGotNeverChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		apps := []App{{Name: "before"}}
		s.update(func(state *State) {
			state.Problem = &Message{Text: "before"}
			state.Note = &Message{Text: "before"}
			state.Device = &Info{Name: "before"}
			state.Battery = &Battery{State: "before"}
			state.Storage = &Storage{Free: 1}
			state.Apps = apps
			state.AppsProblem = &Message{Text: "before"}
			state.Launch = &Progress{Name: "before"}
		})
		got := next(t, s.Open())
		s.update(func(state *State) {
			state.Problem.Text = "after"
			state.Note.Text = "after"
			state.Device.Name = "after"
			state.Battery.State = "after"
			state.Storage.Free = 2
			state.Apps[0].Name = "after"
			state.AppsProblem.Text = "after"
			state.Launch.Name = "after"
		})
		want := Update{State: &State{
			Phase:       Searching,
			Problem:     &Message{Text: "before"},
			Note:        &Message{Text: "before"},
			Device:      &Info{Name: "before"},
			Battery:     &Battery{State: "before"},
			Storage:     &Storage{Free: 1},
			Apps:        []App{{Name: "before"}},
			AppsProblem: &Message{Text: "before"},
			Screen:      ScreenOff,
			Launch:      &Progress{Name: "before"},
		}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("after a change the tab has\n\t%s\nwant\n\t%s", text(got), text(want))
		}
	})
}

// The page reads the list without a check for null.
func TestAppsAreNeverNil(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		tab := s.Open()
		next(t, tab)
		s.update(func(state *State) { *state = State{Phase: Connecting, Screen: ScreenOff} })
		mustGet(t, tab, Update{State: &State{Phase: Connecting, Apps: []App{}, Screen: ScreenOff}})
		mustWait(t, tab)
	})
}

func TestSlowTabGetsOnlyTheNewestState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		tab := s.Open()
		next(t, tab)
		s.update(func(state *State) { state.Phase = Connecting })
		s.update(func(state *State) { state.Phase = Ready })
		mustGet(t, tab, Update{State: &State{Phase: Ready, Apps: []App{}, Screen: ScreenOff}})
		mustWait(t, tab)
		s.update(func(state *State) { state.Locked = true })
		s.update(func(state *State) { state.Locked = false })
		mustWait(t, tab) // it has the newest state already
	})
}

func TestCancelledNextReturnsNothingAndLosesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := New(nil).Open()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if got, err := tab.Next(ctx); err != context.Canceled {
			t.Errorf("Next = %s, %v, want context.Canceled", text(got), err)
		}
		mustGet(t, tab, Update{State: &State{Phase: Searching, Apps: []App{}, Screen: ScreenOff}})
	})
}

func TestPictureReachesNewAndWaitingTabs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		waiting := s.Open()
		next(t, waiting)
		time.AfterFunc(time.Second, func() { s.show(*picture(1)) })
		mustGet(t, waiting, Update{Frame: picture(1)})
		mustWait(t, waiting)
		mustGet(t, s.Open(), Update{State: readyState(nil), Frame: picture(1)})
	})
}

func TestSlowTabGetsOnlyTheNewestPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab := s.Open()
		next(t, tab)
		s.show(*picture(1))
		s.show(*picture(2))
		mustGet(t, tab, Update{Frame: picture(2)})
		mustWait(t, tab)
	})
}

// A picture can come just before the state says that the screen is live, and it
// can come until the session has ended.
func TestNoPictureWhileTheScreenIsOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		tab := s.Open()
		next(t, tab)
		s.show(*picture(1))
		mustWait(t, tab)
		s.update(func(state *State) { state.Screen = ScreenLive })
		mustGet(t, tab, Update{State: &State{Phase: Searching, Apps: []App{}, Screen: ScreenLive}, Frame: picture(1)})
		s.update(func(state *State) { state.Screen = ScreenPaused })
		s.show(*picture(2))
		mustGet(t, tab, Update{State: &State{Phase: Searching, Apps: []App{}, Screen: ScreenPaused}, Frame: picture(2)})
		s.update(func(state *State) { state.Screen = ScreenOff })
		s.show(*picture(3))
		mustGet(t, tab, Update{State: &State{Phase: Searching, Apps: []App{}, Screen: ScreenOff}})
		mustWait(t, tab)
	})
}

// After a reconnect the Flipper often shows the same picture as before.
func TestHiddenPictureIsGoneUntilTheNextOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		seen, slow := s.Open(), s.Open()
		next(t, slow)
		s.show(*picture(1))
		next(t, seen)
		s.hide()
		mustWait(t, seen)
		mustWait(t, slow)
		mustGet(t, s.Open(), Update{State: readyState(nil)})
		s.show(*picture(1))
		mustGet(t, seen, Update{Frame: picture(1)})
		mustGet(t, slow, Update{Frame: picture(1)})
	})
}

// The state is ready a moment before the first new picture is there. An old one
// would show for that moment, which is too short to see it in a tab here.
func TestNoPictureIsLeftAfterAConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		flipper := fakeflipper.New()
		s := New(flipper.Host())
		ctx, stop := context.WithCancel(t.Context())
		var worker sync.WaitGroup
		worker.Go(func() { s.Run(ctx) })
		defer worker.Wait()
		defer stop()
		picture := func() *session.Frame {
			time.Sleep(time.Second)
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.frame
		}
		s.Open()
		if picture() == nil {
			t.Error("there is no picture while the Flipper is ready")
		}
		flipper.Unplug()
		if picture() != nil {
			t.Error("there is still a picture after the cable was pulled")
		}
	})
}

// Otherwise a tab could change what another tab shows, or which apps the service
// lets people launch.
func TestTabsShareNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		s.show(*picture(1))
		first := next(t, s.Open())
		first.State.Apps[0].Name = "changed"
		first.Frame.Pixels[0] = 9
		mustGet(t, s.Open(), Update{State: readyState(nil), Frame: picture(1)})
	})
}

func TestEventsReachOnlyTheirTabInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		tab, other := s.Open(), s.Open()
		next(t, tab)
		next(t, other)
		focus := Event{Type: EventFocusRemote}
		message := Event{Type: EventMessage, Message: &Message{Code: "busy"}}

		time.AfterFunc(time.Second, func() { s.send(tab, focus) })
		mustGet(t, tab, Update{Events: []Event{focus}})

		s.send(tab, message)
		s.send(tab, focus)
		s.send(tab, focus)
		mustGet(t, tab, Update{Events: []Event{message, focus, focus}})
		mustWait(t, tab)
		mustWait(t, other)
	})
}

// mustEnd fails the test unless Next returns because the tab is closed.
func mustEnd(t *testing.T, tab *Tab) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()
	if got, err := tab.Next(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("Next = %s, %v, want an error because the tab is closed", text(got), err)
	}
}

func TestNextEndsWhenTheTabIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab, other := s.Open(), s.Open()
		next(t, tab)
		next(t, other)
		time.AfterFunc(time.Second, tab.Close)
		mustEnd(t, tab)
		s.show(*picture(1))
		mustEnd(t, tab) // nothing more, even if there is something new
		mustGet(t, other, Update{Frame: picture(1)})
	})
}

// connect starts a session with a made-up Flipper and connects the keys of a
// service to it.
func connect(t *testing.T, s *Service) (*fakeflipper.Flipper, *session.Session) {
	t.Helper()
	flipper := fakeflipper.New()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ports, err := flipper.Host().Find(t.Context())
	must(err)
	port, err := flipper.Host().Open(ports[0])
	must(err)
	stream := usb.NewStream(port)
	t.Cleanup(func() { _ = stream.Close() })
	shell, err := console.Open(t.Context(), stream)
	must(err)
	must(shell.StartSession(t.Context()))
	running, err := session.Start(t.Context(), stream, s.show)
	must(err)
	t.Cleanup(running.Stop)
	s.keys.Start(running)
	t.Cleanup(s.keys.Pause)
	return flipper, running
}

// mustHold compares the keys that the Flipper takes for pressed.
func mustHold(t *testing.T, flipper *fakeflipper.Flipper, want ...flipperpb.InputKey) {
	t.Helper()
	synctest.Wait()
	if got := flipper.HeldKeys(); !slices.Equal(got, want) {
		t.Errorf("the Flipper takes %v for pressed, want %v", got, want)
	}
}

func TestKeysReachTheFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		flipper, _ := connect(t, s)
		tab := s.Open()
		tab.Key(flipperpb.InputKey_UP, true)
		tab.Key(flipperpb.InputKey_OK, true)
		mustHold(t, flipper, flipperpb.InputKey_UP, flipperpb.InputKey_OK)
		tab.Key(flipperpb.InputKey_UP, false)
		mustHold(t, flipper, flipperpb.InputKey_OK)
	})
}

func TestTabsReleaseOnlyTheirOwnKeys(t *testing.T) {
	for name, release := range map[string]func(*Tab){
		"key up":       func(tab *Tab) { tab.Key(flipperpb.InputKey_UP, false); tab.Key(flipperpb.InputKey_OK, false) },
		"release keys": (*Tab).ReleaseKeys,
		"close":        (*Tab).Close,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := New(nil)
				flipper, _ := connect(t, s)
				first, second := s.Open(), s.Open()
				first.Key(flipperpb.InputKey_UP, true)
				second.Key(flipperpb.InputKey_OK, true)
				release(first)
				mustHold(t, flipper, flipperpb.InputKey_OK)
				release(second)
				mustHold(t, flipper)
			})
		})
	}
}

// A message of the tab can still be on its way when it closes. Nobody would
// ever release a key pressed after that.
func TestClosedTabCannotPressKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil)
		flipper, _ := connect(t, s)
		tab := s.Open()
		tab.Close()
		tab.Key(flipperpb.InputKey_OK, true)
		mustHold(t, flipper)
	})
}

// mustAsk fails the test unless the worker is told to look, exactly once.
func mustAsk(t *testing.T, s *Service) {
	t.Helper()
	select {
	case <-s.asked:
	default:
		t.Error("the worker was not told to look")
	}
	mustNotAsk(t, s)
}

// mustNotAsk fails the test if the worker is told to look.
func mustNotAsk(t *testing.T, s *Service) {
	t.Helper()
	select {
	case <-s.asked:
		t.Error("the worker was told to look for nothing")
	default:
	}
}

func TestWorkerLearnsHowManyTabsAreOpen(t *testing.T) {
	s := New(nil)
	mustNotAsk(t, s)
	if n := s.tabCount(); n != 0 {
		t.Errorf("%d tabs are open, want 0", n)
	}
	first := s.Open()
	mustAsk(t, s)
	s.Open()
	mustAsk(t, s)
	if n := s.tabCount(); n != 2 {
		t.Errorf("%d tabs are open, want 2", n)
	}
	first.Close()
	mustAsk(t, s)
	first.Close() // again, which changes nothing
	mustNotAsk(t, s)
	if n := s.tabCount(); n != 1 {
		t.Errorf("%d tabs are open, want 1", n)
	}
}

func TestRetryCountsOnlyWhenAnUpdateIsNeeded(t *testing.T) {
	for _, phase := range []Phase{Searching, Blocked, Connecting, UpdateNeeded, Ready} {
		s := New(nil)
		s.update(func(state *State) { state.Phase = phase })
		tab := s.Open()
		mustAsk(t, s)
		tab.Retry()
		tab.Retry()
		if phase != UpdateNeeded {
			mustNotAsk(t, s)
			if got := s.phase(); got != phase {
				t.Errorf("Retry changed the phase from %s to %s", phase, got)
			}
			continue
		}
		mustAsk(t, s)
		if got := s.phase(); got != Searching {
			t.Errorf("after Retry the phase is %s, want searching", got)
		}
	}
}

func TestRefreshCountsOnlyWhenReady(t *testing.T) {
	for _, phase := range []Phase{Searching, Blocked, Connecting, UpdateNeeded, Ready} {
		s := New(nil)
		s.update(func(state *State) { state.Phase = phase })
		tab := s.Open()
		mustAsk(t, s)
		tab.RefreshApps()
		if phase != Ready {
			mustNotAsk(t, s)
			if got := s.take(); got.refresh {
				t.Errorf("RefreshApps counted while %s", phase)
			}
			continue
		}
		mustAsk(t, s)
		if got := s.take(); !got.refresh {
			t.Errorf("take = %+v while %s, want refresh", got, phase)
		}
		if got := s.take(); got.refresh {
			t.Error("the same RefreshApps was taken twice")
		}
	}
}

var (
	nfc    = App{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"}
	remote = App{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote (USB)", TakesUSB: true}
	u2f    = App{Path: "/ext/apps/USB/u2f.fap", Name: "U2F", Unavailable: "Needs the USB connection."}
	reader = App{Path: "/ext/apps/USB/sd_card_reader.fap", Name: "SD Card Reader", TakesUSB: true, Lends: true}
)

// newReady returns a service that is connected and has four apps.
func newReady() *Service {
	s := New(nil)
	s.update(func(state *State) {
		*state = State{Phase: Ready, Screen: ScreenLive, Apps: []App{nfc, remote, u2f, reader}}
	})
	return s
}

// readyState is what a tab of newReady shows during a launch, or without one.
func readyState(progress *Progress) *State {
	return &State{Phase: Ready, Screen: ScreenLive, Apps: []App{nfc, remote, u2f, reader}, Launch: progress}
}

func TestLaunchIsShownToAllTabsAndTakenOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab, other := s.Open(), s.Open()
		mustAsk(t, s)
		next(t, tab)
		next(t, other)
		time.AfterFunc(time.Second, func() { tab.Launch(nfc.Path) })
		checking := &Progress{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", Step: StepChecking}
		mustGet(t, tab, Update{State: readyState(checking)})
		mustGet(t, other, Update{State: readyState(checking)})
		mustAsk(t, s)
		if got, want := s.take(), (requests{launch: &launch{tab: tab, app: nfc}}); !reflect.DeepEqual(got, want) {
			t.Errorf("take = %+v, want the launch of NFC", got)
		}
		if got := s.take(); got.launch != nil {
			t.Error("the same launch was taken twice")
		}
	})
}

func TestLaunchesThatDoNotCount(t *testing.T) {
	for name, path := range map[string]string{
		"unknown app":     "/ext/apps/NFC/other.fap",
		"no path":         "",
		"unavailable app": u2f.Path,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newReady()
				tab := s.Open()
				mustAsk(t, s)
				next(t, tab)
				tab.Launch(path)
				mustWait(t, tab)
				mustNotAsk(t, s)
				if got := s.take(); got.launch != nil {
					t.Errorf("the worker got a launch of %q", got.launch.app.Path)
				}
			})
		})
	}
}

func TestOnlyOneLaunchAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab, other := s.Open(), s.Open()
		tab.Launch(nfc.Path)
		mustAsk(t, s)
		mustGet(t, tab, Update{State: readyState(&Progress{Path: nfc.Path, Name: "NFC", Step: StepChecking})})
		tab.Launch(nfc.Path) // a double click
		other.Launch(remote.Path)
		mustNotAsk(t, s)
		if got := s.take(); got.launch == nil || got.launch.tab != tab || got.launch.app != nfc {
			t.Errorf("take = %+v, want the first launch", got)
		}
		tab.Launch(remote.Path) // the worker has begun, but is not done
		mustNotAsk(t, s)
		mustWait(t, tab)

		s.update(func(state *State) { state.Launch = nil })
		other.Launch(remote.Path)
		mustAsk(t, s)
		if got := s.take(); got.launch == nil || got.launch.tab != other || got.launch.app != remote {
			t.Errorf("take = %+v, want the launch after the first one has ended", got)
		}
	})
}

func TestQuestionReachesTheTabThatLaunched(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab, other := s.Open(), s.Open()
		tab.Launch(remote.Path)
		next(t, tab)
		next(t, other)
		time.AfterFunc(time.Second, func() { s.ask(s.take().launch, true, "Sub-GHz") })
		mustGet(t, tab, Update{State: readyState(nil), Events: []Event{{
			Type: EventConfirm,
			Confirm: &Confirm{
				ID:       "1",
				Target:   "Remote (USB)",
				CloseApp: true,
				OpenName: "Sub-GHz",
				TakesUSB: true,
			},
		}}})
		mustGet(t, other, Update{State: readyState(nil)})

		tab.Launch(nfc.Path)
		next(t, tab)
		s.ask(s.take().launch, false, "")
		if got := next(t, tab); len(got.Events) != 1 || !reflect.DeepEqual(got.Events[0].Confirm, &Confirm{ID: "2", Target: "NFC"}) {
			t.Errorf("the tab got %s, want a question with a new ID", text(got))
		}
	})
}

// asked returns a ready service and a tab whose launch of an app waits for the
// answer to question 1.
func asked(t *testing.T, app App, closeApp bool, openName string) (*Service, *Tab) {
	t.Helper()
	s := newReady()
	tab := s.Open()
	tab.Launch(app.Path)
	mustAsk(t, s)
	s.ask(s.take().launch, closeApp, openName)
	next(t, tab)
	return s, tab
}

func TestYesLetsTheLaunchGoOn(t *testing.T) {
	for name, test := range map[string]struct {
		app      App
		closeApp bool
		openName string
		step     Step
	}{
		"close an app":             {nfc, true, "Sub-GHz", StepClosing},
		"close an app and use USB": {remote, true, "", StepClosing},
		"use USB":                  {remote, false, "", StepChecking},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, tab := asked(t, test.app, test.closeApp, test.openName)
				time.AfterFunc(time.Second, func() { tab.Answer("1", true) })
				mustGet(t, tab, Update{State: readyState(&Progress{Path: test.app.Path, Name: test.app.Name, Step: test.step})})
				mustAsk(t, s)
				got := s.take().yes
				if got == nil || got.launch.tab != tab || got.launch.app != test.app || got.CloseApp != test.closeApp || got.OpenName != test.openName {
					t.Errorf("the worker got the yes %+v, want one to this question", got)
				}
				tab.Launch(nfc.Path) // ignored, because the first launch goes on
				mustNotAsk(t, s)
			})
		})
	}
}

// The page may still read the question when Run has already got it back.
func TestTabKeepsTheQuestionItGot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab := s.Open()
		tab.Launch(nfc.Path)
		s.ask(s.take().launch, true, "Sub-GHz")
		got := next(t, tab).Events[0].Confirm
		tab.Answer("1", true)
		s.take().yes.OpenName = "changed"
		if got.OpenName != "Sub-GHz" {
			t.Errorf("the question the tab got now names %q, want Sub-GHz", got.OpenName)
		}
	})
}

func TestNoEndsTheLaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tab := asked(t, nfc, true, "Sub-GHz")
		tab.Answer("1", false)
		mustWait(t, tab)
		mustNotAsk(t, s) // there is nothing left to do
		if s.question != nil {
			t.Error("the question still waits after a no")
		}
		tab.Launch(nfc.Path)
		mustAsk(t, s)
		if got := s.take(); got.launch == nil || got.yes != nil {
			t.Errorf("take = %+v, want a new launch", got)
		}
	})
}

func TestAnswersThatDoNotCount(t *testing.T) {
	for name, answer := range map[string]func(s *Service, tab *Tab){
		"wrong ID":          func(s *Service, tab *Tab) { tab.Answer("2", true) },
		"no ID":             func(s *Service, tab *Tab) { tab.Answer("", true) },
		"another tab":       func(s *Service, tab *Tab) { s.Open().Answer("1", true) },
		"nothing was asked": func(s *Service, tab *Tab) { tab.Answer("1", false); s.take(); tab.Answer("1", true) },
		"connection lost": func(s *Service, tab *Tab) {
			s.update(func(state *State) { *state = State{Phase: Searching, Screen: ScreenOff} })
			tab.Answer("1", true)
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, tab := asked(t, nfc, true, "Sub-GHz")
				answer(s, tab)
				if got := s.take().yes; got != nil {
					t.Errorf("the worker got the yes %+v", got)
				}
				if got := next(t, s.Open()).State.Launch; got != nil {
					t.Errorf("the state shows the launch %+v", got)
				}
			})
		})
	}
}

func TestWrongAnswerLeavesTheQuestionOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tab := asked(t, nfc, true, "Sub-GHz")
		tab.Answer("2", false)
		s.Open().Answer("1", false)
		tab.Answer("1", true)
		if s.take().yes == nil {
			t.Error("the yes of the tab that was asked did not count")
		}
	})
}

func TestNewLaunchWithdrawsTheQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tab := asked(t, nfc, true, "Sub-GHz")
		other := s.Open()
		next(t, other)
		other.Launch(remote.Path)
		checking := readyState(&Progress{Path: remote.Path, Name: "Remote (USB)", Step: StepChecking})
		mustGet(t, tab, Update{State: checking, Events: []Event{{Type: EventConfirmClosed, ID: "1"}}})
		mustGet(t, other, Update{State: checking})
		tab.Answer("1", true)
		if got := s.take(); got.yes != nil || got.launch == nil || got.launch.tab != other {
			t.Errorf("take = %+v, want only the launch of the other tab", got)
		}
	})
}

func TestLendWithdrawsTheQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tab := asked(t, nfc, true, "Sub-GHz")
		other := s.Open()
		next(t, other)
		other.Lend()
		checking := readyState(&Progress{Path: reader.Path, Name: "SD Card Reader", Step: StepChecking})
		mustGet(t, tab, Update{State: checking, Events: []Event{{Type: EventConfirmClosed, ID: "1"}}})
		mustGet(t, other, Update{State: checking})
		tab.Answer("1", true)
		if got := s.take(); got.yes != nil || got.launch == nil || got.launch.tab != other || !got.launch.lend {
			t.Errorf("take = %+v, want only the lend of the other tab", got)
		}
	})
}

// Set My Watch need not be in the list, but the Flipper must be ready, and no other
// launch under way.
func TestSetWatchThatDoesNotCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab := s.Open()
		mustAsk(t, s)
		s.update(func(state *State) { state.Phase = Connecting })
		tab.SetWatch()
		mustNotAsk(t, s)
		s.update(func(state *State) { state.Phase, state.Launch = Ready, &Progress{} })
		tab.SetWatch()
		mustNotAsk(t, s)
		s.update(func(state *State) { state.Launch = nil })
		tab.SetWatch()
		mustAsk(t, s)
		if got := s.take(); got.launch == nil || got.launch.app.Path != "/ext/apps/Tools/set_my_watch.fap" || !got.launch.watch {
			t.Errorf("take = %+v, want a launch of Set My Watch", got)
		}
	})
}

// A lend needs the SD Card Reader in the list, and no other launch under way.
func TestLendsThatDoNotCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab := s.Open()
		mustAsk(t, s)
		s.update(func(state *State) { state.Apps = []App{nfc, remote, u2f} })
		next(t, tab)
		tab.Lend()
		mustWait(t, tab)
		mustNotAsk(t, s)
		if got := s.take(); got.launch != nil {
			t.Errorf("the worker got a lend without the reader: %+v", got.launch)
		}

		s.update(func(state *State) { state.Apps = []App{nfc, remote, u2f, reader} })
		tab.Launch(nfc.Path)
		mustAsk(t, s)
		next(t, tab)
		tab.Lend()
		mustWait(t, tab)
		mustNotAsk(t, s)
		if got := s.take(); got.launch == nil || got.launch.app != nfc || got.launch.lend {
			t.Errorf("take = %+v, want the launch of NFC alone", got)
		}
	})
}

func TestWorkerWithdrawsTheQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tab := asked(t, nfc, true, "Sub-GHz")
		time.AfterFunc(time.Second, s.withdraw)
		mustGet(t, tab, Update{Events: []Event{{Type: EventConfirmClosed, ID: "1"}}})
		tab.Answer("1", true)
		if got := s.take().yes; got != nil {
			t.Errorf("the worker got the yes %+v to a question that was withdrawn", got)
		}
		s.withdraw() // nothing is left to withdraw
		mustWait(t, tab)
	})
}

func TestClosingATabDropsItsQuestion(t *testing.T) {
	s, tab := asked(t, nfc, true, "Sub-GHz")
	other := s.Open()
	other.Close() // has no question, so the one of the first tab stays
	if s.question == nil {
		t.Error("the question is gone, though its tab is open")
	}
	tab.Close()
	tab.Answer("1", true)
	if got := s.take().yes; got != nil {
		t.Errorf("the worker got the yes %+v from a closed tab", got)
	}
	if s.question != nil {
		t.Error("a question waits for a tab that is closed")
	}
}

func TestClosedTabAsksForNothing(t *testing.T) {
	for name, ask := range map[string]func(tab *Tab){
		"launch":       func(tab *Tab) { tab.Launch(nfc.Path) },
		"lend":         (*Tab).Lend,
		"set watch":    (*Tab).SetWatch,
		"refresh apps": (*Tab).RefreshApps,
		"retry": func(tab *Tab) {
			tab.service.update(func(state *State) { state.Phase = UpdateNeeded })
			tab.Retry()
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newReady()
			tab := s.Open()
			tab.Close()
			mustAsk(t, s)
			ask(tab)
			mustNotAsk(t, s)
			if got := s.take(); got != (requests{}) {
				t.Errorf("take = %+v, want nothing", got)
			}
		})
	}
}

// Nobody is left to answer, so nothing may wait for an answer.
func TestLaunchOfAClosedTabEndsInsteadOfAsking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		tab, other := s.Open(), s.Open()
		tab.Launch(nfc.Path)
		next(t, other)
		tab.Close()
		s.ask(s.take().launch, true, "Sub-GHz")
		mustGet(t, other, Update{State: readyState(nil)})
		if s.question != nil {
			t.Error("a question waits for a tab that is closed")
		}
	})
}

func TestRunLastsUntilItsContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()
		start := time.Now()
		New(nil).Run(ctx)
		if ran := time.Since(start); ran != time.Hour {
			t.Errorf("Run returned after %v, want 1h, when its context ended", ran)
		}
	})
}

func TestNobodyWaitsForAFlipperThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		flipper, _ := connect(t, s)
		tab := s.Open()
		flipper.StopReading(true)
		tab.Key(flipperpb.InputKey_OK, true)
		paused := make(chan struct{})
		go func() {
			s.keys.Pause() // waits until the write of the key has failed
			close(paused)
		}()
		synctest.Wait()

		start := time.Now()
		s.Open().Close()
		tab.Key(flipperpb.InputKey_UP, true)
		tab.Key(flipperpb.InputKey_OK, false)
		tab.ReleaseKeys()
		tab.Launch(nfc.Path)
		tab.Answer("1", true)
		tab.RefreshApps()
		tab.Retry()
		next(t, tab)
		tab.Close()
		if waited := time.Since(start); waited != 0 {
			t.Errorf("the calls took %v, want no wait", waited)
		}
		select {
		case <-paused:
			t.Error("Pause has returned, so this test proves nothing")
		default:
		}
		<-paused
	})
}

// tally counts how questions ended.
type tally struct {
	mu        sync.Mutex
	ends      map[string]int // by ID, without those that got a no
	yes, no   int
	withdrawn int
}

func (c *tally) refused() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.no++
}

func (c *tally) ended(id string, way *int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ends[id]++
	*way++
}

func TestManyTabsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReady()
		flipper, _ := connect(t, s)
		count := &tally{ends: make(map[string]int)}
		ctx, stop := context.WithCancel(t.Context())
		var worker, people sync.WaitGroup
		worker.Go(func() { work(t, ctx, s, count) })
		for n := range uint64(8) {
			people.Go(func() {
				random := rand.New(rand.NewPCG(1, n))
				for range 100 {
					use(t, s.Open(), random, count)
				}
			})
		}
		people.Wait()
		stop()
		worker.Wait()

		mustHold(t, flipper)
		if n := s.tabCount(); n != 0 {
			t.Errorf("%d tabs are open, want 0", n)
		}
		if s.question != nil {
			t.Errorf("question %s still waits after all tabs were closed", s.question.ID)
		}
		for id, n := range count.ends {
			if n != 1 {
				t.Errorf("question %s ended %d times", id, n)
			}
		}
		if count.yes < 10 || count.no < 10 || count.withdrawn < 10 {
			t.Errorf("only %d yes, %d no and %d withdrawn, too few to prove anything", count.yes, count.no, count.withdrawn)
		}
	})
}

// work plays the worker. Now and then it loses the connection.
func work(t *testing.T, ctx context.Context, s *Service, count *tally) {
	random := rand.New(rand.NewPCG(2, 0))
	// mustBeAlone checks that nobody gets a launch going for a while.
	mustBeAlone := func(now string) {
		time.Sleep(time.Duration(random.IntN(5)) * time.Millisecond)
		if got := s.take(); got.launch != nil || got.yes != nil {
			t.Errorf("the worker got %+v %s", got, now)
		}
	}
	finish := func(l *launch) {
		mustBeAlone("during a launch")
		s.update(func(state *State) { state.Launch = nil })
		s.send(l.tab, Event{Type: EventFocusRemote})
	}
	for {
		select {
		case <-s.asked:
		case <-ctx.Done():
			return
		}
		if n := s.tabCount(); n < 0 || n > 8 {
			t.Errorf("%d tabs are open, want at most one for each of the 8 people", n)
		}
		got := s.take()
		if phase := s.phase(); phase != Ready {
			t.Errorf("the phase is %s, although no update was needed and Retry must not count", phase)
		}
		switch {
		case got.yes != nil:
			count.ended(got.yes.ID, &count.yes)
			if got.launch != got.yes.launch {
				t.Error("a launch began while another one went on after a yes")
			}
			finish(got.launch)
		case got.launch == nil:
		case random.IntN(4) == 0:
			finish(got.launch)
		default:
			mustBeAlone("during a launch")
			s.ask(got.launch, random.IntN(2) == 0, "Sub-GHz")
		}
		s.show(*picture(byte(random.IntN(256))))
		if random.IntN(20) == 0 {
			s.update(func(state *State) { *state = State{Phase: Searching, Screen: ScreenOff} })
			s.hide()
			s.withdraw()
			s.take()
			mustBeAlone("without a connection")
			s.update(func(state *State) { *state = *readyState(nil) })
		}
	}
}

// use plays a person at a tab: it reads everything and does things at random.
func use(t *testing.T, tab *Tab, random *rand.Rand, count *tally) {
	answers := rand.New(rand.NewPCG(3, random.Uint64()))
	var reader sync.WaitGroup
	reader.Go(func() {
		for {
			update, err := tab.Next(t.Context())
			if err != nil {
				return
			}
			if state := update.State; state != nil && state.Phase != Ready && (state.Launch != nil || len(state.Apps) > 0) {
				t.Errorf("without a connection the tab got %s", text(update))
			}
			for _, event := range update.Events {
				switch event.Type {
				case EventConfirm:
					switch answers.IntN(3) {
					case 0:
						tab.Answer(event.Confirm.ID, true)
					case 1:
						tab.Answer(event.Confirm.ID, false)
						count.refused()
					}
				case EventConfirmClosed:
					count.ended(event.ID, &count.withdrawn)
				}
			}
		}
	})
	for range random.IntN(8) {
		switch random.IntN(6) {
		case 0:
			tab.Launch(nfc.Path)
		case 1:
			tab.Launch(remote.Path)
		case 2:
			tab.RefreshApps()
		case 3:
			tab.Answer(strconv.Itoa(random.IntN(1000)), true) // a guess
		case 4:
			tab.Key(flipperpb.InputKey_OK, true)
		case 5:
			tab.Retry()
		}
		time.Sleep(time.Duration(random.IntN(5)) * time.Millisecond)
	}
	var end sync.WaitGroup
	end.Go(func() { tab.Key(flipperpb.InputKey_UP, true) }) // at the same moment as Close
	end.Go(tab.Close)
	end.Wait()
	reader.Wait()
}

// A test can't put the Mac to sleep. Go's other clock, which stands still
// meanwhile, shows in the text of a time as m=.
func TestWallClockGoesOnWhileTheMacSleeps(t *testing.T) {
	if !strings.Contains(time.Now().String(), "m=") {
		t.Fatal("this test proves nothing, because Go shows the other clock in a different way")
	}
	if now := New(nil).wallClock(); strings.Contains(now.String(), "m=") {
		t.Errorf("the wall clock shows %v, which stands still while the Mac sleeps", now)
	}
}
