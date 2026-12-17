package usb_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/usb"
)

// fakePort is an in-memory Conn. The test plays the Flipper at the other end.
type fakePort struct {
	t       *testing.T
	input   chan []byte   // what Read returns, one piece at a time
	rest    []byte        // the part of a piece that did not fit into one Read
	broken  chan struct{} // closed once Read fails
	readErr error         // what Read fails with
	last    []byte        // input that the Read that ends still returns
	closed  chan struct{} // closed by the first Close
	closes  int           // how often Close was called
	linger  time.Duration // how long calls take to return after closing
	reading bool          // whether Read is running
	quiet   bool          // whether Close ends Read without an error
	late    int           // how often Read was called after Close
	free    bool          // whether Close has returned, so the port can be opened again
	stuck   error         // what Close fails with

	accept func(p []byte) (int, error) // what the Flipper does with a Write
	got    []byte                      // what the Flipper accepted
	dtr    []bool                      // every value SetDTR was called with
	dtrErr error                       // what SetDTR fails with
}

func newFakePort(t *testing.T) *fakePort {
	return &fakePort{
		t:      t,
		input:  make(chan []byte),
		broken: make(chan struct{}),
		closed: make(chan struct{}),
		accept: func(p []byte) (int, error) { return len(p), nil },
	}
}

// open returns a new port and a stream on it that is closed after the test.
func open(t *testing.T) (*fakePort, *usb.Stream) {
	port := newFakePort(t)
	s := usb.NewStream(port)
	t.Cleanup(func() { s.Close() })
	return port, s
}

func (f *fakePort) Read(p []byte) (int, error) {
	f.reading = true
	defer func() { f.reading = false }()
	select {
	case <-f.closed:
		f.late++
		return 0, errors.New("fake port: read after Close")
	default:
	}
	if len(f.rest) == 0 {
		select {
		case f.rest = <-f.input:
		case <-f.broken:
			return copy(p, f.last), f.readErr
		case <-f.closed:
			time.Sleep(f.linger)
			if f.quiet {
				return copy(p, f.last), nil
			}
			return 0, errors.New("fake port: closed")
		}
	}
	n := copy(p, f.rest)
	f.rest = f.rest[n:]
	return n, nil
}

func (f *fakePort) Close() error {
	f.closes++
	if f.closes == 1 {
		close(f.closed)
	}
	time.Sleep(f.linger)
	f.free = true
	return f.stuck
}

// failRead makes Read fail from now on, as it does when the cable is pulled.
func (f *fakePort) failRead(err error) {
	f.readErr = err
	close(f.broken)
	synctest.Wait()
}

func (f *fakePort) Write(p []byte) (int, error) {
	n, err := f.accept(p)
	f.got = append(f.got, p[:n]...)
	return n, err
}

// stall is an accept function for a Flipper that stopped reading. Only Close
// ends it.
func (f *fakePort) stall(p []byte) (int, error) {
	<-f.closed
	time.Sleep(f.linger)
	return 0, errors.New("fake port: closed")
}

func (f *fakePort) SetDTR(ready bool) error {
	f.dtr = append(f.dtr, ready)
	return f.dtrErr
}

// send plays input from the Flipper and returns once the stream has dealt with it.
func (f *fakePort) send(piece string) {
	f.t.Helper()
	select {
	case f.input <- []byte(piece):
	case <-time.After(time.Second):
		f.t.Fatalf("the stream did not read %q", piece)
	}
	synctest.Wait()
}

// line is a take function that finds text ending in a newline.
func line(unread []byte) (int, bool, error) {
	end := bytes.IndexByte(unread, '\n') + 1
	return end, end > 0, nil
}

type takeFunc = func(unread []byte) (int, bool, error)

type result struct {
	item string
	err  error
}

// next runs Next in the background, for tests that do something while it waits.
func next(ctx context.Context, s *usb.Stream, take takeFunc) <-chan result {
	answer := make(chan result, 1)
	go func() {
		item, err := s.Next(ctx, take)
		answer <- result{string(item), err}
	}()
	return answer
}

