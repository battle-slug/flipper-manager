package device

import (
	"context"
	"errors"
	"fmt"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// launch opens an app for a tab, or goes on with that after a yes. It returns an
// error only if the connection is lost.
func (c *connection) launch(ctx context.Context, asked requests) error {
	var err error
	if asked.yes != nil {
		err = c.goOn(ctx, asked.yes)
	} else {
		err = c.begin(ctx, asked.launch)
	}
	if _, strange := errors.AsType[strangeAnswer](err); strange {
		c.fail(asked.launch, msgUnexpected(err))
		return nil
	}
	if err != nil && err != errLent {
		c.cutOff = asked.launch
	}
	return err
}

// strangeAnswer is an answer of the console that the manager doesn't understand.
// The connection is fine.
type strangeAnswer struct{ error }

// begin finds out whether anything stands in the way of the launch.
func (c *connection) begin(ctx context.Context, l *launch) error {
	c.update(func(state *State) { state.Launch = l.progress(StepChecking) })
	open, locked, err := c.check(ctx)
	if err != nil {
		return err
	}
	if locked {
		message := msgLocked(l.app.Name)
		if l.hasButton() {
			message = msgLockedBeforeButton()
		}
		c.fail(l, message)
		return nil
	}
	var name string
	if open {
		err = c.inConsole(ctx, func(shell *console.Console) (err error) {
			name, open, err = c.nameApp(ctx, shell)
			return err
		})
	}
	if err != nil {
		return err
	}
	if !open && l.takesUSB() && !l.usbAgreed {
		c.ask(l, false, "")
		return nil
	}
	return c.startOrAsk(ctx, l, open, name)
}

// startOrAsk starts the app if none is open. Otherwise the manager must not close
// the open one without asking.
func (c *connection) startOrAsk(ctx context.Context, l *launch, open bool, name string) error {
	switch {
	case !open:
		return c.start(ctx, l)
	case c.isTheOpenApp(l.app, name) && l.lend: // it can't start again with "lend"
		c.fail(l, msgReaderOpen(l.app.Name))
	case c.isTheOpenApp(l.app, name) && l.watch: // it takes the time only when it starts
		c.fail(l, msgWatchOpen(l.app.Name))
	case c.isTheOpenApp(l.app, name):
		c.finish(l, Event{Type: EventFocusRemote})
	default:
		c.ask(l, true, name)
	}
	return nil
}

// isTheOpenApp reports whether the app is the one with this name in the console.
// If the name fits more than one app in the list, nobody can tell.
func (c *connection) isTheOpenApp(app App, loaderName string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	fitting := 0
	for _, listed := range c.state.Apps {
		if listed.isOpen(loaderName) {
			fitting++
		}
	}
	return app.isOpen(loaderName) && fitting == 1
}

// goOn goes on with a launch after a yes.
func (c *connection) goOn(ctx context.Context, yes *question) error {
	if !yes.CloseApp {
		// The question may have waited for long. Meanwhile the Flipper may have
		// locked itself, or someone may have opened an app on it.
		yes.usbAgreed = true
		return c.begin(ctx, yes.launch)
	}
	var name string
	var open bool
	err := c.inConsole(ctx, func(shell *console.Console) (err error) {
		var closed bool
		name, open, closed, err = c.closeApp(ctx, shell, func(name string) bool { return name == yes.loaderName })
		if closed {
			yes.closed, yes.closedName = true, yes.OpenName
		}
		return err
	})
	if err != nil {
		return err
	}
	if open && name == yes.loaderName {
		c.fail(yes.launch, msgCannotClose(yes.OpenName))
		return nil
	}
	return c.startOrAsk(ctx, yes.launch, open, name)
}

// closeApp closes the open app if may agrees to its name, and waits until it is
// gone. It returns which app is open then, and whether the one that it closed has
// gone.
func (c *connection) closeApp(ctx context.Context, shell *console.Console, may func(name string) bool) (name string, open, closed bool, err error) {
	name, open, err = c.nameApp(ctx, shell)
	if err != nil || !open || !may(name) {
		return name, open, false, err
	}
	if err := c.checkAwake(); err != nil {
		return "", false, false, err // after hours it could be another one
	}
	result, err := shell.CloseApp(ctx)
	if err != nil || result == console.CloseManual {
		return name, open, false, err
	}
	closing := name
	for end := time.Now().Add(5 * time.Second); ; {
		name, open, err = c.nameApp(ctx, shell)
		closed = err == nil && (!open || name != closing)
		if err != nil || closed || !time.Now().Before(end) {
			return name, open, closed, err
		}
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
		}
	}
}

