package device_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

// TestRandomUse mixes everything that people, the cable, the Mac and the Flipper
// can do, in random order and timing. The same seed gives the same steps.
func TestRandomUse(t *testing.T) {
	const groups, runs = 4, 75
	seen := &sightings{counts: make(map[string]int)}
	t.Run("seeds", func(t *testing.T) {
		for group := range groups {
			t.Run(strconv.Itoa(group), func(t *testing.T) {
				t.Parallel()
				for i := range runs {
					if t.Failed() {
						return
					}
					synctest.Test(t, func(t *testing.T) { randomUse(t, uint64(group*runs+i), seen) })
				}
			})
		}
	})
	for _, what := range []string{
		"searching", "blocked", "connecting", "update_needed", "ready", "live", "paused",
		"not_found", "port_in_use", "qflipper", "check_failed", "not_answering", "old_firmware", "usb_taken",
		"untested_firmware", "no_card", "no_apps", "apps_failed",
		"checking", "closing", "starting", "focus_remote", "confirm", "confirm_closed",
		"locked", "cannot_close", "start_failed", "no_memory", "app_missing", "launch_interrupted", "unexpected",
	} {
		if n := seen.counts[what]; n < 3 && !t.Failed() {
			t.Errorf("%s came up %d times in all runs, too few to prove anything", what, n)
		}
	}
}

// sightings counts what the tabs of all runs have seen.
type sightings struct {
	mu     sync.Mutex
	counts map[string]int
}

func (s *sightings) add(seen seen) {
	s.mu.Lock()
	defer s.mu.Unlock()
	note := func(message *device.Message) {
		if message != nil {
			s.counts[message.Code]++
		}
	}
	for _, state := range seen.states {
		s.counts[string(state.Phase)]++
		s.counts[string(state.Screen)]++
		if state.Launch != nil {
			s.counts[string(state.Launch.Step)]++
		}
		note(state.Problem)
		note(state.Note)
		note(state.AppsProblem)
	}
	for _, event := range seen.events {
		s.counts[string(event.Type)]++
		note(event.Message)
	}
}

// world is a bench in which things happen at random.
type world struct {
	*bench
	random *rand.Rand
	seen   *sightings
	began  time.Time
	steps  []string
	tabs   []*viewer
	empty  time.Time // since when no tab is open
	broken []fault
}

// fault is something that does not work for a while.
type fault struct {
	name string
	cure func()
}

func randomUse(t *testing.T, seed uint64, seen *sightings) {
	w := &world{bench: start(t), random: rand.New(rand.NewPCG(seed, 0)), seen: seen, began: time.Now()}
	w.mayRestart, w.mac.repeatable = true, true
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("this was seed %d with the steps\n\t%s", seed, strings.Join(w.steps, "\n\t"))
		}
	})
	w.mac.change(faults{})
	w.openTab()
	for range 20 + w.random.IntN(40) {
		w.step(w.act())
		if t.Failed() {
			return
		}
	}
	if w.random.IntN(4) == 0 {
		w.stopWithin(5 * time.Second) // whatever is going on
		w.check()
		return
	}
	w.heal()
}

func (w *world) stopWithin(limit time.Duration) {
	w.steps = append(w.steps, fmt.Sprintf("%v the manager stops", time.Since(w.began)))
	before := time.Now()
	w.stop()
	if took := w.endedAt.Sub(before); took > limit {
		w.t.Errorf("stopping took %v, want at most %v", took, limit)
	}
	if w.flipper.PortOpen() {
		w.t.Error("the port is still open")
	}
	for _, tab := range w.tabs {
		seen := tab.look()
		if seen.state.Phase == device.Ready || seen.state.Phase == device.Connecting {
			w.t.Errorf("the manager has stopped, but the tab shows\n\t%s", stateText(seen.state))
		}
		w.seen.add(seen)
	}
}

// step notes what has happened, lets some time pass and checks the rules.
func (w *world) step(what string) {
	w.steps = append(w.steps, fmt.Sprintf("%v %s", time.Since(w.began), what))
	w.wait(0)
	w.check()
	limits := []time.Duration{5 * time.Millisecond, 300 * time.Millisecond, 300 * time.Millisecond, 2 * time.Second, 2 * time.Second, 8 * time.Second, 40 * time.Second}
	limit := limits[w.random.IntN(len(limits))]
	// Every step has its own nanosecond, so that nothing happens between two steps
	// of the manager that belong together: the Flipper needs no time for an answer
	// here, and no program can close that gap on a real one.
	end := time.Since(w.began) + time.Duration(w.random.Int64N(int64(limit)))
	end = end.Truncate(time.Millisecond) + time.Millisecond + time.Duration(len(w.steps))
	w.wait(end - time.Since(w.began))
	w.check()
}