// mustStillWait fails the test if Next has already returned.
func mustStillWait(t *testing.T, answer <-chan result) {
	t.Helper()
	synctest.Wait()
	select {
	case got := <-answer:
		t.Fatalf("Next returned %q, %v, want it to wait", got.item, got.err)
	default:
	}
}

// mustReturn fails the test if Next is still waiting.
func mustReturn(t *testing.T, answer <-chan result) result {
	t.Helper()
	synctest.Wait()
	select {
	case got := <-answer:
		return got
	default:
		t.Fatal("Next is still waiting")
		return result{}
	}
}

func TestNextReturnsTheItemThatTakeFinds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("ping\npo")

		got, err := s.Next(t.Context(), line)
		if string(got) != "ping\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "ping\n")
		}
	})
}

func TestNextLeavesWhatFollowsTheItem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("one\ntwo\n")

		for _, want := range []string{"one\n", "two\n"} {
			got, err := s.Next(t.Context(), line)
			if string(got) != want || err != nil {
				t.Errorf("Next = %q, %v, want %q", got, err, want)
			}
		}
	})
}

func TestNextWaitsForTheRestOfAnItem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("pi")

		answer := next(t.Context(), s, line)
		mustStillWait(t, answer)
		port.send("n")
		mustStillWait(t, answer)
		port.send("g\n")
		if got := mustReturn(t, answer); got != (result{"ping\n", nil}) {
			t.Errorf("Next = %q, %v, want %q", got.item, got.err, "ping\n")
		}
	})
}

func TestChangingAnItemDoesNotTouchTheNextOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("one\ntwo\n")

		item, err := s.Next(t.Context(), line)
		if err != nil {
			t.Fatal(err)
		}
		_ = append(item, "bad\n"...)

		got, err := s.Next(t.Context(), line)
		if string(got) != "two\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "two\n")
		}
	})
}

func TestBytesRemovedWithoutAnItemAreThrownAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("noise")

		answer := next(t.Context(), s, func(unread []byte) (int, bool, error) {
			if end, ok, err := line(unread); ok {
				return end, ok, err
			}
			return len(unread), false, nil
		})
		mustStillWait(t, answer)
		port.send("ping\n")
		if got := mustReturn(t, answer); got != (result{"ping\n", nil}) {
			t.Errorf("Next = %q, %v, want %q", got.item, got.err, "ping\n")
		}
	})
}

func TestNextEndsWhenItsContextIsCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("pi")

		ctx, cancel := context.WithCancel(t.Context())
		answer := next(ctx, s, line)
		mustStillWait(t, answer)
		cancel()
		if got := mustReturn(t, answer); got != (result{"", context.Canceled}) {
			t.Errorf("Next = %q, %v, want context.Canceled", got.item, got.err)
		}
	})
}

func TestCancelledContextLeavesTheInputForTheNextCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("ping\n")

		cancelled, cancel := context.WithCancel(t.Context())
		cancel()
		if got, err := s.Next(cancelled, line); got != nil || err != context.Canceled {
			t.Errorf("Next with a cancelled context = %q, %v, want context.Canceled", got, err)
		}
		if got, err := s.Next(t.Context(), line); string(got) != "ping\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "ping\n")
		}
	})
}

func TestItemIsNotLostWhenTheContextEndsWhileTakeIsLooking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("ping\n")

		ctx, cancel := context.WithCancel(t.Context())
		look := make(chan struct{})
		answer := next(ctx, s, func(unread []byte) (int, bool, error) {
			<-look
			return line(unread)
		})
		mustStillWait(t, answer)
		cancel()
		close(look)
		got := mustReturn(t, answer)
		if got.err == context.Canceled { // then the next call must find the item
			got = mustReturn(t, next(t.Context(), s, line))
		}
		if got != (result{"ping\n", nil}) {
			t.Errorf("Next = %q, %v, want %q from this call or the next one", got.item, got.err, "ping\n")
		}
	})
}