// nameApp asks which app is open, and shows it.
func (c *connection) nameApp(ctx context.Context, shell *console.Console) (name string, open bool, err error) {
	name, open, err = shell.OpenApp(ctx)
	if err != nil {
		return "", false, err
	}
	c.update(func(state *State) { state.AppOpen, state.AppName = open, short(shownName(name)) })
	return name, open, nil
}

// start starts the app and tells the tab what came of it.
func (c *connection) start(ctx context.Context, l *launch) error {
	if err := c.checkAwake(); err != nil {
		return err // after hours nobody waits for the app any more
	}
	c.update(func(state *State) { state.Launch = l.progress(StepStarting) })
	args := l.args()
	if l.watch {
		var err error
		args, err = c.setClock(ctx)
		if err != nil && (c.session.Err() != nil || ctx.Err() != nil || errors.Is(err, session.ErrNoAnswer)) {
			return err
		}
		if err != nil {
			c.fail(l, msgClockFailed(err))
			return nil
		}
	}
	lost, err := c.load(ctx, l.app, args)
	switch {
	case lost:
		return err
	case err == nil:
		c.update(func(state *State) { state.AppOpen, state.AppName = true, l.app.Name })
		if l.lend {
			return c.handOver(ctx, l)
		}
		c.finish(l, Event{Type: EventFocusRemote})
	case errors.Is(err, session.ErrAppOpen) && !l.again: // somebody was faster
		l.again = true
		return c.begin(ctx, l)
	case errors.Is(err, session.ErrAppOpen), errors.Is(err, console.ErrAppOpen):
		c.fail(l, msgBusy(l.app.Name))
	case errors.Is(err, session.ErrNotFound), errors.Is(err, console.ErrNotFound):
		return c.findMissing(ctx, l)
	case errors.Is(err, console.ErrNoMemory):
		c.fail(l, msgNoMemory(l.app.Name, err))
	case errors.Is(err, console.ErrCantStart):
		c.fail(l, msgStartFailed(l.app.Name, err))
	case l.hasButton() && errors.Is(err, session.ErrAppCantStart):
		c.fail(l, msgOwnAppMismatch(l.app.Name, c.about.Firmware, err))
	default: // the session says no more than that the app can't start
		c.fail(l, msgStartFailedNoReason(l.app.Name, err))
	}
	return nil
}

// load starts an app and waits until it has loaded. Meanwhile the Flipper answers
// nothing and loses input that doesn't fit into its buffer, so nothing else may
// be sent. If the app can't start, load tries once more in the console. lost
// reports whether the connection is over.
func (c *connection) load(ctx context.Context, app App, args string) (lost bool, err error) {
	c.pauseKeys()
	limited, cancel := context.WithTimeoutCause(ctx, 15*time.Second, session.ErrNoAnswer)
	defer cancel()
	err = c.session.StartApp(limited, app.Path, args)
	if app.TakesUSB && (err == nil || errors.Is(err, usb.ErrGone)) {
		c.usbApp = app
		err = nil // the app can be faster than the answer
	}
	if err != nil && (c.session.Err() != nil || limited.Err() != nil) {
		return true, err
	}
	// Only the console says why. An app that takes the USB connection would end
	// the console, the console can't take every path, and there an app would start
	// without its arguments.
	if errors.Is(err, session.ErrAppCantStart) && !app.TakesUSB && args == "" && console.CanType(app.Path) {
		return c.loadInConsole(ctx, app)
	}
	c.startKeys()
	return false, err
}

