package device

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// Run looks after the Flipper until ctx is cancelled. Then it lets go of all
// keys, ends the session and closes the port. The Flipper's open app stays open.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		asked, again := s.asked, (<-chan time.Time)(nil)
		switch {
		case s.phase() == UpdateNeeded: // the port stays closed until a tab asks for another try
		case s.tabCount() == 0:
			// The next tab must not see an old problem.
			s.update(func(state *State) { *state = *notReady(Searching, nil) })
		case s.connect(ctx):
			continue
		default:
			again = time.After(2 * time.Second)
			if s.phase() != Lent { // while lent, tabs can open or eject the card
				asked = nil
			}
		}
		select {
		case <-asked:
		case <-again:
		case <-ctx.Done():
		}
	}
}

// connect looks for the Flipper, connects to it and stays until the connection
// is over. It reports whether Run can go on at once, without a pause: after a
// connection that worked for a while or ended because the Mac slept. One that
// broke at once would break again.
func (s *Service) connect(ctx context.Context) (atOnce bool) {
	port, obstacle := s.look(ctx)
	if ctx.Err() != nil {
		return false // checks that were cut short say nothing
	}
	if obstacle != nil {
		s.update(func(state *State) { *state = *obstacle })
		return false
	}
	s.endLend() // the port is back
	s.update(func(state *State) {
		if state.Phase == Lent {
			state.Problem, state.Card = nil, nil
		}
		state.Phase = Connecting
	})
	conn, err := s.host.Open(port)
	if errors.Is(err, usb.ErrBusy) && s.stillClosing != nil {
		err = s.stillClosing // so no other program has the port
	}
	if err != nil {
		s.update(func(state *State) { *state = *s.after(err) })
		return false
	}
	began := time.Now()
	c := &connection{Service: s, stream: usb.NewStream(conn), awake: began, awakeWall: s.wallClock()}
	// Run must end in time, even if the Flipper takes its input one byte at a time.
	defer context.AfterFunc(ctx, func() {
		select {
		case <-time.After(3 * time.Second):
			_ = c.stream.Close() // end gets the same error
		case <-c.stream.Done():
		}
	})()
	ready, reason := c.use(ctx)
	if ctx.Err() != nil {
		reason = nil // the manager stops, which is no problem to show
	}
	c.end(reason)
	return ready && (time.Since(began) >= 2*time.Second || errors.Is(reason, errAsleep))
}

// look finds the Flipper. If its port has to stay closed, look returns what the
// state shows instead.
func (s *Service) look(ctx context.Context) (port usb.Port, obstacle *State) {
	port, holders, err := s.find(ctx)
	// This check comes last, because the port must never be opened while qFlipper
	// is running. Its answer counts first, because the Flipper also disappears
	// while qFlipper updates it.
	running, checkErr := limited(ctx, s.host.QFlipperRunning)
	gone := errors.Is(err, usb.ErrGone)
	if gone { // the Flipper may have lent its card to the Mac
		s.away(ctx)
	}
	switch {
	case running && !(gone && s.lent.found != nil): // qFlipper can't update a Flipper whose card the Mac shows
		return port, notReady(Blocked, msgQFlipper())
	case gone:
		return port, s.after(err)
	case err != nil || checkErr != nil:
		return port, notReady(Blocked, msgCheckFailed(cmp.Or(err, checkErr)))
	case len(holders) > 0:
		return port, notReady(Blocked, msgPortInUse(holders[0].Name))
	}
	return port, nil
}

// find returns the first Flipper and the other programs that have its port open.
// Without a Flipper it returns usb.ErrGone.
func (s *Service) find(ctx context.Context) (usb.Port, []usb.Holder, error) {
	ports, err := s.host.Find(ctx)
	if err != nil {
		return usb.Port{}, nil, err
	}
	if len(ports) == 0 {
		return usb.Port{}, nil, usb.ErrGone
	}
	holders, err := limited(ctx, func(ctx context.Context) ([]usb.Holder, error) {
		return s.host.Holders(ctx, ports[0])
	})
	if err != nil {
		// This is also what happens when the Flipper has just been unplugged.
		if now, findErr := s.host.Find(ctx); findErr == nil && !slices.Contains(now, ports[0]) {
			err = usb.ErrGone
		}
	}
	return ports[0], holders, err
}

// limited gives a check of the Mac 3 seconds, because it runs another program.
func limited[T any](ctx context.Context, check func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return check(ctx)
}

// notReady is all that the state shows without a connection.
func notReady(phase Phase, problem *Message) *State {
	return &State{Phase: phase, Problem: problem, Screen: ScreenOff}
}

// Reasons of its own why the manager ends a connection.
var (
	errTooOld = errors.New("device: the firmware is too old")
	errAsleep = errors.New("device: the Mac was asleep")
)

