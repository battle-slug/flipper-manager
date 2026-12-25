package device

import (
	"context"
	"errors"
	"time"

	"flippermanager/internal/session"
)

// ErrNotReady means that nothing on the SD card can be read now. The state says why.
var ErrNotReady = errors.New("device: the Flipper is not ready")

// reading is something that a page wants from the Flipper right away. Run does it
// between two of its own steps, so it can't get in the way of a launch.
type reading struct {
	ctx  context.Context
	do   func(context.Context, *session.Session)
	done chan struct{}
}

// List returns what is in a folder. Like the calls below, it waits until Run has
// time for it, and may be called from any goroutine.
func (s *Service) List(ctx context.Context, dir string) ([]session.Entry, error) {
	return read(ctx, s, func(ctx context.Context, from *session.Session) ([]session.Entry, error) {
		return from.List(ctx, dir)
	})
}

// Size returns how many bytes a file has.
func (s *Service) Size(ctx context.Context, path string) (int, error) {
	return read(ctx, s, func(ctx context.Context, from *session.Session) (int, error) {
		return from.Size(ctx, path)
	})
}

// Read returns what is in a file, if that is not more than most bytes. Nobody on
// the Flipper may have the file open.
func (s *Service) Read(ctx context.Context, path string, most int) ([]byte, error) {
	return read(ctx, s, func(ctx context.Context, from *session.Session) ([]byte, error) {
		return from.Read(ctx, path, most)
	})
}

// Clock returns the date and time that the Flipper's clock shows, as if it were UTC.
func (s *Service) Clock(ctx context.Context) (time.Time, error) {
	return read(ctx, s, func(ctx context.Context, from *session.Session) (time.Time, error) {
		return from.Clock(ctx)
	})
}

// AppOpen reports whether an app was open at the last check.
func (s *Service) AppOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.AppOpen
}

// read lets Run do something with the Flipper and returns what came out.
func read[T any](ctx context.Context, s *Service, do func(context.Context, *session.Session) (T, error)) (result T, err error) {
	r := reading{ctx: ctx, done: make(chan struct{}), do: func(ctx context.Context, from *session.Session) {
		result, err = do(ctx, from)
	}}
	for {
		s.mu.Lock()
		ready, changed := s.state.Phase == Ready, s.changed
		s.mu.Unlock()
		if !ready {
			return result, ErrNotReady
		}
		select {
		case s.readings <- r:
			<-r.done
			return result, err
		case <-changed:
		case <-ctx.Done():
			return result, context.Cause(ctx)
		}
	}
}

// read does what a page wants. It ends with the page's patience, and with ctx.
func (c *connection) read(ctx context.Context, r reading) {
	defer close(r.done)
	both, cancel := context.WithCancelCause(r.ctx)
	defer cancel(nil)
	defer context.AfterFunc(ctx, func() { cancel(context.Cause(ctx)) })()
	r.do(both, c.session)
}