// check checks what must hold whenever nothing is going on at the moment.
func (w *world) check() {
	if len(w.tabs) == 0 {
		if time.Since(w.empty) > time.Minute && w.flipper.PortOpen() {
			w.t.Error("the port is still open a minute after the last tab was closed")
		}
		return
	}
	first := w.tabs[0].look()
	underWay, question := 0, false
	for _, tab := range w.tabs {
		seen := tab.look()
		if !reflect.DeepEqual(seen.state, first.state) || !reflect.DeepEqual(seen.picture, first.picture) {
			w.t.Errorf("two tabs show different things:\n\t%s\n\t%s", stateText(first.state), stateText(seen.state))
		}
		underWay += seen.begun - seen.ended
		if seen.question != nil {
			question = true
			if seen.begun == seen.ended || seen.state.Launch != nil || seen.state.Phase != device.Ready {
				w.t.Errorf("question %s waits, but the tab shows\n\t%s", seen.question.ID, stateText(seen.state))
			}
		}
	}
	launch := first.state.Launch
	if underWay > 1 {
		w.t.Errorf("%d launches are under way at once", underWay)
	}
	if underWay == 1 && launch == nil && !question {
		w.t.Error("a launch has ended, but its tab does not know how")
	}
	w.mac.mu.Lock()
	defer w.mac.mu.Unlock()
	if launch != nil && launch.Path != w.mac.wanted {
		w.t.Errorf("the state shows a launch of %q, but people want %q", launch.Path, w.mac.wanted)
	}
	if launch == nil {
		w.mac.agreed = noAgreement // a yes counts only for its own launch
		if !question {
			w.mac.wanted = ""
		}
	}
}

func (w *world) openTab() {
	w.tabs = append(w.tabs, w.open())
	w.wait(0)
}

// act does something at random and says what.
func (w *world) act() string {
	if len(w.tabs) == 0 && w.random.IntN(3) > 0 {
		w.openTab()
		return "a tab opens"
	}
	switch n := w.random.IntN(100); {
	case n < 16:
		return w.breakSomething()
	case n < 34 && len(w.broken) > 0:
		return w.cureOne()
	case n < 44:
		return w.useTheFlipper()
	case n < 46:
		d := time.Duration(w.random.IntN(20)) * time.Second
		w.sleep(d)
		return fmt.Sprintf("the Mac sleeps for %v", d)
	case n < 49 && len(w.tabs) < 4:
		w.openTab()
		return "a tab opens"
	case len(w.tabs) == 0:
		return "nothing"
	}
	return w.useATab()
}

func pick[T any](random *rand.Rand, from ...T) T { return from[random.IntN(len(from))] }

func (w *world) useATab() string {
	i := w.random.IntN(len(w.tabs))
	tab := w.tabs[i]
	for j, asked := range w.tabs { // questions are often answered
		question := asked.look().question
		if question == nil || w.random.IntN(4) == 0 {
			continue
		}
		accept, by := w.random.IntN(4) > 0, j
		if w.random.IntN(4) == 0 {
			by = i // perhaps the wrong tab, which must not count
		}
		w.tabs[by].Answer(question.ID, accept)
		return fmt.Sprintf("tab %d answers question %s of tab %d with %t", by, question.ID, j, accept)
	}
	key := pick(w.random, flipperpb.InputKey_UP, flipperpb.InputKey_DOWN, flipperpb.InputKey_OK, flipperpb.InputKey_BACK)
	switch n := w.random.IntN(20); {
	case n < 9:
		path := pick(w.random, nfcPath, nfcPath, subGHzPath, remoteUSBPath, "/ext/apps/Bluetooth/hid_ble.fap", "/ext/apps/Games/snake_game.fap", "/ext/apps/USB/u2f.fap", "/ext/apps/none.fap")
		tab.Launch(path)
		return fmt.Sprintf("tab %d launches %s", i, path)
	case n < 13:
		tab.Key(key, true)
		return fmt.Sprintf("tab %d presses %v", i, key)
	case n < 16:
		tab.Key(key, false)
		return fmt.Sprintf("tab %d lets go of %v", i, key)
	case n < 17:
		id := strconv.Itoa(w.random.IntN(5))
		tab.Answer(id, true)
		return fmt.Sprintf("tab %d answers question %s, if there is one", i, id)
	case n < 18:
		tab.RefreshApps()
		return fmt.Sprintf("tab %d refreshes the list", i)
	case n < 19:
		tab.Retry()
		return fmt.Sprintf("tab %d tries again", i)
	}
	w.seen.add(tab.look())
	tab.Close()
	w.tabs = slices.Delete(w.tabs, i, i+1)
	w.empty = time.Now()
	return fmt.Sprintf("tab %d closes", i)
}

