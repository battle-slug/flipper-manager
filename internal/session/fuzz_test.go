package session

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protodelim"

	"flippermanager/internal/flipperpb"
)

// readInput is a second reader for the same input, built on the protobuf
// library. It returns the frames and whether the session has to end.
func readInput(input []byte) (frames []Frame, ends bool) {
	in := bufio.NewReader(bytes.NewReader(input))
	for {
		m := new(flipperpb.Main)
		err := protodelim.UnmarshalOptions{MaxSize: 65536}.UnmarshalFrom(in, m)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return frames, false // the rest may still come
		}
		if err != nil {
			return frames, true
		}
		if m.CommandId != 0 {
			continue
		}
		if m.CommandStatus == flipperpb.CommandStatus_ERROR_DECODE {
			return frames, true
		}
		if screen, ok := m.Content.(*flipperpb.Main_GuiScreenFrame); ok {
			var frame Frame
			frame.Orientation = screen.GuiScreenFrame.Orientation
			if copy(frame.Pixels[:], screen.GuiScreenFrame.Data) != 1024 || len(screen.GuiScreenFrame.Data) != 1024 {
				return frames, true
			}
			frames = append(frames, frame)
		}
	}
}

// Whatever the Flipper sends, and in whatever pieces it arrives, the session
// must hand over the right frames, end only for a reason and leave no request
// waiting.
func FuzzInput(f *testing.F) {
	frame := screenFrame(flipperpb.ScreenOrientation_VERTICAL, bytes.Repeat([]byte("\x00\x7f\x80\xff"), 256))
	for _, input := range []string{
		"",
		message(frame, frame),
		message(appLockStatus(2, true), frame, status(3, flipperpb.CommandStatus_ERROR)),
		message(properties(4, "charge.level", "83", "charge.state", "charging")...),
		message(listing(6, true, &flipperpb.File{Name: "a"}), listing(6, false), status(5, flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY)),
		message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, []byte("short")), frame),
		"\x04\x10\x02\x22\x00", // a decode error
		"\x03abc",
		"\x81\x80\x04",
		"\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff",
	} {
		f.Add([]byte(input), uint8(0))
		f.Add([]byte(input), uint8(255))
	}
	f.Fuzz(func(t *testing.T, input []byte, size uint8) {
		// The frame at the end shows whether the session still follows.
		input = append(input, message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, make([]byte, 1024)))...)
		frames, ends := readInput(input)

		synctest.Test(t, func(t *testing.T) {
			flipper, s := start(t)
			var answers []<-chan result[any]
			for _, request := range []func(context.Context) error{
				func(ctx context.Context) error { _, err := s.AppOpen(ctx); return err },
				func(ctx context.Context) error { _, err := s.Locked(ctx); return err },
				func(ctx context.Context) error { _, err := s.Battery(ctx); return err },
				func(ctx context.Context) error { _, err := s.Storage(ctx); return err },
				func(ctx context.Context) error { _, err := s.List(ctx, "/ext"); return err },
				func(ctx context.Context) error { return s.StartApp(ctx, "/ext/apps/a.fap", "") },
			} {
				answers = append(answers, background(func() (any, error) { return nil, request(t.Context()) }))
				synctest.Wait() // so that their command_ids are 2 to 7 in this order
			}

			// From single bytes, or about 2048 pieces, to everything at once.
			for piece := range slices.Chunk(input, len(input)*int(size)/255+len(input)/2048+1) {
				flipper.send(string(piece))
			}
			if !slices.Equal(flipper.frames, frames) {
				t.Errorf("got %d frames, want %d, or one of them is damaged", len(flipper.frames), len(frames))
			}
			if hasEnded(s) != ends {
				t.Errorf("ended = %v (%v), want %v", hasEnded(s), s.Err(), ends)
			}
			flipper.unplug()
			for _, answer := range answers {
				mustReturn(t, answer)
			}
		})
	})
}

var percent = regexp.MustCompile(`^0*(100|[1-9]?[0-9])$`)

func FuzzBattery(f *testing.F) {
	f.Add("83", "discharging")
	f.Add("100", "charged")
	f.Add("007", "charging")
	f.Add("101", "charged")
	f.Add("-1", "charging")
	f.Add("+5", "charging")
	f.Add("99999999999999999999", "charging")
	f.Add("50", "<b>full</b>")
	f.Fuzz(func(t *testing.T, level, state string) {
		if len(level)+len(state) > 1000 || !utf8.ValidString(level) || !utf8.ValidString(state) {
			t.Skip("the protocol cannot carry this")
		}
		var want Battery
		if number := percent.FindStringSubmatch(level); number != nil && slices.Contains([]string{"charging", "charged", "discharging"}, state) {
			want.Level, _ = strconv.Atoi(number[1])
			want.State = state
		}

		synctest.Test(t, func(t *testing.T) {
			flipper, s := start(t)
			answer := background(func() (Battery, error) { return s.Battery(t.Context()) })
			synctest.Wait()
			flipper.send(message(properties(2, "charge.level", level, "charge.state", state)...))
			if got, err := mustReturn(t, answer); got != want || (err != nil) != (want == Battery{}) {
				t.Errorf("Battery = %+v, %v, want %+v", got, err, want)
			}
		})
	})
}