// after is what the state shows when a connection is over, or could not begin,
// for this reason. Without a reason nothing is wrong.
func (s *Service) after(reason error) *State {
	switch {
	case reason == nil, errors.Is(reason, errAsleep):
		return notReady(Searching, nil)
	case reason == errLent, errors.Is(reason, usb.ErrGone) && (s.usbApp.Lends || s.lent.shown):
		return s.lent.state(time.Now())
	case errors.Is(reason, usb.ErrGone) && s.usbApp.Name != "":
		return notReady(Searching, msgUSBTaken(s.usbApp.Name))
	case s.lent.unsure(time.Now()): // the port has vanished, maybe for a lend that "close that app" would end
		return notReady(Searching, nil)
	case errors.Is(reason, usb.ErrGone):
		return notReady(Searching, msgNotFound())
	case errors.Is(reason, usb.ErrBusy): // by a program that the Mac does not list
		return notReady(Blocked, msgPortInUse(""))
	}
	return notReady(Searching, msgNotAnswering(reason))
}

// How many folders below appsFolder, and how many files in them, count. Nobody
// can look through more.
const (
	maxFolders = 100
	maxFiles   = 2000
)

// connection is an open port and what runs on it.
type connection struct {
	*Service
	stream  *usb.Stream
	about   *Info            // nil until known
	session *session.Session // nil while the console is open

	checkDue, batteryDue, cardDue time.Time // when to read these again
	listed                        bool      // the state has the apps of the SD card
	cutOff                        *launch   // was under way when the connection was lost
	awake, awakeWall              time.Time // the last call of checkAwake, on both clocks

	unused <-chan time.Time // see whenUnused, nil while a tab is open
}

// use gets the Flipper ready and looks after it until the connection is over. It
// returns whether the Flipper was ready, and why the connection is over.
func (c *connection) use(ctx context.Context) (ready bool, reason error) {
	shell, err := c.firstConsole(ctx)
	if err != nil {
		return false, err
	}
	info, err := shell.DeviceInfo(ctx)
	if err != nil {
		return false, err
	}
	c.about = &Info{Name: short(cmp.Or(info.Name, "Flipper")), Firmware: short(info.Firmware)}
	var note *Message
	switch checkFirmware(info.Firmware) {
	case firmwareTooOld:
		return false, errTooOld
	case firmwareUntested:
		note = msgUntestedFirmware(info.Firmware)
	}
	if err := c.goLive(ctx, shell); err != nil {
		return false, err
	}
	c.usbApp = App{}
	c.update(func(state *State) {
		*state = State{Phase: Ready, Note: note, Device: c.about, AppsLoading: true, Screen: ScreenLive}
	})
	return true, c.serve(ctx)
}

// firstConsole opens a console on a port that has just been opened. It waits for
// as long as the Flipper is silent. Closing the port would change DTR again, so
// it stays open, even if the Mac sleeps, qFlipper opens or no tab is left.
func (c *connection) firstConsole(ctx context.Context) (*console.Console, error) {
	for {
		shell, err := c.openConsole(ctx)
		if !errors.Is(err, console.ErrNoPrompt) {
			return shell, err
		}
		c.update(func(state *State) { state.Problem = msgNotAnswering(err) })
	}
}

// openConsole ends what runs on the port and opens a console there.
//
// A Flipper that is busy, for example with an app that takes long to load, does
// not answer. It remembers only a few changes of DTR until it is free again, and
// one more makes it restart. So after a reset without an answer, openConsole first
// waits until the Flipper sends something by itself.
func (c *connection) openConsole(ctx context.Context) (*console.Console, error) {
	if c.unheard {
		if err := c.listen(ctx); err != nil {
			return nil, err
		}
	}
	c.unheard = true
	shell, err := console.Open(ctx, c.stream)
	if err == nil {
		c.unheard = false
	}
	return shell, err
}

// listen waits until the Flipper sends something, but not longer than
// console.Open waits for a prompt.
func (c *connection) listen(ctx context.Context) error {
	limited, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := c.stream.Next(limited, func(unread []byte) (int, bool, error) { return len(unread), true, nil })
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return console.ErrNoPrompt
	}
	if err != nil {
		return err
	}
	// This is the beginning of a greeting. A reset that cuts it off would hold up
	// the next console for 4 seconds.
	select {
	case <-time.After(time.Second):
	case <-ctx.Done():
	}
	return nil
}

// short cuts a text from the Flipper after 100 characters, as the messages do.
func short(text string) string { return fmt.Sprintf("%.100s", text) }

