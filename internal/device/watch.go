package device

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Set My Watch sends the time on the Flipper's clock to a radio-controlled watch,
// as the US time signal does. That signal is in UTC, but the Flipper's clock shows
// local time and knows no zone. So the manager sets that clock and starts the app
// with what it is ahead of UTC.

// watchFile is the file of Set My Watch below appsFolder.
const watchFile = "Tools/set_my_watch.fap"

// Reasons why the manager can't rely on the Flipper's clock.
var (
	errClockSlow   = errors.New("device: the Flipper took longer than 200 ms to say what its clock shows")
	errClockStands = errors.New("device: the Flipper's clock showed the same second for 3 seconds")
)

// setClock sets the Flipper's clock to the Mac's local time, and returns the
// argument with which Set My Watch starts.
func (c *connection) setClock(ctx context.Context) (args string, err error) {
	// The Flipper's clock begins a second when it is set, so that must be when one
	// begins here.
	now := c.wallClock()
	next := now.Truncate(time.Second).Add(time.Second)
	rest(ctx, next.Sub(now))
	if err := c.session.SetClock(ctx, next); err != nil {
		return "", err
	}
	// It shows only whole seconds, so what it is ahead shows when its second changes.
	var first, middle time.Time // its first answer, and the middle of the last question
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); rest(ctx, 4*time.Millisecond) {
		asked := c.wallClock()
		shows, err := c.session.Clock(ctx)
		if err != nil {
			return "", err
		}
		took := c.wallClock().Sub(asked)
		if took > 200*time.Millisecond {
			return "", errClockSlow
		}
		last := middle
		middle = asked.Add(took / 2)
		if first.IsZero() {
			first = shows
		}
		if ahead := shows.Sub(first); ahead > 0 { // it changed between the last two middles
			if ahead != time.Second { // the Mac slept, and nobody knows when it changed
				return "", errClockSlow
			}
			changed := last.Add(middle.Sub(last) / 2)
			return fmt.Sprintf("wwvb1,%d", shows.Sub(changed).Round(time.Millisecond).Milliseconds()), nil
		}
	}
	return "", errClockStands
}

// rest waits for this long, or until ctx ends.
func rest(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}
