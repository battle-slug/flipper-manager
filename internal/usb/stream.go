package usb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	// stallTime is how long the port may take nothing before a Write gives up.
	stallTime = 3 * time.Second
	// maxWrite is how many bytes the port gets at once. Progress only shows
	// when a call returns, so one long call would look like a stall.
	maxWrite = 1024
	// maxUnread limits the memory that a faulty device can fill.
	maxUnread = 1 << 20
)

// Stream lets the console and the session take turns on one open port. One
// background goroutine reads all the time, because the Flipper blocks when the
// Mac stops reading. All methods except Next may be called from several
// goroutines at once.
type Stream struct {
	conn       Conn
	background sync.WaitGroup
	done       chan struct{} // closed when the stream has ended
	closeErr   error         // set before the background work has stopped
	turn       chan struct{} // holds a value while a Write is using the port

	mu       sync.Mutex // guards the fields below
	unread   []byte
	discards int           // how often Discard was called
	more     chan struct{} // closed and replaced when input arrives
	err      error         // why the stream ended
}

// NewStream takes over c and starts reading from it. The caller must Close the
// stream.
func NewStream(c Conn) *Stream {
	s := &Stream{
		conn: c,
		done: make(chan struct{}),
		turn: make(chan struct{}, 1),
		more: make(chan struct{}),
	}
	s.background.Go(s.read)
	s.background.Go(func() {
		<-s.done
		if err := s.conn.Close(); err != nil { // this also releases a blocked Read or Write
			s.closeErr = fmt.Errorf("usb: close port: %w", err)
		}
	})
	return s
}

func (s *Stream) read() {
	buf := make([]byte, 4096)
	for {
		n, readErr := s.conn.Read(buf)
		if err := s.keep(buf[:n]); err != nil {
			s.end(err)
			return
		}
		if readErr != nil {
			s.end(portError("read", readErr))
			return
		}
	}
}

// keep adds input to the unread input. It fails when there is no room left or
// the stream has already ended.
func (s *Stream) keep(input []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if len(s.unread)+len(input) > maxUnread {
		return errors.New("usb: more than 1 MiB of input was left unread")
	}
	s.unread = append(s.unread, input...)
	close(s.more)
	s.more = make(chan struct{})
	return nil
}

// end ends the stream. Only the first reason counts.
func (s *Stream) end(reason error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.err = reason
		close(s.done)
	}
}

// portError turns every sign that the port is gone into ErrGone, and wraps any
// other error.
func portError(action string, err error) error {
	if errors.Is(err, ErrGone) || errors.Is(err, io.EOF) {
		return ErrGone
	}
	return fmt.Errorf("usb: %s: %w", action, err)
}

// Next waits for the next complete item in the input and returns a copy of it.
//
// It calls take with the unread input, and again whenever more arrives. take
// returns how many bytes to remove from the front. With ok=true those bytes are
// a complete item. With ok=false they are thrown away (n may be 0). If that
// leaves some input, take sees the rest at once, because it may hold a complete
// item. An error from take ends Next with that error, removes nothing and leaves
// the stream open. take never gets empty input, but it may see the same input
// again when the stream ends. It must not keep or change the input.
//
// Input that arrived before the port went away can still be read. After that,
// Next returns Err(). When ctx is cancelled it returns ctx.Err() and leaves the
// input for the next call. Only one goroutine at a time may call Next.
func (s *Stream) Next(ctx context.Context, take func(unread []byte) (n int, ok bool, err error)) ([]byte, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		unread, discards, more, ended := s.unread, s.discards, s.more, s.err
		s.mu.Unlock()

		if len(unread) > 0 {
			n, ok, err := take(unread)
			if err != nil {
				return nil, err
			}
			if n < 0 || n > len(unread) {
				return nil, errors.New("usb: take removed input that is not there")
			}
			s.mu.Lock()
			if s.discards == discards { // otherwise these bytes are already gone
				s.unread = s.unread[n:]
			}
			s.mu.Unlock()
			if ok {
				return bytes.Clone(unread[:n]), nil
			}
			if n > 0 {
				continue // what is left may hold a complete item
			}
		}
		if ended != nil {
			return nil, ended
		}
		select {
		case <-more:
		case <-s.done:
		case <-ctx.Done():
		}
	}
}

// Done is closed when the stream has ended for any reason. The port may still be
// closing at that moment. Close waits for it.
func (s *Stream) Done() <-chan struct{} { return s.done }

// Err says why the stream ended: ErrGone after unplugging or Close, ErrStalled,
// or another error with its cause. It is nil while the stream is open.
func (s *Stream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Close closes the port and waits until the background work has stopped. Then the
// port can be opened again, unless Close returns an error: this program may still
// hold it. Call Close also when the stream has ended by itself. Calling it again
// does no harm.
func (s *Stream) Close() error {
	s.end(ErrGone)
	s.background.Wait()
	return s.closeErr
}

// Write writes all of p. Callers in several goroutines take turns and never mix
// their bytes. If the port accepts nothing for 3 seconds, Write ends the stream
// and returns ErrStalled. Any other failure ends the stream too, because the
// Flipper may have got only part of a message.
func (s *Stream) Write(p []byte) error {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-s.done:
		return s.Err()
	}

	stalled := time.AfterFunc(stallTime, func() { s.end(ErrStalled) })
	defer stalled.Stop()
	for len(p) > 0 && s.Err() == nil {
		n, err := s.conn.Write(p[:min(len(p), maxWrite)])
		switch {
		case err != nil:
			s.end(portError("write", err))
		case n == 0:
			time.Sleep(10 * time.Millisecond) // the port is full, so give it a moment
		default:
			p = p[n:]
			stalled.Reset(stallTime)
		}
	}
	return s.Err()
}

// SetDTR sets the "terminal ready" signal, see Conn. A failure leaves the stream
// open.
func (s *Stream) SetDTR(ready bool) error {
	if err := s.Err(); err != nil {
		return err
	}
	if err := s.conn.SetDTR(ready); err != nil {
		return portError("set DTR", err)
	}
	return nil
}

// Discard drops all unread input, also while another goroutine is in Next.
func (s *Stream) Discard() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discards++
	s.unread = nil
}
