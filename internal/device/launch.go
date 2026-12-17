package device

import (
	"context"
	"errors"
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
	if err != nil {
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
		c.fail(l, msgLocked(l.app.Name))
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
	if !open && l.app.TakesUSB && !l.usbAgreed {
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
		name, open, err = c.closeApp(ctx, shell, yes)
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

// closeApp closes the app that the question named, if it is still the open one,
// and waits until it is gone. It returns which app is open then.
func (c *connection) closeApp(ctx context.Context, shell *console.Console, yes *question) (name string, open bool, err error) {
	name, open, err = c.nameApp(ctx, shell)
	if err != nil || !open || name != yes.loaderName {
		return name, open, err
	}
	if err := c.checkAwake(); err != nil {
		return "", false, err // after hours it could be another one
	}
	result, err := shell.CloseApp(ctx)
	if err != nil || result == console.CloseManual {
		return name, open, err
	}
	for end := time.Now().Add(5 * time.Second); ; {
		name, open, err = c.nameApp(ctx, shell)
		if err == nil && (!open || name != yes.loaderName) {
			yes.closed, yes.closedName = true, yes.OpenName
		}
		if err != nil || yes.closed || !time.Now().Before(end) {
			return name, open, err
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
	lost, err := c.load(ctx, l.app)
	switch {
	case lost:
		return err
	case err == nil:
		c.update(func(state *State) { state.AppOpen, state.AppName = true, l.app.Name })
		c.finish(l, Event{Type: EventFocusRemote})
	case errors.Is(err, session.ErrAppOpen) && !l.again: // somebody was faster
		l.again = true
		return c.begin(ctx, l)
	case errors.Is(err, session.ErrAppOpen):
		c.fail(l, msgBusy(l.app.Name))
	case errors.Is(err, session.ErrNotFound):
		return c.findMissing(ctx, l)
	default:
		c.fail(l, msgStartFailed(l.app.Name, err))
	}
	return nil
}

// load starts an app and waits until it has loaded. Meanwhile the Flipper answers
// nothing and loses input that doesn't fit into its buffer, so nothing else may
// be sent. lost reports whether the connection is over.
func (c *connection) load(ctx context.Context, app App) (lost bool, err error) {
	c.pauseKeys()
	ctx, cancel := context.WithTimeoutCause(ctx, 15*time.Second, session.ErrNoAnswer)
	defer cancel()
	err = c.session.StartApp(ctx, app.Path)
	if app.TakesUSB && (err == nil || errors.Is(err, usb.ErrGone)) {
		c.usbApp = app.Name
		err = nil // the app can be faster than the answer
	}
	if err != nil && (c.session.Err() != nil || ctx.Err() != nil) {
		return true, err
	}
	c.startKeys()
	return false, err
}

// findMissing finds out whether the app or the whole SD card is gone.
func (c *connection) findMissing(ctx context.Context, l *launch) error {
	c.listed = false
	if err := c.readCard(ctx); err != nil {
		return err
	}
	if c.listed {
		c.fail(l, msgAppMissing(l.app.Name))
	} else {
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