func TestErrorFromTakeEndsNextAndKeepsTheInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("ping\n")

		bad := errors.New("not a message")
		got, err := s.Next(t.Context(), func([]byte) (int, bool, error) { return 1, true, bad })
		if got != nil || err != bad {
			t.Errorf("Next = %q, %v, want %v", got, err, bad)
		}
		if got, err := s.Next(t.Context(), line); string(got) != "ping\n" || err != nil {
			t.Errorf("Next after the error = %q, %v, want %q", got, err, "ping\n")
		}
	})
}

// A parser that trusts a wrong length from the Flipper must not crash the
// program.
func TestImpossibleCountFromTakeIsAnError(t *testing.T) {
	for name, count := range map[string]int{"below zero": -1, "more than there is": 6} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, s := open(t)
				port.send("ping\n")

				got, err := s.Next(t.Context(), func([]byte) (int, bool, error) { return count, true, nil })
				if got != nil || err == nil {
					t.Errorf("Next = %q, %v, want an error", got, err)
				}
				if got, err := s.Next(t.Context(), line); string(got) != "ping\n" || err != nil {
					t.Errorf("Next after the error = %q, %v, want %q", got, err, "ping\n")
				}
			})
		})
	}
}

func TestUnpluggingEndsAWaitingNext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)

		answer := next(t.Context(), s, line)
		mustStillWait(t, answer)
		port.failRead(usb.ErrGone)
		if got := mustReturn(t, answer); got != (result{"", usb.ErrGone}) {
			t.Errorf("Next = %q, %v, want ErrGone", got.item, got.err)
		}
	})
}

func TestInputThatArrivedBeforeTheEndIsStillRead(t *testing.T) {
	// Next wakes up with both the input and the end in front of it. Trying
	// often catches a choice that is made at random.
	for range 20 {
		synctest.Test(t, func(t *testing.T) {
			port, s := open(t)
			port.send("pi")

			look := make(chan struct{})
			answer := next(t.Context(), s, func(unread []byte) (int, bool, error) {
				<-look
				return line(unread)
			})
			mustStillWait(t, answer)
			port.send("ng\npo")
			port.failRead(usb.ErrGone)
			close(look)

			if got := mustReturn(t, answer); got != (result{"ping\n", nil}) {
				t.Fatalf("Next = %q, %v, want %q", got.item, got.err, "ping\n")
			}
			if got, err := s.Next(t.Context(), line); got != nil || err != usb.ErrGone {
				t.Fatalf("Next after the last item = %q, %v, want ErrGone", got, err)
			}
		})
	}
}

// The last input and the end can come at any moment while Next gets ready to wait.
// No test can choose that moment, so this one tries often.
func TestEndRightBehindTheInputDoesNotHideIt(t *testing.T) {
	for range 3000 {
		synctest.Test(t, func(t *testing.T) {
			port, s := open(t)
			answer := next(t.Context(), s, line)
			go func() {
				port.input <- []byte("ping\n")
				port.readErr = usb.ErrGone
				close(port.broken)
			}()
			if got := <-answer; got != (result{"ping\n", nil}) {
				t.Fatalf("Next = %q, %v, want %q", got.item, got.err, "ping\n")
			}
		})
	}
}

func TestTakeAlwaysGetsInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)

		answer := next(t.Context(), s, func(unread []byte) (int, bool, error) {
			if len(unread) == 0 {
				t.Error("take was called without input")
			}
			return len(unread), false, nil
		})
		mustStillWait(t, answer)
		port.send("noise")
		port.failRead(usb.ErrGone)
		if got := mustReturn(t, answer); got != (result{"", usb.ErrGone}) {
			t.Errorf("Next = %q, %v, want ErrGone", got.item, got.err)
		}
	})
}

// afterNoise is a take function that throws away what comes before "<" and then
// finds an item that ends in ">".
func afterNoise(unread []byte) (int, bool, error) {
	if noise := bytes.IndexByte(unread, '<'); noise != 0 {
		if noise < 0 {
			noise = len(unread)
		}
		return noise, false, nil
	}
	end := bytes.IndexByte(unread, '>') + 1
	return end, end > 0, nil
}

