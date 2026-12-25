// Package fakeflipper is a scripted Flipper for tests and the development page.
// It implements usb.Host and usb.Conn in memory and behaves like a Flipper with
// firmware 1.5.1, including the awkward parts.
//
// It has timers but no goroutines, so nothing is left running at the end of a
// testing/synctest bubble. Call New inside the bubble then.
package fakeflipper

import (
	"slices"
	"sync"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

// port is where the Mac finds the made-up Flipper.
var port = usb.Port{Path: "/dev/cu.usbmodemflip_Testname1", Name: "Testname"}

// App is an app on the SD card.
type App struct {
	Path, Name string
	// Manual apps ignore loader close. They have to be closed on the Flipper.
	Manual bool
	// CloseTakes is how long the app stays open after loader close.
	// StartTakes is how long it loads. Until then the Flipper answers no question
	// about apps, and nothing that comes after one. It keeps sending pictures.
	CloseTakes, StartTakes time.Duration
	// StartError, if set, is the status with which starting the app fails.
	StartError flipperpb.CommandStatus
	// TakesUSB makes the port disappear while the app is open. TakesFreeUSB does
	// so only if no session runs when the app opens.
	TakesUSB, TakesFreeUSB bool
	// Memory is the size of the block of free memory that the app needs to load.
	Memory int
	// Lends makes the app lend the SD card to the Mac, as the SD Card Reader does.
	// Started with "lend", it unmounts the card and takes the USB port until the
	// Mac ejects the card. Then it gives the port back first, mounts the card after
	// MountTakes and closes.
	Lends      bool
	MountTakes time.Duration
}

const (
	// freshHeap is all free memory that firmware 1.5.1 has after a restart, while
	// no session runs, and freshBlock is the largest block of it.
	freshHeap  = 136 << 10
	freshBlock = 132 << 10
	// sessionMemory is how much smaller a session with its screen leaves the
	// largest free block than the console does. In all the session takes about
	// 15 KB, but free, which says how much that is, never runs beside it.
	sessionMemory = 10 << 10
)

// KeyEvent is a key event the Mac sent.
type KeyEvent struct {
	Key  flipperpb.InputKey
	Type flipperpb.InputType
	At   time.Time
}

// Flipper is a made-up Flipper. Its methods can be called from any goroutine.
type Flipper struct {
	mu      sync.Mutex    // held only briefly, never while waiting
	changed chan struct{} // closed and replaced whenever something changes

	firmware       string
	clock          clock
	charge         int // percent
	chargeState    string
	noCard         bool
	unmounted      bool      // the SD Card Reader has the card
	offered        time.Time // when the SD Card Reader last offered it to the Mac
	cardName       string    // the lent card's name in Finder
	cardHidden     bool      // the Mac doesn't show the lent card
	cardUnreadable bool      // the Mac can't read it
	cardInUse      bool      // a program on the Mac uses a file on it
	opened         []string  // the folders that Finder was asked to show
	refuseLend     bool      // the SD Card Reader can't take the card
	apps           []App
	files          []file // on the SD card, beside the apps
	held           string // the path of the file that an app has open
	freeHeap       int    // all free memory while no session runs and no app is open
	largestBlock   int    // the largest block of it
	qFlipper       bool
	holders        []usb.Holder

	unplugged bool
	callsLeft int // until the cable is pulled. Below 1 it stays in
	pinLocked bool
	portStays bool  // even while the PIN lock is on
	deaf      bool  // takes no input
	silent    bool  // hangs
	conn      *conn // the open port, nil if none is open
	line      *line // what runs on the port, nil while DTR is low or the PIN lock is on
	old       *line // the line before, while it still does what had arrived
	changes   int   // of DTR that the Flipper has not finished with
	crashed   bool

	app       *openApp // nil if none is open
	loading   bool     // an app is being loaded
	menuOpen  bool
	menuMoved bool      // the second of the two entries that can be selected is selected
	iconMoved bool      // the icon in the menu is in the other of its two positions
	locked    bool      // the buttons are locked
	backs     int       // clicks on Back that count towards unlocking
	lastKey   time.Time // when a locked button was last used

	opens     int
	started   []string
	keyEvents []KeyEvent
}

// New returns a Flipper with firmware 1.5.1 that is plugged in, unlocked and just
// restarted. It has an SD card with the shipped apps, and its battery is at 80
// percent and discharging.
func New() *Flipper {
	return &Flipper{
		changed:      make(chan struct{}),
		firmware:     "1.5.1",
		clock:        clock{from: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), setAt: time.Now()},
		cardName:     "Flipper_SD",
		charge:       80,
		chargeState:  "discharging",
		apps:         shippedApps,
		freeHeap:     freshHeap,
		largestBlock: freshBlock,
	}
}

