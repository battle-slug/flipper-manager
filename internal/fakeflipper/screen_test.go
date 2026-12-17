package fakeflipper

import (
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"

	"google.golang.org/protobuf/proto"
)

func startStream(id uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_GuiStartScreenStreamRequest{GuiStartScreenStreamRequest: &flipperpb.StartScreenStreamRequest{}}}
}

func stopStream(id uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_GuiStopScreenStreamRequest{GuiStopScreenStreamRequest: &flipperpb.StopScreenStreamRequest{}}}
}

func frame(picture string) *flipperpb.Main {
	return &flipperpb.Main{Content: &flipperpb.Main_GuiScreenFrame{GuiScreenFrame: &flipperpb.ScreenFrame{Data: []byte(picture)}}}
}

func TestStreamBeginsWithTheCurrentPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		if f.Streaming() {
			t.Error("Streaming() = true before anyone asked for it")
		}
		m.request(startStream(1))
		m.expect(answered(1, flipperpb.CommandStatus_OK), frame(recorded(t, "frame_desktop.bin")))
		if !f.Streaming() {
			t.Error("Streaming() = false after the start")
		}
		m.quiet(time.Minute) // nothing more until the picture changes
	})
}

func TestStreamCannotBeStartedTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(startStream(1))
		m.expect(answered(1, flipperpb.CommandStatus_OK), frame(recorded(t, "frame_desktop.bin")))
		m.request(startStream(2))
		m.expect(answered(2, flipperpb.CommandStatus_ERROR_VIRTUAL_DISPLAY_ALREADY_STARTED))
		m.quiet(time.Second)
	})
}

func TestEveryStartBringsAFirstPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		home := frame(recorded(t, "frame_desktop.bin"))
		for range 2 {
			m.request(startStream(1))
			m.expect(answered(1, flipperpb.CommandStatus_OK), home)
			m.request(stopStream(2), stopStream(3)) // stopping twice is fine
			m.expect(answered(2, flipperpb.CommandStatus_OK), answered(3, flipperpb.CommandStatus_OK))
			if f.Streaming() {
				t.Fatal("Streaming() = true after the stop")
			}
		}
	})
}

// openStream starts a session that sends the screen, and takes the first
// picture.
func openStream(t *testing.T, f *Flipper) *mac {
	t.Helper()
	m := openSession(t, f)
	m.request(startStream(1))
	m.expect(answered(1, flipperpb.CommandStatus_OK))
	m.message()
	return m
}

// do sends requests that must all get OK. It returns the newest picture that
// came meanwhile, or "" if the screen stayed as it was.
func (m *mac) do(requests ...*flipperpb.Main) (picture string) {
	m.t.Helper()
	m.request(requests...)
	for {
		if got, _ := m.arrived(); len(got) == 0 && len(requests) == 0 {
			return picture
		}
		message := m.message()
		if frame := message.GetGuiScreenFrame(); frame != nil {
			picture = string(frame.GetData())
			continue
		}
		if len(requests) == 0 || !proto.Equal(message, answered(requests[0].GetCommandId(), flipperpb.CommandStatus_OK)) {
			m.t.Fatalf("got %v, want OK for %v", message, requests)
		}
		requests = requests[1:]
	}
}

// tap presses a key and lets it go.
func (m *mac) tap(key flipperpb.InputKey) (picture string) {
	m.t.Helper()
	return m.do(event(1, key, press), event(2, key, short), event(3, key, release))
}

func TestOKOpensTheMenuAndBackClosesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openStream(t, New())
		for _, step := range []struct {
			key        flipperpb.InputKey
			held, want string
		}{
			{back, "", ""},
			{up, "", ""},
			{ok, "", recorded(t, "frame_menu.bin")},
			{back, recorded(t, "frame_menu_moved.bin"), recorded(t, "frame_desktop.bin")}, // only the icon moves first
		} {
			if got := m.do(event(1, step.key, press), event(2, step.key, long)); got != step.held {
				t.Errorf("%v held: got picture %.40q, want %.40q before the click", step.key, got, step.held)
			}
			if got := m.do(event(3, step.key, short), event(4, step.key, release)); got != step.want {
				t.Errorf("%v: got picture %.40q, want %.40q", step.key, got, step.want)
			}
		}
	})
}