func TestItemBehindThrownAwayBytesIsFoundAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("noise<ping>")

		answer := next(t.Context(), s, afterNoise)
		if got := mustReturn(t, answer); got != (result{"<ping>", nil}) {
			t.Errorf("Next = %q, %v, want %q", got.item, got.err, "<ping>")
		}
	})
}

func TestReadErrorIsReportedWithItsCause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)

		cause := errors.New("input/output error")
		port.failRead(cause)
		_, err := s.Next(t.Context(), line)
		if !errors.Is(err, cause) || errors.Is(err, usb.ErrGone) || !strings.HasPrefix(err.Error(), "usb: ") {
			t.Errorf("Next = %v, want a usb error that wraps %q", err, cause)
		}
	})
}

func TestPortThatHasNoMoreInputIsGone(t *testing.T) {
	for name, readErr := range map[string]error{
		"end of file":  io.EOF,
		"wrapped gone": fmt.Errorf("serial: %w", usb.ErrGone),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, s := open(t)
				port.failRead(readErr)
				if _, err := s.Next(t.Context(), line); err != usb.ErrGone {
					t.Errorf("Next = %v, want ErrGone", err)
				}
			})
		})
	}
}

func hasEnded(s *usb.Stream) bool {
	select {
	case <-s.Done():
		return true
	default:
		return false
	}
}

func TestDoneAndErrTellWhenAndWhyTheStreamEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("ping\n")
		if hasEnded(s) || s.Err() != nil {
			t.Errorf("open stream: Done closed = %v, Err = %v, want false, nil", hasEnded(s), s.Err())
		}

		port.failRead(usb.ErrGone)
		if !hasEnded(s) || s.Err() != usb.ErrGone {
			t.Errorf("unplugged stream: Done closed = %v, Err = %v, want true, ErrGone", hasEnded(s), s.Err())
		}
	})
}

func TestCloseEndsTheStreamWhileReadIsBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		answer := next(t.Context(), s, line)
		mustStillWait(t, answer)

		s.Close()
		if port.closes != 1 {
			t.Errorf("the port was closed %d times, want once", port.closes)
		}
		if !hasEnded(s) || s.Err() != usb.ErrGone {
			t.Errorf("after Close: Done closed = %v, Err = %v, want true, ErrGone", hasEnded(s), s.Err())
		}
		if got := mustReturn(t, answer); got != (result{"", usb.ErrGone}) {
			t.Errorf("Next = %q, %v, want ErrGone", got.item, got.err)
		}
	})
}

func TestCloseWaitsUntilReadHasReturned(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.linger = time.Second
		synctest.Wait()

		s.Close()
		if port.reading {
			t.Error("Read was still running when Close returned")
		}
	})
}

func TestUnpluggingClosesThePort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, _ := open(t)
		port.failRead(usb.ErrGone)
		if port.closes != 1 {
			t.Errorf("the port was closed %d times, want once", port.closes)
		}
	})
}

func TestClosingAgainKeepsTheFirstReasonAndLeavesThePortAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		cause := errors.New("input/output error")
		port.failRead(cause)

		s.Close()
		s.Close()
		if !errors.Is(s.Err(), cause) {
			t.Errorf("Err = %v, want the read error", s.Err())
		}
		if port.closes != 1 {
			t.Errorf("the port was closed %d times, want once", port.closes)
		}
	})
}

func TestCloseWaitsUntilThePortIsFree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.linger = time.Second
		port.failRead(usb.ErrGone) // the stream is already closing the port

		s.Close()
		if !port.free {
			t.Error("the port was not free yet when Close returned")
		}
	})
}

func TestCloseTellsWhenThePortCouldNotBeClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.stuck = errors.New("the port is still closing")
		port.failRead(usb.ErrGone) // the stream closes the port before anybody asks
		for call := range 2 {
			if err := s.Close(); !errors.Is(err, port.stuck) {
				t.Errorf("call %d: Close = %v, want the error of the port", call+1, err)
			}
		}
		if s.Err() != usb.ErrGone {
			t.Errorf("Err = %v, want still ErrGone", s.Err())
		}
	})
}