// wait runs step under the lock, and again after every change, until step
// returns true. A step that returns false must not have changed anything.
func (f *Flipper) wait(step func() bool) {
	for {
		f.mu.Lock()
		done := step()
		if done {
			f.run()
			close(f.changed)
			f.changed = make(chan struct{})
		}
		changed := f.changed
		f.mu.Unlock()
		if done {
			return
		}
		<-changed
	}
}

// update makes a change under the lock and wakes everyone who waits for one.
func (f *Flipper) update(change func()) {
	f.wait(func() bool {
		change()
		return true
	})
}

// after makes a change when some time has passed.
func (f *Flipper) after(d time.Duration, change func()) {
	time.AfterFunc(d, func() { f.update(change) })
}

// run lets the Flipper react to a change until there is nothing more that it can
// do at this moment. If it has disappeared, the open port dies first.
func (f *Flipper) run() {
	if f.conn != nil && f.gone() {
		f.hangUp()
		f.conn.err = usb.ErrGone
	}
	for !f.silent && f.running() != nil && f.running().step() {
	}
	if !f.silent && f.old == nil {
		f.changes = 0
	}
}

// running returns the line whose turn it is, or nil if there is none.
func (f *Flipper) running() *line {
	if f.old != nil {
		return f.old
	}
	return f.line
}

// inSession reports whether a session runs. One that has lost its connection
// counts until it has done everything.
func (f *Flipper) inSession() bool {
	l := f.running()
	return l != nil && l.session != nil
}

// gone reports whether the Mac sees no Flipper.
func (f *Flipper) gone() bool {
	return f.unplugged || f.pinLocked && !f.portStays || f.app != nil && (f.app.ready && f.app.TakesUSB || f.app.lending)
}

// Plug connects the Flipper again after Unplug. An SD Card Reader that lends the
// card offers it to the Mac again.
func (f *Flipper) Plug() {
	f.update(func() {
		if f.unplugged {
			f.offered = time.Now()
		}
		f.unplugged = false
	})
}

// Unplug makes the port disappear. The open app stays open.
func (f *Flipper) Unplug() { f.update(func() { f.unplugged = true }) }

// UnplugAfter pulls the cable at the call on the port that follows this many
// others. Open, Read, Write and SetDTR count, so a test can try every moment.
func (f *Flipper) UnplugAfter(calls int) {
	f.update(func() { f.callsLeft = calls + 1 })
}

// call counts a call on the port.
func (f *Flipper) call() {
	f.mu.Lock()
	f.callsLeft--
	now := f.callsLeft == 0
	f.mu.Unlock()
	if now {
		f.Unplug()
	}
}

// LockWithPIN makes the port disappear until UnlockPIN. But if a session runs,
// the port stays, now and at every later lock, and nothing answers on it.
func (f *Flipper) LockWithPIN() {
	f.update(func() {
		f.portStays = f.portStays || f.inSession()
		f.hangUp()
		f.pinLocked = true
	})
}

// UnlockPIN brings the port back after LockWithPIN. If the port has stayed open,
// a console starts there, because the Flipper takes DTR for raised as before.
func (f *Flipper) UnlockPIN() {
	f.update(func() {
		if !f.pinLocked {
			return
		}
		f.pinLocked = false
		if f.conn != nil && f.conn.err == nil {
			f.answerPort()
		}
	})
}

// SetKeypadLock locks or unlocks the buttons. The port stays. Three quick
// clicks on Back unlock them too.
func (f *Flipper) SetKeypadLock(locked bool) {
	f.update(func() { f.locked, f.backs = locked, 0 })
}

// SetFirmware changes the version the Flipper reports. Before 0.104.0, loader
// knows neither info nor close.
func (f *Flipper) SetFirmware(version string) { f.update(func() { f.firmware = version }) }

// SetSilent makes the Flipper hang: it neither answers nor sends anything, but
// the port stays. With false it goes on where it was. Whoever connects again and
// again meanwhile crashes it, see Crashed.
func (f *Flipper) SetSilent(silent bool) { f.update(func() { f.silent = silent }) }

// StopReading makes the Flipper take no input, so that writes to it block.
func (f *Flipper) StopReading(stop bool) { f.update(func() { f.deaf = stop }) }

// SetHolders sets which other programs use the port. Open fails while there
// are any.
func (f *Flipper) SetHolders(holders ...usb.Holder) {
	f.update(func() { f.holders = slices.Clone(holders) })
}

// SetQFlipper sets whether qFlipper runs. Open still works then, so a test can
// notice a program that forgets to check.
func (f *Flipper) SetQFlipper(running bool) { f.update(func() { f.qFlipper = running }) }

// SetFreeHeap sets how much memory is free in all while no session runs and no
// app is open.
func (f *Flipper) SetFreeHeap(bytes int) { f.update(func() { f.freeHeap = bytes }) }

// SetLargestBlock sets the largest block of free memory that an app can get while
// no session runs. After hours of use it is smaller than after a restart.
func (f *Flipper) SetLargestBlock(bytes int) { f.update(func() { f.largestBlock = bytes }) }