// loadInConsole tries once more in the console. The session, its screen and the
// command that started it take memory that a large app may need, and only the
// console says why an app doesn't start. Meanwhile the keys stay paused.
func (c *connection) loadInConsole(ctx context.Context, app App) (lost bool, err error) {
	var reason error
	err = c.inConsole(ctx, func(shell *console.Console) (err error) {
		if err := c.checkAwake(); err != nil {
			return err // after hours nobody waits for the app any more
		}
		reason = shell.StartApp(ctx, app.Path)
		switch {
		case reason == nil:
			reason, err = c.checkMemory(ctx, shell, app)
			return err
		case loaderSaid(reason):
			return nil
		}
		return reason
	})
	if _, strange := errors.AsType[strangeAnswer](err); strange {
		return false, err // the console didn't say why either
	}
	if err != nil {
		return true, err
	}
	return false, reason
}

// When the session comes back after the console has opened an app, it needs memory
// that the app may have used up. Firmware 1.5.1 restarts the Flipper when it
// can't get it.
const (
	// minFree is about 15 KB for the session and its screen, plus about 9 KB for
	// the app while it works.
	minFree = 24 << 10
	// minBlock is for the stacks of the session's two threads. start_rpc_session
	// runs in a thread with a 4,096-byte stack, as free does, whose block is free
	// again when the session starts. The largest block that free reports must then
	// still hold the session's own thread: 3,072 bytes of stack, 3,080 with the
	// heap's block header.
	minBlock = 4 << 10
)

// checkMemory asks how much memory the app that the console has just opened has
// left free. If that is too little for the session, it closes the app again, and
// reason says why.
func (c *connection) checkMemory(ctx context.Context, shell *console.Console, app App) (reason, err error) {
	// loader open answers as soon as the app runs, and the app goes on taking
	// memory for its start in its own thread for a moment.
	select {
	case <-time.After(time.Second):
	case <-ctx.Done():
	}
	memory, err := shell.FreeMemory(ctx)
	if errors.Is(err, console.ErrUnexpected) {
		return nil, nil // other firmware: the manager knows no more than before
	}
	if err != nil || memory.Free >= minFree && memory.Largest >= minBlock {
		return nil, err
	}
	// Meanwhile someone may have opened another app on the Flipper. Nobody agreed
	// to close that one.
	name, open, _, err := c.closeApp(ctx, shell, app.isOpen)
	low := lowMemory{memory, open && app.isOpen(name)}
	if errors.Is(err, console.ErrUnexpected) {
		low.stillOpen, err = true, nil // the session will show which app is open
	}
	return low, err
}

// lowMemory is what an app that the console has opened has left free, which is
// too little for the session. Like the loader's own reason, it is a lack of
// memory.
type lowMemory struct {
	console.Memory
	stillOpen bool // the manager couldn't close the app again
}

func (m lowMemory) Error() string {
	text := fmt.Sprintf("With the app open, the Flipper had %d bytes free, and its largest free block was %d bytes. "+
		"The live screen needs at least %d bytes free and a block of %d bytes.", m.Free, m.Largest, minFree, minBlock)
	if m.stillOpen {
		text += " The manager couldn't close the app again, so it may still be open."
	}
	return text
}

func (lowMemory) Unwrap() error { return console.ErrNoMemory }

// loaderSaid reports whether the loader said why an app didn't start.
func loaderSaid(err error) bool {
	for _, reason := range []error{console.ErrNoMemory, console.ErrCantStart, console.ErrAppOpen, console.ErrNotFound} {
		if errors.Is(err, reason) {
			return true
		}
	}
	return false
}

// findMissing finds out whether the app or the whole SD card is gone.
func (c *connection) findMissing(ctx context.Context, l *launch) error {
	c.listed = false
	if err := c.readCard(ctx); err != nil {
		return err
	}
	switch {
	case c.listed && l.hasButton():
		c.fail(l, msgOwnAppMissing(l.app.Name))
	case c.listed:
		c.fail(l, msgAppMissing(l.app.Name))
	default:
		c.fail(l, msgNoCard())
	}
	return nil
}

// fail ends a launch with a message for its tab. If an app was closed for the
// launch, the message says so, because work may have been lost there.
func (c *connection) fail(l *launch, message *Message) {
	if l.closed {
		message = closedFor(message, l.closedName)
	}
	c.finish(l, Event{Type: EventMessage, Message: message})
}

// finish ends a launch and tells its tab how.
func (c *connection) finish(l *launch, event Event) {
	c.update(func(state *State) { state.Launch = nil })
	c.send(l.tab, event)
}