func TestWriteSendsEverythingWhenThePortTakesItInParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = func(p []byte) (int, error) { return min(len(p), 5), nil }

		if err := s.Write([]byte("device_info\r")); err != nil {
			t.Errorf("Write = %v, want nil", err)
		}
		if got := string(port.got); got != "device_info\r" {
			t.Errorf("the Flipper got %q, want %q", got, "device_info\r")
		}
	})
}

// Half a message has reached the Flipper, so whatever came next would be
// misunderstood.
func TestWriteErrorEndsTheStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		cause := errors.New("input/output error")
		port.accept = func(p []byte) (int, error) { return 2, cause }

		err := s.Write([]byte("ping"))
		if !errors.Is(err, cause) || !strings.HasPrefix(err.Error(), "usb: ") {
			t.Errorf("Write = %v, want a usb error that wraps %q", err, cause)
		}
		if got := string(port.got); got != "pi" {
			t.Errorf("the Flipper got %q, want nothing after the failed %q", got, "pi")
		}
		if !hasEnded(s) || !errors.Is(s.Err(), cause) {
			t.Errorf("Done closed = %v, Err = %v, want true and the write error", hasEnded(s), s.Err())
		}
	})
}

func TestWriteAfterTheEndLeavesThePortAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.failRead(usb.ErrGone)

		for _, text := range []string{"ping", ""} {
			if err := s.Write([]byte(text)); err != usb.ErrGone {
				t.Errorf("Write(%q) = %v, want ErrGone", text, err)
			}
		}
		if got := string(port.got); got != "" {
			t.Errorf("%q reached the port after the end", got)
		}
	})
}

// write runs Write in the background, for tests in which it blocks.
func write(s *usb.Stream, text string) <-chan error {
	answer := make(chan error, 1)
	go func() { answer <- s.Write([]byte(text)) }()
	return answer
}

func TestWriteGivesUpWhenThePortTakesNothingForThreeSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = port.stall

		answer := write(s, "ping")
		time.Sleep(3*time.Second - time.Millisecond)
		synctest.Wait()
		if hasEnded(s) {
			t.Fatalf("the stream ended before 3 seconds were over: %v", s.Err())
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if !hasEnded(s) || s.Err() != usb.ErrStalled {
			t.Fatalf("after 3 seconds: Done closed = %v, Err = %v, want true, ErrStalled", hasEnded(s), s.Err())
		}
		if err := <-answer; err != usb.ErrStalled {
			t.Errorf("Write = %v, want ErrStalled", err)
		}
	})
}

func TestSlowPortIsNotAStalledOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = func(p []byte) (int, error) {
			time.Sleep(2 * time.Second)
			return 1, nil
		}

		if err := s.Write([]byte("ping")); err != nil {
			t.Errorf("Write = %v, want nil, because the port took a byte every 2 seconds", err)
		}
		if got := string(port.got); got != "ping" {
			t.Errorf("the Flipper got %q, want %q", got, "ping")
		}
	})
}

// The second writer waits 8 seconds for its turn, and the port works all the time.
func TestWaitingBehindASlowWriterIsNotAStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = func([]byte) (int, error) {
			time.Sleep(2 * time.Second)
			return 1, nil
		}

		for _, answer := range []<-chan error{write(s, "ping"), write(s, "pong")} {
			if err := <-answer; err != nil {
				t.Errorf("Write = %v, want nil, because the port took a byte every 2 seconds", err)
			}
		}
	})
}

func TestPortThatTakesZeroBytesIsStalledToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		calls := 0
		port.accept = func(p []byte) (int, error) {
			if calls++; calls > 1000 {
				return 0, errors.New("fake port: asked over and over without a pause")
			}
			return 0, nil
		}

		start := time.Now()
		if err := s.Write([]byte("ping")); err != usb.ErrStalled {
			t.Errorf("Write = %v, want ErrStalled", err)
		}
		if waited := time.Since(start); waited < 3*time.Second {
			t.Errorf("Write gave up after %v, want 3 seconds", waited)
		}
	})
}