// SetSDCard puts the SD card in or takes it out.
func (f *Flipper) SetSDCard(in bool) { f.update(func() { f.noCard = !in }) }

// SetApps puts these apps on the SD card in place of the ones there. Without
// any the card has no apps folder.
func (f *Flipper) SetApps(apps []App) {
	f.update(func() { f.apps = slices.Clone(apps) })
}

// SetReader puts this project's SD Card Reader on the SD card, or takes it away.
func (f *Flipper) SetReader(on bool) { f.setApp(sdCardReader, on) }

// SetWatchApp puts this project's Set My Watch on the SD card, or takes it away.
func (f *Flipper) SetWatchApp(on bool) { f.setApp(setMyWatch, on) }

func (f *Flipper) setApp(app App, on bool) {
	f.update(func() {
		f.apps = slices.DeleteFunc(slices.Clone(f.apps), func(other App) bool { return other.Path == app.Path })
		if on {
			f.apps = append(f.apps, app)
		}
	})
}

// SetLoadTime makes every app on the SD card take this long to load.
func (f *Flipper) SetLoadTime(takes time.Duration) {
	f.update(func() {
		f.apps = slices.Clone(f.apps) // New gives all Flippers the same ones
		for i := range f.apps {
			f.apps[i].StartTakes = takes
		}
	})
}

// SetBattery sets the charge in percent and the state, which is "charging",
// "charged" or "discharging" on a real Flipper.
func (f *Flipper) SetBattery(level int, state string) {
	f.update(func() { f.charge, f.chargeState = level, state })
}

// OpenApp opens an app as if someone did it on the Flipper, in place of the one
// that is open. It takes a name or, because names are not unique, a path. A name
// that no app on the SD card has stands for a part of the firmware.
func (f *Flipper) OpenApp(name string) {
	f.update(func() {
		app := App{Name: name}
		if i := slices.IndexFunc(f.apps, func(a App) bool { return a.Name == name || a.Path == name }); i >= 0 {
			app = f.apps[i]
		}
		f.app = newOpenApp(app)
		f.setUp(f.app)
	})
}

// LoadApp starts an app from the SD card by its path, as the Flipper's own menu
// does: it loads first, and it does not start while another app is open.
func (f *Flipper) LoadApp(path string) { f.update(func() { f.load(path, "") }) }

// RefuseLend makes the SD Card Reader refuse to lend the card, as the real one
// does when the Flipper won't let go of it. It stays open and keeps the port.
func (f *Flipper) RefuseLend(refuse bool) { f.update(func() { f.refuseLend = refuse }) }

// Eject ejects the lent SD card, as Finder does. The SD Card Reader gives the USB
// port back at once, mounts the card again after its MountTakes and closes.
func (f *Flipper) Eject() { f.update(f.eject) }

func (f *Flipper) eject() {
	app := f.app
	if app == nil || !app.lending {
		return
	}
	app.lending = false
	f.after(app.MountTakes, func() {
		f.unmounted, f.app = false, nil
	})
}

// Click presses a button on the Flipper itself, as a person does, so the Mac
// doesn't send it. What is in front does what a short press means there.
func (f *Flipper) Click(key flipperpb.InputKey) {
	f.update(func() { f.react(key, flipperpb.InputType_SHORT) })
}

// ExitApp closes the open app as if someone did it on the Flipper.
func (f *Flipper) ExitApp() { f.update(func() { f.app = nil }) }

// KeyEvents returns the key events the Mac sent, including those that did
// nothing. Releases the Flipper makes up itself are not among them.
func (f *Flipper) KeyEvents() []KeyEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.keyEvents)
}

// HeldKeys returns the keys the Flipper takes for pressed. Like the real one it
// lets go of them when a session ends.
func (f *Flipper) HeldKeys() (keys []flipperpb.InputKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.inSession() {
		return nil
	}
	for key, held := range f.running().session.held {
		if held {
			keys = append(keys, flipperpb.InputKey(key))
		}
	}
	return keys
}

// OpenAppName returns the name of the open app, or "" if none is open.
func (f *Flipper) OpenAppName() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.app == nil {
		return ""
	}
	return f.app.Name
}

// PortOpen reports whether the Mac has the port open. A port that died counts
// until it is closed.
func (f *Flipper) PortOpen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.conn != nil
}

// Opens returns how often the port was opened.
func (f *Flipper) Opens() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens
}

// Crashed reports whether the Flipper had to restart, because DTR changed too
// often while it was busy or hung.
func (f *Flipper) Crashed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.crashed
}

// Streaming reports whether the Flipper is sending its screen.
func (f *Flipper) Streaming() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.inSession() && f.running().session.streaming
}

// Started returns the paths of all apps the Mac asked to start, in order and
// including those that failed.
func (f *Flipper) Started() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.started)
}