// Whoever takes an open menu for the home screen starts an app by accident.
func TestOKInTheMenuOpensTheSelectedApp(t *testing.T) {
	for want, keys := range map[string][]flipperpb.InputKey{
		"Sub-GHz":      {ok, ok},
		"125 kHz RFID": {ok, down, ok},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			m := openStream(t, f)
			for _, key := range keys {
				m.tap(key)
			}
			if got := f.OpenAppName(); got != want {
				t.Errorf("after %v: OpenAppName() = %q, want %q", keys, got, want)
			}
		})
	}
}

func TestMenuOpensNoAppThatCannotStart(t *testing.T) {
	for name, prepare := range map[string]func(f *Flipper){
		"no SD card":      func(f *Flipper) { f.SetSDCard(false) },
		"not on the card": func(f *Flipper) { f.SetApps(nil) },
		"app does not load": func(f *Flipper) {
			f.SetApps([]App{{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START}})
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			prepare(f)
			m := openStream(t, f)
			m.tap(ok)
			m.tap(ok)
			if got := f.OpenAppName(); got != "" {
				t.Errorf("%s: OpenAppName() = %q, want none", name, got)
			}
		})
	}
}

func TestOKDoesNothingWhileAnAppLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", StartTakes: 4 * time.Second}})
		m := openStream(t, f)
		m.tap(ok)
		m.tap(ok)
		time.Sleep(time.Second)
		m.tap(ok)
		time.Sleep(3 * time.Second)
		m.expect(frame(drawnApp(56, 24)))
		m.tap(right)
		m.quiet(time.Minute) // a second start would open the app again, with the block in the middle
	})
}

func TestHoldingOKInTheMenuOpensNoApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		m.tap(ok)
		m.do(event(1, ok, press), event(2, ok, long), event(3, ok, repeat), event(4, ok, release))
		if got := f.OpenAppName(); got != "" {
			t.Errorf("OpenAppName() = %q, want none", got)
		}
	})
}

// labels returns the part of a menu picture with the names of the entries. The
// icons on the left of it move by themselves.
func labels(picture string) (labels string) {
	for row := range len(picture) / 128 {
		labels += picture[row*128+24 : row*128+120]
	}
	return labels
}

// The recordings show the same entry twice: only its icon has moved. A program
// that waits for the menu to follow a button must not be satisfied with that.
func TestIconInTheMenuMovesWithoutAnotherEntry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		menu, icon := recorded(t, "frame_menu.bin"), recorded(t, "frame_menu_moved.bin")
		if labels(menu) != labels(icon) {
			t.Fatal("the recordings show different entries, so this test is wrong")
		}
		m := openStream(t, New())
		m.tap(ok)
		if got := m.do(event(1, down, press)); got != icon {
			t.Errorf("Down pressed: got picture %.40q, want only another icon", got)
		}
		if got := m.do(event(2, down, short)); got == "" || labels(got) == labels(menu) {
			t.Errorf("Down clicked: the labels are still %.40q", labels(menu))
		}
	})
}

// There is no recording of another entry, so the fake makes that picture up from
// the recorded one: every label moves up by one line, and nothing else changes.
func TestDownMovesTheLabelsUpByOneLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openStream(t, New())
		m.tap(ok)
		before, after := recorded(t, "frame_menu_moved.bin"), m.tap(down) // the key moves the icon too
		label := func(picture string, line int) string {                  // a line has 24 pixels, and its label the first 16
			return picture[line*384+22:line*384+120] + picture[line*384+128+22:line*384+128+120]
		}
		for line, from := range []int{1, 2, 0} {
			if label(after, line) != label(before, from) {
				t.Errorf("line %d does not show what was in line %d", line, from)
			}
		}
		for i := range before {
			row, column := i/128, i%128
			if isLabel := row%3 < 2 && column >= 22 && column < 120; !isLabel && after[i] != before[i] {
				t.Fatalf("the picture also changed in column %d, rows %d to %d", column, row*8, row*8+7)
			}
		}
	})
}