func TestWritersDoNotMixTheirBytes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = func(p []byte) (int, error) {
			time.Sleep(time.Millisecond) // a chance for the other writers to cut in
			return min(len(p), 2), nil
		}

		for _, answer := range []<-chan error{write(s, "aaaa\n"), write(s, "bbbb\n"), write(s, "cccc\n")} {
			if err := <-answer; err != nil {
				t.Errorf("Write = %v, want nil", err)
			}
		}
		lines := strings.SplitAfter(string(port.got), "\n")
		slices.Sort(lines)
		if got := strings.Join(lines, ""); got != "aaaa\nbbbb\ncccc\n" {
			t.Errorf("the Flipper got %q, want whole lines only", port.got)
		}
	})
}

func TestWaitingWriterReturnsAsSoonAsTheStreamEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = port.stall
		port.linger = time.Second // the first writer is stuck a little longer

		first := write(s, "ping")
		synctest.Wait()
		second := write(s, "pong")
		time.Sleep(3 * time.Second)
		synctest.Wait()
		select {
		case err := <-second:
			if err != usb.ErrStalled {
				t.Errorf("second Write = %v, want ErrStalled", err)
			}
		default:
			t.Error("the second Write is still waiting for its turn after the stream has ended")
		}
		if err := <-first; err != usb.ErrStalled {
			t.Errorf("first Write = %v, want ErrStalled", err)
		}
	})
}

func TestLongWriteToASlowPortIsNotAStalledOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = func(p []byte) (int, error) {
			time.Sleep(time.Duration(len(p)) * time.Millisecond) // takes everything, at 1 KB a second
			return len(p), nil
		}

		long := strings.Repeat("0123456789", 800)
		if err := s.Write([]byte(long)); err != nil {
			t.Errorf("Write = %v, want nil, because the port was taking bytes all the time", err)
		}
		if string(port.got) != long {
			t.Errorf("the Flipper got %d bytes, want the same %d bytes", len(port.got), len(long))
		}
	})
}

func TestSetDTRReachesThePort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		for _, ready := range []bool{false, true} {
			if err := s.SetDTR(ready); err != nil {
				t.Errorf("SetDTR(%v) = %v, want nil", ready, err)
			}
		}
		if !slices.Equal(port.dtr, []bool{false, true}) {
			t.Errorf("the port saw DTR %v, want it dropped, then raised", port.dtr)
		}
	})
}

func TestSetDTRErrorIsReportedWithItsCause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.dtrErr = errors.New("input/output error")

		err := s.SetDTR(false)
		if !errors.Is(err, port.dtrErr) || !strings.HasPrefix(err.Error(), "usb: ") {
			t.Errorf("SetDTR = %v, want a usb error that wraps %q", err, port.dtrErr)
		}
	})
}

func TestFailedSetDTRLeavesTheStreamOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.dtrErr = errors.New("input/output error")

		if err := s.SetDTR(true); err == nil {
			t.Error("SetDTR = nil, want an error")
		}
		if hasEnded(s) {
			t.Errorf("the stream ended: %v", s.Err())
		}
	})
}

func TestSetDTRAfterTheEndLeavesThePortAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.failRead(usb.ErrGone)

		if err := s.SetDTR(true); err != usb.ErrGone {
			t.Errorf("SetDTR = %v, want ErrGone", err)
		}
		if len(port.dtr) != 0 {
			t.Errorf("SetDTR reached the port after the end: %v", port.dtr)
		}
	})
}

func TestDiscardDropsOnlyWhatHasAlreadyArrived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("old\nolder\n")
		s.Discard()
		port.send("new\n")

		if got, err := s.Next(t.Context(), line); string(got) != "new\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "new\n")
		}
	})
}