// goLive starts a session that sends the screen and takes keys.
func (c *connection) goLive(ctx context.Context, shell *console.Console) (err error) {
	if err := shell.StartSession(ctx); err != nil {
		return err
	}
	if c.session, err = session.Start(ctx, c.stream, c.show); err != nil {
		return err
	}
	if err := c.session.StartScreen(ctx); err != nil {
		return err
	}
	c.keys.Start(c.session)
	return nil
}

// inConsole pauses the picture, does something in the console and goes live
// again. If the console only gave an answer that makes no sense, the error is a
// strangeAnswer. After any other error the connection is lost.
func (c *connection) inConsole(ctx context.Context, do func(*console.Console) error) error {
	c.update(func(state *State) { state.Screen = ScreenPaused })
	if err := c.leave(); err != nil {
		return err
	}
	shell, err := c.openConsole(ctx)
	if err != nil {
		return err
	}
	answer := do(shell)
	if errors.Is(answer, console.ErrNoPrompt) || errors.Is(answer, errAsleep) {
		return answer
	}
	if err := c.goLive(ctx, shell); err != nil {
		return err
	}
	c.update(func(state *State) { state.Screen = ScreenLive })
	if answer != nil {
		return strangeAnswer{answer}
	}
	return nil
}

// leave lets go of all keys and ends the session. It takes at most a second,
// unless the Flipper takes no input at all.
func (c *connection) leave() error {
	c.keys.Pause()
	// The answer shows that the releases have arrived. What the Flipper has not
	// read yet is lost when the console starts or the port closes.
	ctx, cancel := context.WithTimeoutCause(context.Background(), time.Second, session.ErrNoAnswer)
	defer cancel()
	err := c.session.StopScreen(ctx)
	c.session.Stop()
	c.session = nil
	return err
}

// whenUnused returns a channel that gets a value when no tab has been open for 30
// seconds. Call it again whenever the number of tabs may have changed.
func (c *connection) whenUnused() <-chan time.Time {
	if c.tabCount() > 0 {
		c.unused = nil
	} else if c.unused == nil {
		c.unused = time.After(30 * time.Second)
	}
	return c.unused
}

// serve looks after the Flipper while it is ready. It returns why the connection
// is over, or nil if the manager ends it by itself.
func (c *connection) serve(ctx context.Context) error {
	for {
		unused := c.whenUnused()
		if err := c.checkAwake(); err != nil {
			return err
		}
		asked := c.take()
		if asked.refresh {
			c.listed, c.cardDue = false, time.Time{}
			c.update(func(state *State) { state.AppsLoading = true })
		}
		var err error
		switch now := time.Now(); {
		case asked.launch != nil:
			err = c.launch(ctx, asked)
		case !now.Before(c.checkDue):
			_, _, err = c.check(ctx)
		case !now.Before(c.batteryDue):
			err = c.readBattery(ctx)
		case !now.Before(c.cardDue):
			err = c.readCard(ctx)
		}
		if err != nil {
			return err
		}
		due := slices.MinFunc([]time.Time{c.checkDue, c.batteryDue, c.cardDue}, time.Time.Compare)
		select {
		case <-ctx.Done():
			return nil
		case <-unused:
			return nil
		case <-c.session.Done():
			return c.session.Err()
		case <-c.asked:
		case r := <-c.readings:
			c.read(ctx, r)
		case <-time.After(time.Until(due)):
		}
	}
}

// checkAwake returns errAsleep if the Mac has slept since the last call. Meanwhile
// the clock on the wall went on and the others stood still.
func (c *connection) checkAwake() error {
	now, wall := time.Now(), c.wallClock()
	ahead := wall.Sub(c.awakeWall) - now.Sub(c.awake)
	c.awake, c.awakeWall = now, wall
	if ahead > 5*time.Second {
		return errAsleep
	}
	return nil
}

// check looks whether an app is open and whether the keypad is locked. It also
// shows whether the Flipper still answers.
func (c *connection) check(ctx context.Context) (open, locked bool, err error) {
	// This answer comes at once, so it shows soon if the Flipper has fallen silent.
	// The next one can take long, while an app loads.
	locked, err = c.session.Locked(ctx)
	if err != nil {
		return false, false, err
	}
	open, late, err := c.appOpen(ctx)
	if err != nil {
		return false, false, err
	}
	c.update(func(state *State) {
		state.AppOpen, state.Locked = open, locked
		if !open || late {
			state.AppName = "" // after a late answer, because an app has loaded meanwhile, maybe another one
		}
	})
	if !open {
		c.usbApp = App{}
	}
	c.checkDue = time.Now().Add(2 * time.Second)
	return open, locked, nil
}

// appOpen asks whether an app is open. While an app loads, the Flipper holds this
// answer back, and keys that wait behind it would reach a screen that nobody has
// seen yet. So if the answer is late, the keys are off until it comes.
func (c *connection) appOpen(ctx context.Context) (open, late bool, err error) {
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		open, err = c.session.AppOpen(ctx)
	}()
	select {
	case <-answered:
		return open, false, err
	case <-time.After(300 * time.Millisecond):
	}
	c.pauseKeys()
	<-answered
	if err == nil {
		c.startKeys()
	}
	return open, true, err
}

