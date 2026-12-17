package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

// flipper is the Flipper's end of an in-memory port. The test plays the Flipper.
type flipper struct {
	t        *testing.T
	port     net.Conn
	mac      *macEnd
	received []byte        // what the session sent
	frames   []Frame       // what onFrame got
	slow     time.Duration // how long onFrame takes
}

// macEnd is the Mac's end of the port.
type macEnd struct {
	net.Conn
	linger time.Duration // how long Write takes to return after the Flipper got everything
	full   bool          // whether the Flipper has stopped reading
}

func (m *macEnd) SetDTR(bool) error { return nil }

func (m *macEnd) Write(p []byte) (int, error) {
	if m.full {
		return 0, nil
	}
	n, err := m.Conn.Write(p)
	time.Sleep(m.linger)
	if errors.Is(err, io.ErrClosedPipe) {
		err = usb.ErrGone // what the real port reports after unplugging
	}
	return n, err
}

// connect returns a Flipper and a stream that is connected to it.
func connect(t *testing.T) (*flipper, *usb.Stream) {
	mac, port := net.Pipe()
	f := &flipper{t: t, port: port, mac: &macEnd{Conn: mac}}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := port.Read(buf)
			f.received = append(f.received, buf[:n]...)
			if err != nil {
				return
			}
		}
	}()
	stream := usb.NewStream(f.mac)
	t.Cleanup(func() { stream.Close() })
	return f, stream
}

func (f *flipper) show(frame Frame) {
	time.Sleep(f.slow)
	f.frames = append(f.frames, frame)
}

// send plays input from the Flipper, in one piece.
func (f *flipper) send(piece string) {
	f.t.Helper()
	if _, err := f.port.Write([]byte(piece)); err != nil {
		f.t.Fatalf("the session did not read %q: %v", piece, err)
	}
	synctest.Wait()
}

// mustGet checks everything the session has sent since the last call.
func (f *flipper) mustGet(want string) {
	f.t.Helper()
	synctest.Wait()
	if got := string(f.received); got != want {
		f.t.Errorf("the Flipper got %q, want %q", got, want)
	}
	f.received = nil
}

// mustLeaveUnread checks what the next reader of the stream gets.
func (f *flipper) mustLeaveUnread(stream *usb.Stream, want string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(f.t.Context(), time.Second)
	defer cancel()
	got, err := stream.Next(ctx, func(unread []byte) (int, bool, error) { return len(unread), true, nil })
	if string(got) != want || err != nil {
		f.t.Errorf("the next reader of the stream got %q, %v, want %q", got, err, want)
	}
}

// unplug pulls the cable.
func (f *flipper) unplug() {
	f.port.Close()
	synctest.Wait()
}

type result[T any] struct {
	value T
	err   error
}

// background runs a request while the test plays the Flipper.
func background[T any](request func() (T, error)) <-chan result[T] {
	answer := make(chan result[T], 1)
	go func() {
		value, err := request()
		answer <- result[T]{value, err}
	}()
	return answer
}

// mustStillWait fails the test if the request has already returned.
func mustStillWait[T any](t *testing.T, answer <-chan result[T]) {
	t.Helper()
	synctest.Wait()
	select {
	case got := <-answer:
		t.Fatalf("the request returned %v, %v, want it to wait", got.value, got.err)
	default:
	}
}

// mustReturn fails the test if the request is still waiting.
func mustReturn[T any](t *testing.T, answer <-chan result[T]) (T, error) {
	t.Helper()
	synctest.Wait()
	select {
	case got := <-answer:
		return got.value, got.err
	default:
		t.Fatal("the request is still waiting")
		panic("unreachable")
	}
}

// In these literals a message starts with its length. \x08 is the field
// command_id.
const ping = "\x04\x08\x01\x2a\x00"

const pong = "\x04\x08\x01\x32\x00"

// start returns a running session and the Flipper at its other end. The ping
// was request 1, so the next request has command_id 2.
func start(t *testing.T) (*flipper, *Session) {
	t.Helper()
	f, stream := connect(t)
	started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
	f.mustGet(ping)
	f.send(pong)
	s, err := mustReturn(t, started)
	if err != nil {
		t.Fatalf("Start = %v, want a session", err)
	}
	t.Cleanup(s.Stop)
	return f, s
}

func hasEnded(s *Session) bool {
	select {
	case <-s.Done():
		return true
	default:
		return false
	}
}

// mustEnd checks that the session has ended with an error of this package.
func mustEnd(t *testing.T, s *Session) {
	t.Helper()
	synctest.Wait()
	if err := s.Err(); !hasEnded(s) || err == nil || !strings.HasPrefix(err.Error(), "session: ") {
		t.Errorf("Done closed = %v, Err = %v, want true and a session error", hasEnded(s), err)
	}
}

// mustRun checks that the session has not ended.
func mustRun(t *testing.T, s *Session) {
	t.Helper()
	synctest.Wait()
	if hasEnded(s) || s.Err() != nil {
		t.Errorf("Done closed = %v, Err = %v, want false, nil", hasEnded(s), s.Err())
	}
}

// message encodes messages as the Flipper does: each one after its length.
func message(messages ...*flipperpb.Main) string {
	var b bytes.Buffer
	for _, m := range messages {
		if _, err := protodelim.MarshalTo(&b, m); err != nil {
			panic(err)
		}
	}
	return b.String()
}

func screenFrame(orientation flipperpb.ScreenOrientation, data []byte) *flipperpb.Main {
	return &flipperpb.Main{Content: &flipperpb.Main_GuiScreenFrame{
		GuiScreenFrame: &flipperpb.ScreenFrame{Orientation: orientation, Data: data},
	}}
}

// status is a reply that carries nothing but a status.
func status(id uint32, status flipperpb.CommandStatus) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, CommandStatus: status, Content: &flipperpb.Main_Empty{Empty: &flipperpb.Empty{}}}
}

func appLockStatus(id uint32, open bool) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_AppLockStatusResponse{
		AppLockStatusResponse: &flipperpb.LockStatusResponse{Locked: open},
	}}
}

func recorded(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../testdata/flipper-1.5.1/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