func TestDiscardWhileTakeIsLookingKeepsTheNewInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("old\n")

		look := make(chan struct{})
		answer := next(t.Context(), s, func(unread []byte) (int, bool, error) {
			<-look
			return line(unread)
		})
		mustStillWait(t, answer)
		s.Discard()
		port.send("new\nnewer\n")
		close(look)

		if got := mustReturn(t, answer); got != (result{"old\n", nil}) {
			t.Errorf("Next = %q, %v, want the item it had already found", got.item, got.err)
		}
		if got, err := s.Next(t.Context(), line); string(got) != "new\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "new\n")
		}
	})
}

// The new input is shorter than the old one, so it would fit into the same memory.
func TestDiscardDoesNotChangeWhatTakeIsLookingAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("an old item\n")

		look := make(chan struct{})
		answer := next(t.Context(), s, func(unread []byte) (int, bool, error) {
			<-look
			return line(unread)
		})
		mustStillWait(t, answer)
		s.Discard()
		port.send("new\n")
		close(look)

		if got := mustReturn(t, answer); got != (result{"an old item\n", nil}) {
			t.Errorf("Next = %q, %v, want %q", got.item, got.err, "an old item\n")
		}
	})
}

func TestWaitingNextGetsTheInputAfterADiscard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("pi")

		answer := next(t.Context(), s, line)
		mustStillWait(t, answer)
		s.Discard()
		port.send("pong\n")
		if got := mustReturn(t, answer); got != (result{"pong\n", nil}) {
			t.Errorf("Next = %q, %v, want %q", got.item, got.err, "pong\n")
		}
	})
}

func TestTooMuchUnreadInputEndsTheStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const limit = 1 << 20
		port, s := open(t)
		port.send(strings.Repeat("x", limit-1) + "\n")
		if hasEnded(s) {
			t.Fatalf("the stream ended at exactly 1 MiB of unread input: %v", s.Err())
		}

		port.send("y")
		tooMuch := s.Err()
		if !hasEnded(s) || errors.Is(tooMuch, usb.ErrGone) || errors.Is(tooMuch, usb.ErrStalled) {
			t.Fatalf("beyond 1 MiB: Done closed = %v, Err = %v, want true and an error of its own", hasEnded(s), tooMuch)
		}
		if got, err := s.Next(t.Context(), line); len(got) != limit || err != nil {
			t.Errorf("Next = %d bytes, %v, want the %d bytes that had arrived", len(got), err, limit)
		}
		if got, err := s.Next(t.Context(), line); got != nil || err != tooMuch {
			t.Errorf("Next = %d bytes, %v, want %v", len(got), err, tooMuch)
		}
	})
}

func TestInputThatComesWithTheReadErrorIsStillRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("pi")
		port.last = []byte("ng\n")
		port.failRead(usb.ErrGone)

		if got, err := s.Next(t.Context(), line); string(got) != "ping\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "ping\n")
		}
	})
}

func TestReadIsNotCalledAgainAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.quiet = true
		synctest.Wait()

		s.Close()
		if port.late != 0 {
			t.Errorf("Read was called %d times on the closed port", port.late)
		}
	})
}

func TestInputAfterTheEndIsNotDelivered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.quiet = true
		port.last = []byte("late\n")
		synctest.Wait()

		s.Close()
		if got, err := s.Next(t.Context(), line); got != nil || err != usb.ErrGone {
			t.Errorf("Next = %q, %v, want ErrGone", got, err)
		}
	})
}

func TestIdleStreamStaysOpenAfterAWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := open(t)
		if err := s.Write([]byte("ping")); err != nil {
			t.Fatalf("Write = %v, want nil", err)
		}
		time.Sleep(time.Hour)
		if hasEnded(s) {
			t.Errorf("the stream ended while nothing happened: %v", s.Err())
		}
	})
}

func TestBlockedWriteIsReleasedAtOnce(t *testing.T) {
	for name, end := range map[string]func(*fakePort, *usb.Stream){
		"by unplugging": func(port *fakePort, _ *usb.Stream) { port.failRead(usb.ErrGone) },
		"by Close":      func(_ *fakePort, s *usb.Stream) { s.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, s := open(t)
				port.accept = port.stall
				answer := write(s, "ping")
				synctest.Wait()

				end(port, s)
				synctest.Wait()
				select {
				case err := <-answer:
					if err != usb.ErrGone {
						t.Errorf("Write = %v, want ErrGone", err)
					}
				default:
					t.Error("Write is still blocked")
				}
			})
		})
	}
}