func (w *world) useTheFlipper() string {
	if w.random.IntN(3) == 0 {
		w.flipper.ExitApp()
		return "somebody closes the app on the Flipper"
	}
	app := pick(w.random, "Sub-GHz", "NFC", "Snake Game", "Infrared", "/ext/apps/Bluetooth/hid_ble.fap", remoteUSBPath, strings.Repeat("long ", 50))
	w.flipper.OpenApp(app)
	return fmt.Sprintf("somebody opens %.40q on the Flipper", app)
}

func (w *world) breakSomething() string {
	f := w.flipper
	mac := func(with faults) func() {
		return func() { w.mac.change(with) }
	}
	failed := errors.New("machost: a check failed")
	install := func(firmware string) func() { // restarts the Flipper
		return func() {
			f.Unplug()
			w.wait(time.Second)
			f.SetFirmware(firmware)
			f.Plug()
		}
	}
	seconds := func(limit int) time.Duration { return time.Duration(w.random.IntN(limit)) * time.Second }
	all := []struct {
		name         string
		happen, cure func()
	}{
		{"the cable is pulled", f.Unplug, f.Plug},
		{"the cable has a bad contact", func() {
			var left atomic.Int64
			left.Store(1 + w.random.Int64N(30))
			w.onRequest(func(*flipperpb.Main) {
				if left.Add(-1) == 0 {
					f.Unplug()
				}
			})
		}, func() { w.onRequest(nil); f.Plug() }},
		{"the list of apps can't be read", func() {
			w.hangAt(func(request *flipperpb.Main) bool { return request.GetStorageListRequest() != nil })
			for _, tab := range w.tabs {
				tab.RefreshApps()
			}
		}, func() { w.onRequest(nil) }},
		{"the Flipper is locked with a PIN", f.LockWithPIN, f.UnlockPIN},
		{"the buttons are locked", func() { f.SetKeypadLock(true) }, func() { f.SetKeypadLock(false) }},
		{"the Flipper hangs", func() { f.SetSilent(true) }, func() { f.SetSilent(false) }},
		{"the Flipper takes no input", func() { f.StopReading(true) }, func() { f.StopReading(false) }},
		{"the Flipper takes one byte at a time", func() { w.mac.drips.Store(true) }, func() { w.mac.drips.Store(false) }},
		{"the Flipper sends in small pieces", func() { w.mac.trickles.Store(true) }, func() { w.mac.trickles.Store(false) }},
		{"qFlipper opens", func() { f.SetQFlipper(true) }, func() { f.SetQFlipper(false) }},
		{"another program wants the port", func() { f.SetHolders(usb.Holder{PID: 101, Name: "screen"}) }, func() { f.SetHolders() }},
		{"the search fails", mac(faults{findError: failed}), mac(faults{})},
		{"the look for programs hangs", mac(faults{holdersHang: true}), mac(faults{})},
		{"the look for qFlipper fails", mac(faults{qFlipperError: failed}), mac(faults{})},
		{"the SD card is pulled", func() { f.SetSDCard(false) }, func() { f.SetSDCard(true) }},
		{"the firmware is too old", install("1.4.3"), install("1.5.1")},
		{"the firmware is unknown", install("custom"), install("1.5.1")},
		{"the console talks nonsense", func() { f.SetFirmware("0.103.0") }, func() { f.SetFirmware("1.5.1") }},
		{"the battery talks nonsense", func() { f.SetBattery(200, "?") }, func() { f.SetBattery(80, "discharging") }},
		{"the card has no apps", func() { f.SetApps(nil) }, func() { f.SetApps(cardApps(nil)) }},
		{"NFC is missing", func() {
			f.SetApps(slices.DeleteFunc(cardApps(nil), func(app fakeflipper.App) bool { return app.Path == nfcPath }))
		}, func() { f.SetApps(cardApps(nil)) }},
		{"apps can't start", func() {
			f.SetApps(cardApps(func(app *fakeflipper.App) { app.StartError = flipperpb.CommandStatus_ERROR_APP_CANT_START }))
		}, func() { f.SetApps(cardApps(nil)) }},
		{"apps are slow", func() {
			f.SetApps(cardApps(func(app *fakeflipper.App) { app.StartTakes, app.CloseTakes = seconds(20), seconds(8) }))
		}, func() { f.SetApps(cardApps(nil)) }},
		// Hours of use can leave too little memory for an app, above all for NFC.
		// With a block 10 KB larger the console can still open some, and they may
		// leave too little for the session: the rest is in smaller blocks, 16 KB in
		// all. A restart frees it all.
		{"memory runs low", func() {
			block := 20<<10 + w.random.IntN(100<<10)
			f.SetLargestBlock(block)
			f.SetFreeHeap(block + 16<<10)
		}, func() { f.SetFreeHeap(136 << 10); f.SetLargestBlock(132 << 10) }},
	}
	fault1 := pick(w.random, all...)
	if slices.ContainsFunc(w.broken, func(f fault) bool { return f.name == fault1.name }) {
		return "nothing"
	}
	fault1.happen()
	w.broken = append(w.broken, fault{fault1.name, fault1.cure})
	return fault1.name
}

