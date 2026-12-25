// Package session speaks the Flipper's binary control protocol. It sends
// requests, gives every reply to the request it belongs to and hands over the
// screen frames.
//
// It needs a stream on which the console has just started this protocol. From
// then on, every message in both directions is a flipperpb.Main after its length.
package session

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

const (
	// maxMessage is the most bytes that one message may have. Real ones have a
	// few KiB at most.
	maxMessage = 64 << 10
	// maxReply is the most bytes that all parts of a reply may have together.
	maxReply = 1 << 20
)

// Frame is one picture of the Flipper's screen.
type Frame struct {
	Orientation flipperpb.ScreenOrientation // as sent, so it may be an unknown value
	Pixels      [1024]byte
}

// Session is a running control session. Its methods may be called from several
// goroutines at once.
type Session struct {
	stream  *usb.Stream
	onFrame func(Frame)
	life    context.Context         // ends with the session, and its cause says why
	end     context.CancelCauseFunc // only the first reason counts
	reader  sync.WaitGroup
	turn    chan struct{} // holds a value while a request is being sent
	lastID  uint32        // the last command_id, guarded by turn

	mu      sync.Mutex         // guards waiting
	waiting map[uint32]onReply // the requests without a complete reply, by command_id
}

// onReply gets the reply to a request, one part at a time, with Session.mu
// locked. An error ends the session.
type onReply func(part *flipperpb.Main) error

// Start starts a session and checks that the Flipper answers. ctx limits only the
// start.
//
// onFrame gets every screen frame. The goroutine that calls it also reads the
// replies, so onFrame must return quickly and must not wait for this session.
//
// The caller must Stop the session before anybody else uses the stream, also when
// the session has ended by itself.
func Start(ctx context.Context, stream *usb.Stream, onFrame func(Frame)) (*Session, error) {
	s := &Session{stream: stream, onFrame: onFrame, turn: make(chan struct{}, 1), waiting: make(map[uint32]onReply)}
	s.life, s.end = context.WithCancelCause(context.Background())
	s.reader.Go(s.read)

	ctx, cancel := context.WithTimeoutCause(ctx, 3*time.Second, ErrNoAnswer)
	defer cancel()
	if _, err := s.exchange(ctx, "ping", &flipperpb.Main{Content: &flipperpb.Main_SystemPingRequest{SystemPingRequest: &flipperpb.PingRequest{}}}); err != nil {
		s.Stop()
		return nil, err
	}
	return s, nil
}

// Done is closed when the session has ended for any reason.
func (s *Session) Done() <-chan struct{} { return s.life.Done() }

// Err says why the session ended. It is nil while the session is running.
func (s *Session) Err() error { return context.Cause(s.life) }

// Stop ends the session and waits until it no longer uses the stream, which stays
// open. Requests that are still waiting return Err(). Calling Stop again does no
// harm.
func (s *Session) Stop() {
	s.end(errors.New("session: stopped"))
	s.reader.Wait()
	s.turn <- struct{}{} // a running write has finished, and no other one starts
	<-s.turn
}

// read deals with everything the Flipper sends until the session ends.
func (s *Session) read() {
	for s.Err() == nil {
		message, err := s.next()
		if err == nil {
			err = s.handle(message)
		}
		if err != nil {
			s.end(err)
		}
	}
}

// next waits for the next message.
func (s *Session) next() (*flipperpb.Main, error) {
	message := new(flipperpb.Main)
	_, err := s.stream.Next(s.life, func(unread []byte) (int, bool, error) {
		size, n := binary.Uvarint(unread)
		if n < 0 || size > maxMessage { // n < 0 means that the number never ends
			return 0, false, errors.New("session: the Flipper announced a message that is too long")
		}
		end := n + int(size)
		if n == 0 || len(unread) < end {
			return 0, false, nil
		}
		if err := proto.Unmarshal(unread[n:end], message); err != nil {
			return 0, false, fmt.Errorf("session: the Flipper sent a damaged message: %w", err)
		}
		return end, true, nil
	})
	return message, err
}

