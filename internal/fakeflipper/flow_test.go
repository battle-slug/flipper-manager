package fakeflipper

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"

	"google.golang.org/protobuf/proto"
)

func TestSlowReaderGetsOnlyTheNewestPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		m.pause()
		for range 100 {
			f.OpenApp("NFC")
			synctest.Wait()
			f.ExitApp()
			synctest.Wait()
		}
		m.resume()
		// The first picture was on its way when the reader stopped.
		m.expect(frame(drawnApp(56, 24)), frame(recorded(t, "frame_desktop.bin")))
		m.quiet(time.Second)
	})
}

func TestPicturesAndRepliesDoNotMix(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		// The picture changes while a reply is on its way.
		m.pause()
		m.request(ping(5, strings.Repeat("x", 3000)))
		synctest.Wait()
		f.OpenApp("NFC")
		synctest.Wait()
		m.resume()
		m.expect(pong(5, strings.Repeat("x", 3000)), frame(drawnApp(56, 24)))
		// It changes and changes back while a reply is on its way.
		m.pause()
		m.request(ping(8, strings.Repeat("x", 3000)))
		synctest.Wait()
		f.ExitApp()
		synctest.Wait()
		f.OpenApp("NFC")
		synctest.Wait()
		m.resume()
		m.expect(pong(8, strings.Repeat("x", 3000)))
		m.quiet(time.Second)
		// A request comes while a picture is on its way.
		m.pause()
		m.request(ping(6, strings.Repeat("y", 1000)))
		synctest.Wait()
		f.ExitApp()
		synctest.Wait()
		m.request(ping(7, "z"))
		synctest.Wait()
		m.resume()
		m.expect(pong(6, strings.Repeat("y", 1000)), frame(recorded(t, "frame_desktop.bin")), pong(7, "z"))
	})
}

func TestWriteBlocksWhileTheFlipperIsBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.pause() // the Flipper cannot get rid of its replies, so it stops reading
		done := make(chan struct{})
		go func() {
			defer close(done)
			for id := range uint32(100) {
				m.request(ping(id, strings.Repeat("x", 500)))
			}
		}()
		synctest.Wait()
		select {
		case <-done:
			t.Error("the port took 50 KB that nobody read")
		default:
		}
		m.resume()
		for id := range uint32(100) {
			m.expect(pong(id, strings.Repeat("x", 500)))
		}
		<-done
	})
}

func TestWriteBlocksWhileTheFlipperDoesNotRead(t *testing.T) {
	for name, end := range map[string]func(f *Flipper, m *mac){
		"closing":    func(f *Flipper, m *mac) { m.conn.Close() },
		"unplugging": func(f *Flipper, m *mac) { f.Unplug() },
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			m := openSession(t, f)
			written := make(chan error, 1)
			write := func() {
				_, err := m.conn.Write([]byte{0}) // an empty message
				written <- err
			}
			f.StopReading(true)
			go write()
			time.Sleep(time.Hour)
			select {
			case err := <-written:
				t.Fatalf("Write() returned %v", err)
			default:
			}
			f.StopReading(false)
			if err := <-written; err != nil {
				t.Errorf("Write() error = %v once the Flipper reads again", err)
			}
			m.expect(answered(0, flipperpb.CommandStatus_ERROR_DECODE))
			f.StopReading(true)
			go write()
			synctest.Wait()
			end(f, m)
			if err := <-written; !errors.Is(err, usb.ErrGone) {
				t.Errorf("%s: the blocked Write() ended with %v, want ErrGone", name, err)
			}
		})
	}
}

func TestSilentFlipperGoesOnLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		f.SetSilent(true)
		m.request(ping(1, "a"), event(2, flipperpb.InputKey_OK, flipperpb.InputType_PRESS))
		f.OpenApp("NFC")
		m.quiet(time.Hour)
		if got := f.KeyEvents(); len(got) != 0 {
			t.Errorf("KeyEvents() = %v while it hangs, want none", got)
		}
		if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 1 {
			t.Errorf("Find() = %v, %v, want the port", ports, err)
		}
		f.SetSilent(false)
		m.request(stopStream(3))
		var replies []*flipperpb.Main
		for len(replies) < 3 {
			if message := m.message(); message.GetGuiScreenFrame() == nil {
				replies = append(replies, message)
			}
		}
		for i, want := range []*flipperpb.Main{pong(1, "a"), answered(2, flipperpb.CommandStatus_OK), answered(3, flipperpb.CommandStatus_OK)} {
			if !proto.Equal(replies[i], want) {
				t.Errorf("reply %d: got %v, want %v", i+1, replies[i], want)
			}
		}
	})
}

func TestSilentFlipperStartsNoConsole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetSilent(true)
		m := connect(t, f)
		m.quiet(time.Hour)
		f.SetSilent(false)
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want the banner", got)
		}
	})
}

// The Mac keeps what it received, so a program can meet old bytes before the
// new console begins.
func TestOutputFromBeforeTheDTRDropCanStillBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.pause()
		m.request(ping(1, strings.Repeat("x", 500)))
		synctest.Wait()
		m.toggleDTR()
		time.Sleep(time.Second)
		m.resume()
		m.expect(pong(1, strings.Repeat("x", 500)))
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want the banner", got)
		}
	})
}