// A key press can be the first to notice that the cable was pulled.
func TestFailedWriteEndsAWaitingNext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.accept = func([]byte) (int, error) { return 0, usb.ErrGone }
		answer := next(t.Context(), s, line)
		mustStillWait(t, answer)

		if err := s.Write([]byte("ping")); err != usb.ErrGone {
			t.Errorf("Write = %v, want ErrGone", err)
		}
		if got := mustReturn(t, answer); got != (result{"", usb.ErrGone}) {
			t.Errorf("Next = %q, %v, want ErrGone", got.item, got.err)
		}
	})
}

func TestReadingGoesOnWhileTakeIsSlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		port.send("one\n")

		slow := make(chan struct{})
		answer := next(t.Context(), s, func(unread []byte) (int, bool, error) {
			<-slow
			return line(unread)
		})
		mustStillWait(t, answer)
		port.send("two\n") // fails if nobody reads
		port.send("three\n")
		close(slow)

		if got := mustReturn(t, answer); got != (result{"one\n", nil}) {
			t.Errorf("Next = %q, %v, want %q", got.item, got.err, "one\n")
		}
		if got, err := s.Next(t.Context(), line); string(got) != "two\n" || err != nil {
			t.Errorf("Next = %q, %v, want %q", got, err, "two\n")
		}
	})
}

func TestLimitCountsOnlyUnreadInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := open(t)
		piece := strings.Repeat("x", 64<<10-1) + "\n"
		for range 48 { // 3 MiB in all
			port.send(piece)
			if got, err := s.Next(t.Context(), line); string(got) != piece || err != nil {
				t.Fatalf("Next = %d bytes, %v, want the %d bytes sent", len(got), err, len(piece))
			}
		}
	})
}

// cycle returns the sizes one by one, over and over.
func cycle(sizes []byte) func() int {
	i := -1
	return func() int {
		if len(sizes) == 0 {
			return 1
		}
		i = (i + 1) % len(sizes)
		return int(sizes[i])
	}
}

// However the input is split, and whatever take does with it, every byte must
// come by exactly once and in order.
func FuzzEveryByteComesByOnceAndInOrder(f *testing.F) {
	f.Add([]byte("one\ntwo\nthree\n"), []byte{5, 2, 0, 3}, []byte{3, 4, 0, 1})
	f.Add([]byte("never taken"), []byte{1}, []byte{0})
	f.Fuzz(func(t *testing.T, input, pieces, takes []byte) {
		synctest.Test(t, func(t *testing.T) {
			port, s := open(t)

			var removed []byte // everything take removed, in order
			size := cycle(takes)
			take := func(unread []byte) (int, bool, error) {
				wanted := size()
				n := min(wanted, len(unread))
				removed = append(removed, unread[:n]...)
				return n, n > 0 && wanted%2 == 0, nil // even sizes are items
			}
			ended := make(chan error, 1)
			go func() {
				for {
					item, err := s.Next(t.Context(), take)
					if err != nil {
						ended <- err
						return
					}
					if !bytes.HasSuffix(removed, item) || len(item) == 0 {
						t.Errorf("Next = %q, want what take just removed from %q", item, removed)
					}
				}
			}()

			split := cycle(pieces)
			for rest := input; len(rest) > 0; {
				n := min(max(split(), 1), len(rest))
				port.send(string(rest[:n]))
				rest = rest[n:]
			}
			port.failRead(io.EOF)

			if err := <-ended; err != usb.ErrGone {
				t.Errorf("Next ended with %v, want ErrGone", err)
			}
			left, _ := s.Next(t.Context(), func(unread []byte) (int, bool, error) { return len(unread), true, nil })
			if got := string(removed) + string(left); got != string(input) {
				t.Errorf("got %q, want %q", got, input)
			}
		})
	})
}
