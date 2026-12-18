package session

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

func TestStartPingsTheFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		f.mustGet(ping)
	})
}

func TestStartReturnsOnceTheFlipperAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		mustStillWait(t, started)
		f.send(pong)
		if s, err := mustReturn(t, started); s == nil || err != nil {
			t.Errorf("Start = %v, %v, want a session", s, err)
		}
	})
}

func TestStartFailsWhenTheFlipperRefuses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		synctest.Wait()
		f.send(message(status(1, flipperpb.CommandStatus_ERROR_BUSY)))
		s, err := mustReturn(t, started)
		if want := "session: ping: the Flipper answered ERROR_BUSY"; s != nil || fmt.Sprint(err) != want {
			t.Errorf("Start = %v, %v, want %q", s, err, want)
		}
	})
}

func TestStartFailsWhenTheFlipperIsUnplugged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		mustStillWait(t, started)
		f.unplug()
		if s, err := mustReturn(t, started); s != nil || err != usb.ErrGone {
			t.Errorf("Start = %v, %v, want ErrGone", s, err)
		}
	})
}

func TestStartGivesUpAfterThreeSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		time.Sleep(3*time.Second - time.Millisecond)
		mustStillWait(t, started)
		time.Sleep(time.Millisecond)
		if s, err := mustReturn(t, started); s != nil || err != ErrNoAnswer {
			t.Errorf("Start = %v, %v, want ErrNoAnswer", s, err)
		}
	})
}

func TestStartEndsWhenItsContextIsCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		ctx, cancel := context.WithCancel(t.Context())
		started := background(func() (*Session, error) { return Start(ctx, stream, f.show) })
		mustStillWait(t, started)
		cancel()
		if s, err := mustReturn(t, started); s != nil || err != context.Canceled {
			t.Errorf("Start = %v, %v, want context.Canceled", s, err)
		}
	})
}

func TestSessionOutlivesTheContextOfItsStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		ctx, cancel := context.WithCancel(t.Context())
		started := background(func() (*Session, error) { return Start(ctx, stream, f.show) })
		synctest.Wait()
		f.send(pong)
		s, err := mustReturn(t, started)
		if err != nil {
			t.Fatalf("Start = %v, want a session", err)
		}
		t.Cleanup(s.Stop)
		cancel()
		mustRun(t, s)
	})
}

// Somebody else can take over the stream after a failed start, so a reply that
// comes too late must not vanish in the session.
func TestFailedStartLeavesTheStreamToOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		if _, err := Start(t.Context(), stream, f.show); err != ErrNoAnswer {
			t.Fatalf("Start = %v, want ErrNoAnswer", err)
		}
		f.send(pong)
		f.mustLeaveUnread(stream, pong)
	})
}

// The caller gets no session to stop, so Start itself must wait.
func TestFailedStartWaitsForARunningOnFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		f.slow = 4 * time.Second
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		synctest.Wait()
		f.send(message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_menu.bin"))))
		time.Sleep(3 * time.Second) // now Start gives up
		mustStillWait(t, started)
		time.Sleep(time.Second)
		if s, err := mustReturn(t, started); s != nil || err != ErrNoAnswer {
			t.Errorf("Start = %v, %v, want ErrNoAnswer", s, err)
		}
	})
}

func TestReplyInPiecesIsReadAsAWhole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		synctest.Wait()
		for _, piece := range []string{pong[:1], pong[1:3], pong[3:4]} {
			f.send(piece)
			mustStillWait(t, started)
		}
		f.send(pong[4:])
		if s, err := mustReturn(t, started); s == nil || err != nil {
			t.Errorf("Start = %v, %v, want a session", s, err)
		}
	})
}

func TestLongReplyIsReadAsAWhole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, stream := connect(t)
		started := background(func() (*Session, error) { return Start(t.Context(), stream, f.show) })
		synctest.Wait()
		// 200 bytes of data make a message of 208 bytes, whose length takes two bytes.
		long := "\xd0\x01\x08\x01\x32\xcb\x01\x0a\xc8\x01" + strings.Repeat("x", 200)
		f.send(long[:len(long)-1])
		mustStillWait(t, started)
		f.send(long[len(long)-1:])
		if s, err := mustReturn(t, started); s == nil || err != nil {
			t.Errorf("Start = %v, %v, want a session", s, err)
		}
	})
}

func TestMessagesThatArriveTogetherAreAllRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := start(t)
		f.send(message(
			screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_desktop.bin")),
			screenFrame(flipperpb.ScreenOrientation_VERTICAL, recorded(t, "frame_menu.bin")),
			screenFrame(flipperpb.ScreenOrientation_HORIZONTAL_FLIP, recorded(t, "frame_menu_moved.bin")),
		))

		var got []flipperpb.ScreenOrientation
		for _, frame := range f.frames {
			got = append(got, frame.Orientation)
		}
		want := []flipperpb.ScreenOrientation{
			flipperpb.ScreenOrientation_HORIZONTAL,
			flipperpb.ScreenOrientation_VERTICAL,
			flipperpb.ScreenOrientation_HORIZONTAL_FLIP,
		}
		if !slices.Equal(got, want) {
			t.Errorf("got frames with the orientations %v, want %v", got, want)
		}
	})
}

func TestLongestAllowedMessageIsRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		// A ping reply that nobody asked for. Its 65526 bytes of data make a
		// message of exactly 64 KiB. The frame after it shows that all of it was
		// read.
		f.send("\x80\x80\x04\x08\x4d\x32\xfa\xff\x03\x0a\xf6\xff\x03" + strings.Repeat("x", 65526) +
			message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_menu.bin"))))
		mustRun(t, s)
		if len(f.frames) != 1 {
			t.Errorf("got %d frames after the long message, want 1", len(f.frames))
		}
	})
}

// A wrong length must not make the session collect input for ever, or crash.
func TestImpossibleLengthEndsTheSession(t *testing.T) {
	for name, length := range map[string]string{
		"64 KiB + 1":     "\x81\x80\x04",
		"largest number": "\xff\xff\xff\xff\xff\xff\xff\xff\xff\x01",
		"no number":      "\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff",
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				f.send(length)
				mustEnd(t, s)
			})
		})
	}
}

func TestDamagedMessageEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.send("\x03abc")
		mustEnd(t, s)
	})
}

// This is how the Flipper ends a session that it could not follow.
func TestDecodeErrorEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		synctest.Wait()
		f.send("\x04\x10\x02\x22\x00") // command_status 2 and no command_id
		mustEnd(t, s)
		if _, err := mustReturn(t, answer); err != s.Err() {
			t.Errorf("AppOpen = %v, want %v", err, s.Err())
		}
	})
}

func TestUnrequestedMessagesAreIgnored(t *testing.T) {
	for name, unrequested := range map[string]string{
		"lock status": message(&flipperpb.Main{Content: &flipperpb.Main_DesktopStatus{DesktopStatus: &flipperpb.Status{Locked: true}}}),
		"app state":   message(&flipperpb.Main{Content: &flipperpb.Main_AppStateResponse{AppStateResponse: &flipperpb.AppStateResponse{State: flipperpb.AppState_APP_STARTED}}}),
		"unknown ID":  message(&flipperpb.Main{CommandId: 77, CommandStatus: flipperpb.CommandStatus_ERROR, Content: &flipperpb.Main_Empty{Empty: &flipperpb.Empty{}}}),
		"nothing":     "\x00",
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				f.send(unrequested)
				mustRun(t, s)
				if len(f.frames) != 0 {
					t.Error("onFrame was called without a frame")
				}
			})
		})
	}
}

func TestScreenFrameIsHandedOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := start(t)
		menu := recorded(t, "frame_menu.bin")
		f.send(message(screenFrame(flipperpb.ScreenOrientation_VERTICAL_FLIP, menu)))

		if len(f.frames) != 1 {
			t.Fatalf("got %d frames, want 1", len(f.frames))
		}
		if got := f.frames[0]; got.Orientation != flipperpb.ScreenOrientation_VERTICAL_FLIP || !bytes.Equal(got.Pixels[:], menu) {
			t.Errorf("got another picture or orientation (%v) than the Flipper sent", got.Orientation)
		}
	})
}