// pauseKeys lets go of all keys and ignores the tabs' keys until startKeys. The
// tabs show that.
func (c *connection) pauseKeys() {
	c.update(func(state *State) { state.Screen = ScreenPaused })
	c.keys.Pause()
}

func (c *connection) startKeys() {
	c.keys.Start(c.session)
	c.update(func(state *State) { state.Screen = ScreenLive })
}

// The readings below return an error only if the session has ended. Whatever else
// goes wrong with them says nothing about the connection.

func (c *connection) readBattery(ctx context.Context) error {
	battery, err := c.session.Battery(ctx)
	c.update(func(state *State) {
		state.Battery = nil
		if err == nil {
			state.Battery = &Battery{Level: battery.Level, State: battery.State}
		}
	})
	c.batteryDue = time.Now().Add(30 * time.Second)
	return c.session.Err()
}

// readCard reads the space on the SD card. If there was no card before, it also
// reads the apps.
func (c *connection) readCard(ctx context.Context) error {
	space, err := c.session.Storage(ctx)
	c.update(func(state *State) {
		state.Storage = nil
		if err == nil {
			state.Storage = &Storage{Total: space.Total, Free: space.Free}
		}
	})
	c.cardDue = time.Now().Add(60 * time.Second)
	if !c.listed && !errors.Is(err, session.ErrNoCard) {
		err = c.readApps(ctx)
	}
	if errors.Is(err, session.ErrNoCard) {
		c.update(func(state *State) {
			state.Storage, state.Apps, state.AppsProblem, state.AppsLoading = nil, nil, msgNoCard(), false
		})
		c.listed = false
		c.cardDue = time.Now().Add(5 * time.Second)
	}
	return c.session.Err()
}

// readApps shows the apps, or why there are none. It returns an error only if
// there is no card after all.
func (c *connection) readApps(ctx context.Context) error {
	apps, err := c.listApps(ctx)
	var problem *Message
	switch {
	case errors.Is(err, session.ErrNoCard):
		return err
	case errors.Is(err, session.ErrNotFound), err == nil && len(apps) == 0:
		problem = msgNoApps()
	case err != nil:
		problem = msgAppsFailed(err)
	}
	c.update(func(state *State) { state.Apps, state.AppsProblem, state.AppsLoading = apps, problem, false })
	c.listed = true
	return nil
}

// listApps reads the apps from the SD card. It stops at maxFolders and maxFiles,
// so that a strange card can't keep the manager busy.
func (c *connection) listApps(ctx context.Context) ([]App, error) {
	categories, err := c.session.List(ctx, appsFolder)
	if err != nil {
		return nil, err
	}
	// The file system of the card allows no longer names.
	tooLong := func(e session.Entry) bool { return len(e.Name) > 255 }
	categories = slices.DeleteFunc(categories, func(e session.Entry) bool { return !e.Dir || tooLong(e) })
	folders := make(map[string][]session.Entry)
	left := maxFiles
	for _, category := range categories[:min(len(categories), maxFolders)] {
		files, err := c.session.List(ctx, appsFolder+"/"+category.Name)
		if err != nil && !errors.Is(err, session.ErrNotFound) { // it may have gone in the meantime
			return nil, err
		}
		files = slices.DeleteFunc(files, tooLong)
		folders[category.Name] = files[:min(len(files), left)]
		left -= len(folders[category.Name])
	}
	return appList(folders), nil
}

// end ends the connection for this reason.
func (c *connection) end(reason error) {
	if errors.Is(reason, usb.ErrGone) && c.mayLend() {
		c.lent.vanished = time.Now()
	}
	last := c.after(reason)
	if reason == errTooOld {
		last = notReady(UpdateNeeded, msgOldFirmware(c.about.Firmware))
		last.Device = c.about
	}
	c.update(func(state *State) { *state = *last })
	// From here on nobody can launch or answer. What came before must end now, so
	// that it doesn't go on with the next connection.
	c.withdraw()
	for _, l := range []*launch{c.cutOff, c.take().launch} {
		switch {
		case l == nil:
		case l.lend:
			c.fail(l, msgLendInterrupted(l.app.Name, reason))
		case l.watch:
			c.fail(l, msgWatchInterrupted(l.app.Name, reason))
		default:
			c.fail(l, msgLaunchInterrupted(l.app.Name, reason))
		}
	}
	if c.session != nil {
		_ = c.leave() // the port closes in any case
	}
	c.stillClosing = c.stream.Close()
	c.hide() // only now can't another picture come
}