func TestUpAndDownMoveInTheMenu(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openStream(t, New())
		m.tap(ok)
		menu, moved := recorded(t, "frame_menu.bin"), m.tap(down)
		if got := m.tap(up); got != menu {
			t.Errorf("Up: got picture %.40q", got)
		}
		if got := m.do(event(1, down, press), event(2, down, long)); labels(got) != labels(menu) {
			t.Errorf("Down held: got picture %.40q, want the same entry before it repeats", got)
		}
		if got := m.do(event(3, down, repeat)); got != moved {
			t.Errorf("Down repeated: got picture %.40q", got)
		}
		if got := m.do(event(4, down, release)); got != "" {
			t.Errorf("Down released: got picture %.40q, want none", got)
		}
		if got := m.tap(right); labels(got) != labels(moved) {
			t.Errorf("Right: got picture %.40q, want the same entry", got)
		}
	})
}

func TestMenuOpensAtItsFirstEntry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openStream(t, New())
		for _, key := range []flipperpb.InputKey{ok, down, right, back} { // three keys in the menu leave the icon moved
			m.tap(key)
		}
		if got := m.tap(ok); got != recorded(t, "frame_menu.bin") {
			t.Errorf("opened again after Down: got picture %.40q, want the first entry", got)
		}
	})
}

// drawnApp is what an open app should look like: a border, and a block of
// 8x8 pixels whose top left corner is at x, y.
func drawnApp(x, y int) string {
	picture := make([]byte, 1024)
	for py := range 64 {
		for px := range 128 {
			border := px == 0 || px == 127 || py == 0 || py == 63
			block := px >= x && px < x+8 && py >= y && py < y+8
			if border || block {
				picture[py/8*128+px] |= 1 << (py % 8) // eight rows per byte, lowest bit at the top
			}
		}
	}
	return string(picture)
}

func TestOpenAppShowsABorderAndABlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		f.OpenApp("NFC")
		m.expect(frame(drawnApp(56, 24)))
		f.ExitApp()
		m.expect(frame(recorded(t, "frame_desktop.bin")))
	})
}

func TestArrowsMoveTheBlockInAnApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("NFC")
		m := openStream(t, f)
		for _, step := range []struct {
			key  flipperpb.InputKey
			want string
		}{
			{left, drawnApp(48, 24)},
			{up, drawnApp(48, 16)},
			{right, drawnApp(56, 16)},
			{down, drawnApp(56, 24)},
			{ok, ""},
		} {
			if got := m.tap(step.key); got != step.want {
				t.Errorf("%v: got picture %.40q", step.key, got)
			}
		}
		m.do(event(1, right, press))
		if got := m.do(event(2, right, repeat)); got != drawnApp(64, 24) {
			t.Errorf("Right repeated: got picture %.40q", got)
		}
	})
}

func TestBlockStopsAtTheBorder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("NFC")
		m := openStream(t, f)
		for _, way := range []struct {
			key  flipperpb.InputKey
			want string
		}{
			{left, drawnApp(8, 24)},
			{up, drawnApp(8, 8)},
			{right, drawnApp(112, 8)},
			{down, drawnApp(112, 48)},
		} {
			var last string
			for range 20 {
				if picture := m.tap(way.key); picture != "" {
					last = picture
				}
			}
			if last != way.want {
				t.Errorf("%v 20 times: the block is not at the border, got picture %.40q", way.key, last)
			}
		}
	})
}