// A key that is let go must not seem stuck because a picture takes long.
func TestSlowOnFrameDoesNotHoldBackAKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.slow = 10 * time.Second
		f.send(message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_menu.bin"))))
		released := background(func() (any, error) { return nil, s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_RELEASE) })
		if _, err := mustReturn(t, released); err != nil {
			t.Errorf("SendKey = %v, want nil", err)
		}
	})
}

func TestFrameOfTheWrongSizeEndsTheSession(t *testing.T) {
	for _, size := range []int{0, 1023, 1025} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				mustRun(t, s)
				f.send(message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, make([]byte, size))))
				mustEnd(t, s)
				if len(f.frames) != 0 {
					t.Error("the damaged frame was handed over")
				}
			})
		})
	}
}

func TestRepliesReachTheRequestsTheyBelongTo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		ask := func() (bool, error) { return s.AppOpen(t.Context()) }
		second := background(ask)
		synctest.Wait()
		third := background(ask)
		synctest.Wait()

		f.send(message(appLockStatus(3, true)))
		mustStillWait(t, second)
		if open, err := mustReturn(t, third); !open || err != nil {
			t.Errorf("request 3 got %v, %v, want true", open, err)
		}
		f.send(message(appLockStatus(2, false)))
		if open, err := mustReturn(t, second); open || err != nil {
			t.Errorf("request 2 got %v, %v, want false", open, err)
		}
	})
}

// answerListings plays a Flipper whose replies overlap: it sends the two halves
// of a listing with other replies and a screen frame between them.
func answerListings(port net.Conn, frame *flipperpb.Main) {
	in := bufio.NewReader(port)
	for n := 0; ; n++ {
		request := new(flipperpb.Main)
		if protodelim.UnmarshalFrom(in, request) != nil {
			return // the test is over
		}
		id, dir := request.GetCommandId(), request.GetStorageListRequest().GetPath()
		if dir == "" { // the ping or a key
			port.Write([]byte(message(status(id, flipperpb.CommandStatus_OK))))
			continue
		}
		go func() {
			time.Sleep(time.Duration(n%5) * time.Millisecond) // later requests may come first
			port.Write([]byte(message(listing(id, true, &flipperpb.File{Type: flipperpb.File_DIR, Name: "in " + dir}), frame)))
			time.Sleep(time.Millisecond)
			port.Write([]byte(message(listing(id, false, &flipperpb.File{Name: "also in " + dir}))))
		}()
	}
}

func TestOverlappingRequestsGetTheirOwnReplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac, port := net.Pipe()
		stream := usb.NewStream(&macEnd{Conn: mac})
		t.Cleanup(func() { stream.Close() })
		go answerListings(port, screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_menu.bin")))
		frames := 0
		s, err := Start(t.Context(), stream, func(Frame) { frames++ })
		if err != nil {
			t.Fatalf("Start = %v, want a session", err)
		}

		var tabs sync.WaitGroup
		for tab := range 8 {
			tabs.Go(func() {
				for n := range 25 {
					if err := s.SendKey(flipperpb.InputKey_DOWN, flipperpb.InputType_SHORT); err != nil {
						t.Errorf("SendKey = %v, want nil", err)
					}
					dir := fmt.Sprintf("/ext/%d/%d", tab, n)
					got, err := s.List(t.Context(), dir)
					if want := []Entry{{"in " + dir, true}, {"also in " + dir, false}}; !slices.Equal(got, want) || err != nil {
						t.Errorf("List = %v, %v, want %v", got, err, want)
					}
				}
			})
		}
		tabs.Wait()
		s.Stop()
		if frames != 200 {
			t.Errorf("got %d frames, want 200", frames)
		}
	})
}

// The Flipper uses command_id 0 for messages that nobody asked for.
func TestCommandIDSkipsZero(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		s.lastID = math.MaxUint32
		answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		f.mustGet("\x05\x08\x01\x8a\x01\x00")
		f.send(message(appLockStatus(1, true)))
		if open, err := mustReturn(t, answer); !open || err != nil {
			t.Errorf("AppOpen = %v, %v, want true", open, err)
		}
	})
}

func TestSecondReplyToTheSameRequestIsIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		synctest.Wait()
		f.send(message(appLockStatus(2, true), appLockStatus(2, false)))
		if open, err := mustReturn(t, answer); !open || err != nil {
			t.Errorf("AppOpen = %v, %v, want the first reply, true", open, err)
		}
		f.send(message(appLockStatus(2, false)))
		mustRun(t, s)
	})
}