func (w *world) cureOne() string {
	i := w.random.IntN(len(w.broken))
	cured := w.broken[i]
	cured.cure()
	w.broken = slices.Delete(w.broken, i, i+1)
	return "no longer: " + cured.name
}

// cardApps returns the apps that come with the firmware, after a change to each.
func cardApps(change func(*fakeflipper.App)) (apps []fakeflipper.App) {
	for _, app := range shippedApps() {
		on := fakeflipper.App{Path: app.Path, Name: app.Name, Manual: app.Name == "Snake Game", TakesUSB: app.TakesUSB}
		on.Memory = 30 << 10 // made up
		if app.Path == nfcPath {
			on.Memory = 106 << 10 // measured with firmware 1.5.1
		}
		if strings.HasPrefix(app.Name, "Remote") {
			on.Name = "Remote"
		}
		if change != nil {
			change(&on)
		}
		apps = append(apps, on)
	}
	return apps
}

// heal lets everything work again. Then the manager must be ready, show what is
// really there, hold no key and stop in time.
func (w *world) heal() {
	for len(w.broken) > 0 {
		w.steps = append(w.steps, w.cureOne())
	}
	if len(w.tabs) == 0 {
		w.openTab()
	}
	tab := w.tabs[0]
	for _, tab := range w.tabs {
		tab.ReleaseKeys()
	}
	w.flipper.ExitApp()
	w.flipper.Plug() // it may have restarted
	w.step("everything is healed")
	w.wait(time.Minute) // what is still going on comes to an end
	w.check()
	if question := tab.look().question; question != nil {
		tab.Answer(question.ID, false)
	}
	if tab.look().state.Phase == device.UpdateNeeded {
		tab.Retry()
	}
	w.flipper.ExitApp() // one that takes the USB connection can have started only now
	w.wait(10 * time.Second)
	tab.Key(flipperpb.InputKey_BACK, true) // leaves the menu, if it is open
	tab.Key(flipperpb.InputKey_BACK, false)
	w.flipper.SetBattery(55, "charging")
	tab.RefreshApps()
	w.wait(31 * time.Second)
	tab.mustShow(device.State{
		Phase:   device.Ready,
		Device:  &device.Info{Name: "Testname", Firmware: "1.5.1"},
		Battery: &device.Battery{Level: 55, State: "charging"},
		Storage: &device.Storage{Total: 16_000_000_000, Free: 12_000_000_000},
		Apps:    shippedApps(),
		Screen:  device.ScreenLive,
	})
	tab.mustSee(recorded(w.t, "desktop.bin"))
	if keys := w.flipper.HeldKeys(); len(keys) > 0 {
		w.t.Errorf("the Flipper takes %v for pressed", keys)
	}

	tab.Launch(nfcPath)
	w.wait(time.Second)
	tab.mustHaveApp(true, "NFC")
	w.check()
	w.stopWithin(0)
	if got := w.flipper.OpenAppName(); got != "NFC" {
		w.t.Errorf("the open app is %q, want NFC", got)
	}
}
