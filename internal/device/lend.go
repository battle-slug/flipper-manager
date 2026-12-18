package device

import (
	"context"
	"errors"
	"slices"
	"time"

	"flippermanager/internal/usb"
)

// The SD Card Reader lends the Flipper's SD card to the Mac. Started with "lend",
// it unmounts the card on the Flipper and takes the USB connection, so the port
// goes away. After the eject it gives the port back first, then mounts the card
// again. Meanwhile the state's phase is Lent: see after. Opened on the Flipper
// itself, it lends the card after OK there, which the manager learns only from the
// Mac: see lentCard.vanished.

// errLent ends a connection when the SD Card Reader has taken the USB connection
// to lend the card to the Mac, as it should.
var errLent = errors.New("device: the Flipper has lent its SD card to the Mac")

// handOver waits until the SD Card Reader has taken the USB connection for the
// card, which ends this connection. If the port is still there after 10 seconds,
// the reader didn't lend the card. If it is still open, its screen says why.
func (c *connection) handOver(ctx context.Context, l *launch) error {
	select {
	case <-c.session.Done():
		if err := c.session.Err(); !errors.Is(err, usb.ErrGone) {
			return err
		}
		return errLent
	case <-time.After(10 * time.Second):
	case <-ctx.Done():
		return ctx.Err()
	}
	open, _, err := c.check(ctx)
	if err != nil {
		return err
	}
	c.fail(l, msgNotLent(open))
	return nil
}

// endLend forgets the lend, once it is over.
func (s *Service) endLend() {
	s.lent = lentCard{}
	if s.usbApp.Lends {
		s.usbApp = App{}
	}
}

// away looks for the lent card while the Mac sees no Flipper, and does what tabs
// have asked for it.
func (s *Service) away(ctx context.Context) {
	if s.scan(ctx); s.lent.over(time.Now()) {
		s.endLend()
	}
	switch asked := s.take(); {
	case asked.eject != nil:
		s.eject(ctx, asked.eject)
	case asked.open != nil:
		s.open(ctx, asked.open)
	}
}

// scan looks for the lent card on the Mac.
func (s *Service) scan(ctx context.Context) {
	card, err := limited(ctx, s.host.LentCard)
	s.lent.seen(card, err, time.Now())
}

// open shows the lent card's files in Finder for a tab, which hears if that failed.
func (s *Service) open(ctx context.Context, t *Tab) {
	card := s.lent.usable()
	if card == nil {
		return
	}
	_, err := limited(ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, s.host.OpenCard(ctx, *card) })
	if err != nil && ctx.Err() == nil { // a manager that stops says nothing
		s.send(t, Event{Type: EventMessage, Message: msgOpenFailed(err)})
	}
}

// eject ejects the lent card for a tab. Then the Flipper takes it back. If the Mac
// refuses, the tab hears why, unless the card has left meanwhile.
func (s *Service) eject(ctx context.Context, t *Tab) {
	card := s.lent.usable()
	if card == nil {
		return
	}
	ejecting, cancel := context.WithTimeout(ctx, ejectTakes)
	err := s.host.EjectCard(ejecting, *card)
	cancel()
	if err == nil {
		s.lent.seen(nil, nil, time.Now())
		s.lent.ejected = true
		return
	}
	if s.scan(ctx); s.lent.usable() != nil {
		s.send(t, Event{Type: EventMessage, Message: msgEjectRefused(err)})
	}
}

// ejectTakes is how long an eject may take. The Mac first writes what it still
// holds for the card, which can take a while on a slow card.
const ejectTakes = 2 * time.Minute

// returnTakes is how long the Flipper may take to come back after its card has
// left the Mac. Longer, and the card left without an eject, such as with the cable.
const returnTakes = 5 * time.Second

// showTakes is how long the Mac may take to show the lent card. Longer, and it
// asks something first, or can't read the card.
const showTakes = 20 * time.Second

// lentCard is what Run knows of the SD card while the Flipper lends it to the Mac.
type lentCard struct {
	since   time.Time // when the lend began; zero while none is known
	found   *usb.Card // as the last scan that worked found it; nil if it didn't
	sure    bool      // the last scan worked, so found is what the Mac shows now
	arrived time.Time // when a scan found it after one that didn't, or after none
	shown   bool      // a scan has found it during this lend
	left    time.Time // when a scan first missed it after that; zero while it is there
	ejected bool      // the manager ejected it, so the Flipper takes it back
	// vanished is when the port went away while an app was open that may be one
	// that lends the card, opened on the Flipper itself; zero if it didn't.
	vanished time.Time
}

// mayLend reports whether the open app may lend the card: an app that lends is
// listed, and the open one is unknown or has its name.
func (s *Service) mayLend() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.AppOpen && slices.ContainsFunc(s.state.Apps, func(app App) bool {
		return app.Lends && (s.state.AppName == "" || app.isOpen(s.state.AppName))
	})
}

// unsure reports whether the port may have gone for a lend that nobody asked the
// manager for. Only the Mac can tell, by showing the card. Without a vanished port
// the time since is far longer than showTakes.
func (l *lentCard) unsure(now time.Time) bool {
	return now.Sub(l.vanished) < showTakes
}

// seen notes what a scan found. A scan that didn't work says nothing, except that
// nobody knows what the Mac shows now.
func (l *lentCard) seen(card *usb.Card, err error, now time.Time) {
	if l.sure = err == nil; !l.sure {
		return
	}
	switch {
	case card != nil:
		if l.found == nil {
			l.arrived = now
		}
		l.shown, l.left, l.ejected = true, time.Time{}, false
	case l.shown && l.left.IsZero():
		l.left = now
	}
	l.found = card
}

// state is what tabs show while the card is lent. The lend begins with the first
// call.
func (l *lentCard) state(now time.Time) *State {
	if l.since.IsZero() {
		l.since = now
	}
	var state *State
	switch {
	case l.found != nil && l.found.Volume != "":
		state = notReady(Lent, msgInFinder(l.found.Volume))
	case l.found != nil && now.Sub(l.arrived) >= showTakes: // the Mac didn't mount it
		state = notReady(Lent, msgNotMounted())
	case l.found != nil:
		state = notReady(Lent, msgLending())
	case l.shown && now.Sub(l.left) < returnTakes:
		return notReady(Lent, msgReturning())
	case l.shown:
		return notReady(Lent, msgLeftFinder())
	case now.Sub(l.since) >= showTakes:
		return notReady(Lent, msgNotShown())
	default:
		return notReady(Lent, msgLending())
	}
	if l.sure {
		state.Card = &Card{Open: l.found.MountPoint != ""}
	}
	return state
}

// over reports whether the lend is over without the Flipper coming back: the
// manager ejected the card a while ago, and the cable was pulled right after.
func (l *lentCard) over(now time.Time) bool {
	return l.ejected && now.Sub(l.left) >= returnTakes
}

// usable returns the card that Open and Eject may use: what the last scan found,
// if that scan worked.
func (l *lentCard) usable() *usb.Card {
	if !l.sure {
		return nil
	}
	return l.found
}