func TestUnexpectedStatusIsAnErrorThatNamesRequestAndStatus(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		synctest.Wait()
		f.send(message(status(2, flipperpb.CommandStatus_ERROR_BUSY)))
		_, err := mustReturn(t, answer)
		if want := "session: check for an open app: the Flipper answered ERROR_BUSY"; err == nil || err.Error() != want {
			t.Errorf("AppOpen = %v, want %q", err, want)
		}
		mustRun(t, s)
	})
}

// longPart is one of many parts of a reply to request 2. A little less than 1 MiB
// is reached after 17 of them, and a little more after 18.
func longPart() string {
	return message(&flipperpb.Main{CommandId: 2, HasNext: true, Content: &flipperpb.Main_SystemPingResponse{
		SystemPingResponse: &flipperpb.PingResponse{Data: make([]byte, 60_000)},
	}})
}

// Only the last part of a reply ends the wait for it. Without a limit, a faulty
// Flipper could go on until the memory is full.
func TestEndlessReplyEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) { return nil, s.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap", "") })
		synctest.Wait()
		for range 17 {
			f.send(longPart())
		}
		mustStillWait(t, answer)
		f.send(longPart())
		mustEnd(t, s)
		if _, err := mustReturn(t, answer); err != s.Err() {
			t.Errorf("StartApp = %v, want %v", err, s.Err())
		}
	})
}

func TestRequestGivesUp(t *testing.T) {
	for name, request := range map[string]func(context.Context, *Session) error{
		"StartScreen": func(ctx context.Context, s *Session) error { return s.StartScreen(ctx) },
		"StopScreen":  func(ctx context.Context, s *Session) error { return s.StopScreen(ctx) },
		"AppOpen":     func(ctx context.Context, s *Session) error { _, err := s.AppOpen(ctx); return err },
		"Locked":      func(ctx context.Context, s *Session) error { _, err := s.Locked(ctx); return err },
		"Battery":     func(ctx context.Context, s *Session) error { _, err := s.Battery(ctx); return err },
		"Storage":     func(ctx context.Context, s *Session) error { _, err := s.Storage(ctx); return err },
		"List":        func(ctx context.Context, s *Session) error { _, err := s.List(ctx, "/ext"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, s := start(t)
				limit := 5 * time.Second
				if name == "AppOpen" {
					limit = 15 * time.Second // the Flipper answers only when an app has loaded
				}
				answer := background(func() (any, error) { return nil, request(t.Context(), s) })
				time.Sleep(limit - time.Millisecond)
				mustStillWait(t, answer)
				time.Sleep(time.Millisecond)
				if _, err := mustReturn(t, answer); err != ErrNoAnswer {
					t.Errorf("%s = %v, want ErrNoAnswer", name, err)
				}
				mustRun(t, s)
			})
		})
	}
}

func TestLateReplyDoesNotDisturbOtherRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		if _, err := s.AppOpen(t.Context()); err != ErrNoAnswer {
			t.Fatalf("AppOpen = %v, want ErrNoAnswer", err)
		}
		answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		synctest.Wait()
		f.send(message(appLockStatus(2, false), appLockStatus(3, true)))
		if open, err := mustReturn(t, answer); !open || err != nil {
			t.Errorf("the next request got %v, %v, want its own reply, true", open, err)
		}
	})
}

// The rest of the frame is still on its way when the request gives up.
func TestRequestThatGivesUpLeavesHalfAMessageAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		synctest.Wait()
		frame := message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_menu.bin")))
		f.send(frame[:500])
		time.Sleep(15 * time.Second)
		if _, err := mustReturn(t, answer); err != ErrNoAnswer {
			t.Errorf("AppOpen = %v, want ErrNoAnswer", err)
		}
		f.send(frame[500:])
		mustRun(t, s)
		if len(f.frames) != 1 {
			t.Errorf("got %d frames, want 1", len(f.frames))
		}
	})
}