// handle deals with one message. An error ends the session.
func (s *Session) handle(message *flipperpb.Main) error {
	if message.GetCommandId() != 0 {
		return s.deliver(message)
	}
	if message.GetCommandStatus() == flipperpb.CommandStatus_ERROR_DECODE {
		return errors.New("session: the Flipper could not read a request and ended the session")
	}
	screen := message.GetGuiScreenFrame()
	if screen == nil {
		return nil // nobody asked for it
	}
	if size := len(screen.GetData()); size != 1024 {
		return fmt.Errorf("session: the Flipper sent a screen frame of %d bytes", size)
	}
	s.onFrame(Frame{Orientation: screen.GetOrientation(), Pixels: [1024]byte(screen.GetData())})
	return nil
}

// deliver passes a reply to the request it belongs to.
func (s *Session) deliver(reply *flipperpb.Main) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	take := s.waiting[reply.GetCommandId()]
	if take == nil {
		return nil // nobody waits for it any more
	}
	if !reply.GetHasNext() {
		delete(s.waiting, reply.GetCommandId())
	}
	return take(reply)
}

// answerLimit is how long the Flipper may be silent when it should answer.
const answerLimit = 5 * time.Second

// ask is exchange with a limit of 5 seconds.
func (s *Session) ask(ctx context.Context, name string, request *flipperpb.Main) ([]*flipperpb.Main, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, answerLimit, ErrNoAnswer)
	defer cancel()
	return s.exchange(ctx, name, request)
}

// exchange sends a request, waits for the reply and returns its parts.
func (s *Session) exchange(ctx context.Context, name string, request *flipperpb.Main) ([]*flipperpb.Main, error) {
	var reply []*flipperpb.Main
	size := 0
	err := s.receive(ctx, name, request, func(part *flipperpb.Main) error {
		size += proto.Size(part)
		if size > maxReply {
			return errors.New("session: the Flipper sent a reply that is too long")
		}
		reply = append(reply, part)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reply, nil
}

// receive sends a request and waits until take has got all parts of the reply.
// It returns a statusError unless the last one says OK.
func (s *Session) receive(ctx context.Context, name string, request *flipperpb.Main, take onReply) error {
	var last *flipperpb.Main
	complete := make(chan struct{})
	err := s.send(ctx, request, func(part *flipperpb.Main) error {
		if err := take(part); err != nil {
			return err
		}
		if !part.GetHasNext() {
			last = part
			close(complete)
		}
		return nil
	})
	if err != nil && s.stream.Err() == nil {
		return err // nothing was sent
	}
	// After a failed write the session ends too, but only when everything that
	// arrived before has been read. The reply may be part of it.
	select {
	case <-complete:
	case <-s.Done():
	case <-ctx.Done():
	}

	s.mu.Lock()
	delete(s.waiting, request.CommandId) // a late reply is dropped
	s.mu.Unlock()
	select {
	case <-complete: // this counts, whatever happened after it
		return checkStatus(name, last)
	default:
		return cmp.Or(s.Err(), context.Cause(ctx))
	}
}

// send gives a request the next command_id and writes it. take gets the reply.
// If ctx or the session ends before it is this request's turn, nothing is sent.
func (s *Session) send(ctx context.Context, request *flipperpb.Main, take onReply) error {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
	}
	if err := cmp.Or(s.Err(), context.Cause(ctx)); err != nil {
		return err
	}

	s.lastID++
	if s.lastID == 0 {
		s.lastID = 1
	}
	request.CommandId = s.lastID
	var message bytes.Buffer
	if _, err := protodelim.MarshalTo(&message, request); err != nil {
		return fmt.Errorf("session: encode a request: %w", err)
	}
	s.mu.Lock()
	s.waiting[request.CommandId] = take
	s.mu.Unlock()
	return s.stream.Write(message.Bytes())
}

// statusError is an answer other than OK.
type statusError struct {
	request string
	status  flipperpb.CommandStatus
}

func (e statusError) Error() string {
	return fmt.Sprintf("session: %s: the Flipper answered %v", e.request, e.status)
}

// statusOf returns the status in a statusError, and OK for any other error.
func statusOf(err error) flipperpb.CommandStatus {
	answer, _ := errors.AsType[statusError](err)
	return answer.status
}

// checkStatus returns a statusError unless the Flipper answered OK.
func checkStatus(request string, reply *flipperpb.Main) error {
	if status := reply.GetCommandStatus(); status != flipperpb.CommandStatus_OK {
		return statusError{request, status}
	}
	return nil
}