// The Flipper does not know about the time limit. It goes on with a long reply,
// and nobody collects that any more.
func TestLateReplyMayBeLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		if _, err := s.AppOpen(t.Context()); err != ErrNoAnswer {
			t.Fatalf("AppOpen = %v, want ErrNoAnswer", err)
		}
		for range 18 {
			f.send(longPart())
		}
		mustRun(t, s)
	})
}

// The reply and the time limit can come at the same moment. Whichever wins, the
// session must go on. Trying often catches a reader that waits for a request
// that has just given up.
func TestReplyAtTheVeryLastMomentDoesNotBlockTheSession(t *testing.T) {
	for range 500 {
		synctest.Test(t, func(t *testing.T) {
			f, s := start(t)
			first := background(func() (bool, error) { return s.AppOpen(t.Context()) })
			time.Sleep(15 * time.Second)
			f.port.Write([]byte(message(appLockStatus(2, true))))
			if open, err := mustReturn(t, first); open != (err == nil) || err != nil && err != ErrNoAnswer {
				t.Fatalf("AppOpen = %v, %v, want the reply or ErrNoAnswer", open, err)
			}

			second := background(func() (bool, error) { return s.AppOpen(t.Context()) })
			synctest.Wait()
			f.send(message(appLockStatus(3, true)))
			if open, err := mustReturn(t, second); !open || err != nil {
				t.Fatalf("the next request got %v, %v, want true", open, err)
			}
		})
	}
}

func TestCancelledRequestReturnsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := start(t)
		ctx, cancel := context.WithCancel(t.Context())
		answer := background(func() (bool, error) { return s.AppOpen(ctx) })
		mustStillWait(t, answer)
		cancel()
		if _, err := mustReturn(t, answer); err != context.Canceled {
			t.Errorf("AppOpen = %v, want context.Canceled", err)
		}
		mustRun(t, s)
	})
}

func TestCancelledRequestIsNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := s.AppOpen(ctx); err != context.Canceled {
			t.Errorf("AppOpen = %v, want context.Canceled", err)
		}
		f.mustGet("")
	})
}

// Nobody expects an app to start after its launch was cancelled.
func TestRequestCancelledBeforeItsTurnIsNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.mac.linger = 2 * time.Second
		background(func() (any, error) { return nil, s.SendKey(flipperpb.InputKey_UP, flipperpb.InputType_PRESS) })
		f.mustGet("\x05\x08\x02\xba\x01\x00")

		ctx, cancel := context.WithCancel(t.Context())
		answer := background(func() (any, error) { return nil, s.StartApp(ctx, "/ext/apps/NFC/nfc.fap", "") })
		mustStillWait(t, answer)
		cancel()
		if _, err := mustReturn(t, answer); err != context.Canceled {
			t.Errorf("StartApp = %v, want context.Canceled", err)
		}
		time.Sleep(2 * time.Second)
		f.mustGet("")
	})
}

func TestUnpluggingEndsWaitingRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		var answers []<-chan result[bool]
		for range 3 {
			answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
			mustStillWait(t, answer)
			answers = append(answers, answer)
		}
		f.unplug()
		for _, answer := range answers {
			if _, err := mustReturn(t, answer); err != usb.ErrGone {
				t.Errorf("AppOpen = %v, want ErrGone", err)
			}
		}
		if !hasEnded(s) || s.Err() != usb.ErrGone {
			t.Errorf("Done closed = %v, Err = %v, want true, ErrGone", hasEnded(s), s.Err())
		}
	})
}

// Some apps take over the USB port as soon as they have started. Here the
// request looks for its reply when the port is long gone. Trying often catches
// a choice that is made at random.
func TestReplyCountsWhenThePortDisappearsRightAfterIt(t *testing.T) {
	for range 50 {
		synctest.Test(t, func(t *testing.T) {
			f, s := start(t)
			f.mac.linger = time.Second
			answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
			synctest.Wait()
			f.send(message(appLockStatus(2, true)))
			f.unplug()
			time.Sleep(time.Second)
			if open, err := mustReturn(t, answer); !open || err != nil {
				t.Fatalf("AppOpen = %v, %v, want the reply, true", open, err)
			}
		})
	}
}

func TestStalledPortEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.mac.full = true
		if err := s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS); err != usb.ErrStalled {
			t.Errorf("SendKey = %v, want ErrStalled", err)
		}
		synctest.Wait()
		if !hasEnded(s) || s.Err() != usb.ErrStalled {
			t.Errorf("Done closed = %v, Err = %v, want true, ErrStalled", hasEnded(s), s.Err())
		}
	})
}

func TestStopEndsWaitingRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := start(t)
		asked := background(func() (bool, error) { return s.AppOpen(t.Context()) })
		started := background(func() (any, error) { return nil, s.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap", "") })
		mustStillWait(t, asked)
		mustStillWait(t, started)
		s.Stop()
		mustEnd(t, s)
		if _, err := mustReturn(t, asked); err != s.Err() {
			t.Errorf("AppOpen = %v, want %v", err, s.Err())
		}
		if _, err := mustReturn(t, started); err != s.Err() {
			t.Errorf("StartApp = %v, want %v", err, s.Err())
		}
	})
}

// The console takes over the stream after Stop.
func TestStopLeavesTheStreamToOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		s.Stop()
		f.send(pong)
		f.mustLeaveUnread(s.stream, pong)
		if err := s.stream.Write([]byte("led r 0\r")); err != nil {
			t.Errorf("Write after Stop = %v, want nil", err)
		}
		f.mustGet("led r 0\r")
	})
}

// The console takes over the stream after Stop. It would read a late request as
// typed text.
func TestNothingIsSentAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		s.Stop()
		mustEnd(t, s)
		if err := s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS); err == nil || err != s.Err() {
			t.Errorf("SendKey = %v, want %v", err, s.Err())
		}
		if _, err := s.AppOpen(t.Context()); err == nil || err != s.Err() {
			t.Errorf("AppOpen = %v, want %v", err, s.Err())
		}
		f.mustGet("")
	})
}

func TestKeyWaitingForItsTurnIsNotSentAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.mac.linger = 2 * time.Second
		press := background(func() (any, error) { return nil, s.SendKey(flipperpb.InputKey_UP, flipperpb.InputType_PRESS) })
		f.mustGet("\x05\x08\x02\xba\x01\x00")
		release := background(func() (any, error) { return nil, s.SendKey(flipperpb.InputKey_UP, flipperpb.InputType_RELEASE) })
		mustStillWait(t, release)
		s.Stop()
		if _, err := mustReturn(t, press); err != nil {
			t.Errorf("first SendKey = %v, want nil, because the Flipper got it", err)
		}
		if _, err := mustReturn(t, release); err == nil || err != s.Err() {
			t.Errorf("second SendKey = %v, want %v", err, s.Err())
		}
		f.mustGet("")
	})
}

func TestStopWaitsForARunningWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.mac.linger = 2 * time.Second
		key := background(func() (any, error) { return nil, s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS) })
		synctest.Wait()
		stopped := background(func() (any, error) { s.Stop(); return nil, nil })
		time.Sleep(2*time.Second - time.Millisecond)
		mustStillWait(t, stopped)
		time.Sleep(time.Millisecond)
		mustReturn(t, stopped)
		if _, err := mustReturn(t, key); err != nil {
			t.Errorf("SendKey = %v, want nil, because the Flipper got it", err)
		}
	})
}

func TestStopWaitsForAWriteOfASessionThatHasEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.mac.linger = 2 * time.Second
		background(func() (any, error) { return nil, s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS) })
		synctest.Wait()
		f.send("\x03abc") // a damaged message ends the session while the key is being written
		mustEnd(t, s)
		stopped := background(func() (any, error) { s.Stop(); return nil, nil })
		time.Sleep(2*time.Second - time.Millisecond)
		mustStillWait(t, stopped)
		time.Sleep(time.Millisecond)
		mustReturn(t, stopped)
	})
}

func TestStopWaitsForARunningOnFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.slow = time.Second
		f.send(message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_menu.bin"))))
		s.Stop()
		if len(f.frames) != 1 {
			t.Error("Stop returned while onFrame was still running")
		}
	})
}

func TestStopAfterTheEndKeepsTheReason(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.unplug()
		s.Stop()
		s.Stop()
		if s.Err() != usb.ErrGone {
			t.Errorf("Err = %v, want ErrGone", s.Err())
		}
	})
}
