package fakeflipper

import (
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
)

const readerPath = "/ext/apps/USB/sd_card_reader.fap"

// startReader starts the SD Card Reader with this argument.
func startReader(id uint32, args string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_AppStartRequest{AppStartRequest: &flipperpb.StartRequest{Name: readerPath, Args: args}}}
}

// seen reports whether the Mac sees the Flipper's port.
func seen(t *testing.T, f *Flipper) bool {
	t.Helper()
	ports, err := f.Host().Find(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return len(ports) > 0
}

// The made-up Flipper's card has the apps of firmware 1.5.1, and this project's SD
// Card Reader only when a test puts it there.
func TestReaderIsOnTheCardWhenPutThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		shipped := []string{"bad_usb.fap", "u2f.fap", "hid_usb.fap"}
		m.request(list(1, "/ext/apps/USB"))
		m.expect(listed(1, false, shipped...))
		f.SetReader(true)
		f.SetReader(true) // still one
		m.request(list(2, "/ext/apps/USB"))
		m.expect(listed(2, false, append(shipped, "sd_card_reader.fap")...))
		f.SetReader(false)
		m.request(list(3, "/ext/apps/USB"))
		m.expect(listed(3, false, shipped...))
	})
}

func TestReaderLendsTheCardWhenStartedWithLend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		m := openSession(t, f)
		m.request(startReader(3, "lend"))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
		time.Sleep(setupDelay)
		synctest.Wait()
		if seen(t, f) {
			t.Error("the Mac still sees the port, but the app has taken it")
		}
		if got := f.OpenAppName(); got != "SD Card Reader" {
			t.Errorf("OpenAppName() = %q, want SD Card Reader", got)
		}
		f.mu.Lock()
		card := f.checkCard("/ext")
		f.mu.Unlock()
		if card != flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY {
			t.Errorf("the Flipper's card is %v, want ERROR_STORAGE_NOT_READY while the Mac has it", card)
		}
	})
}

// Like the real app, it gives the port back before the card is mounted again.
func TestReaderGivesThePortBackWhenTheMacEjectsTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		m := openSession(t, f)
		m.request(startReader(3, "lend"))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
		time.Sleep(time.Minute)
		synctest.Wait()
		if seen(t, f) {
			t.Fatal("the Mac sees the port, but the app has the card")
		}
		m.conn.Close()

		f.Eject()
		if !seen(t, f) {
			t.Fatal("the Mac doesn't see the port after the eject")
		}
		m = openSession(t, f)
		m.request(space(4, "/ext"))
		m.expect(answered(4, flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY))
		if got := f.OpenAppName(); got != "SD Card Reader" {
			t.Errorf("OpenAppName() = %q while the card isn't mounted, want SD Card Reader", got)
		}
		time.Sleep(300 * time.Millisecond)
		synctest.Wait()
		m.request(space(5, "/ext"))
		m.expect(&flipperpb.Main{CommandId: 5, Content: &flipperpb.Main_StorageInfoResponse{
			StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: 16_000_000_000, FreeSpace: 12_000_000_000},
		}})
		if got := f.OpenAppName(); got != "" {
			t.Errorf("OpenAppName() = %q once the card is back, want the app closed", got)
		}
	})
}

// Finder ejects only what the Mac has. devfake can try anyway.
func TestEjectWithoutALentCardChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		f.Eject()
		for _, open := range []string{"NFC", "SD Card Reader"} {
			f.OpenApp(open)
			f.Eject()
			time.Sleep(time.Minute)
			synctest.Wait()
			if got := f.OpenAppName(); got != open {
				t.Errorf("OpenAppName() = %q after an eject, want %s open as before", got, open)
			}
		}
		m := openSession(t, f)
		m.request(space(1, "/ext"))
		m.expect(&flipperpb.Main{CommandId: 1, Content: &flipperpb.Main_StorageInfoResponse{
			StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: 16_000_000_000, FreeSpace: 12_000_000_000},
		}})
	})
}

// Started without "lend", the reader shows its start screen, where a person can
// choose to lend the card read-only. OK lends it.
func TestReaderWithoutLendWaitsForOK(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		m := openSession(t, f)
		m.request(startReader(3, ""))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
		time.Sleep(time.Minute)
		synctest.Wait()
		if !seen(t, f) {
			t.Fatal("the Mac doesn't see the port, but nobody chose to lend the card")
		}
		m.request(event(4, ok, press), event(5, ok, short), event(6, ok, release))
		m.expect(answered(4, flipperpb.CommandStatus_OK), answered(5, flipperpb.CommandStatus_OK))
		synctest.Wait()
		if seen(t, f) {
			t.Error("the Mac still sees the port after OK on the start screen")
		}
	})
}

// The real app refuses when the Flipper won't let go of the card. It stays open
// and says why on its screen.
func TestReaderCanRefuseToLend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		f.RefuseLend(true)
		m := openSession(t, f)
		m.request(startReader(3, "lend"), event(4, ok, press), event(5, ok, short), event(6, ok, release))
		m.expect(answered(3, flipperpb.CommandStatus_OK), answered(4, flipperpb.CommandStatus_OK),
			answered(5, flipperpb.CommandStatus_OK), answered(6, flipperpb.CommandStatus_OK))
		time.Sleep(time.Minute)
		synctest.Wait()
		if !seen(t, f) {
			t.Error("the Mac doesn't see the port, but the app refused to lend the card")
		}
		if got := f.OpenAppName(); got != "SD Card Reader" {
			t.Errorf("OpenAppName() = %q, want SD Card Reader still open", got)
		}
		m.request(space(7, "/ext"))
		m.expect(&flipperpb.Main{CommandId: 7, Content: &flipperpb.Main_StorageInfoResponse{
			StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: 16_000_000_000, FreeSpace: 12_000_000_000},
		}})

		f.RefuseLend(false)
		m.request(event(8, ok, press), event(9, ok, short), event(10, ok, release))
		m.expect(answered(8, flipperpb.CommandStatus_OK), answered(9, flipperpb.CommandStatus_OK))
		synctest.Wait()
		if seen(t, f) {
			t.Error("the Mac still sees the port after OK, once the app may lend the card")
		}
	})
}

// After a cable pull the real app waits, and offers the card to the Mac again when
// the cable is back, so that macOS checks it.
func TestReaderKeepsTheCardWhileTheCableIsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		m := openSession(t, f)
		m.request(startReader(3, "lend"))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
		time.Sleep(time.Second)
		synctest.Wait()
		f.Unplug()
		time.Sleep(time.Minute)
		f.Plug()
		synctest.Wait()
		if seen(t, f) {
			t.Error("the Mac sees the port after the cable is back, but the app still has the card")
		}
		f.Eject()
		if !seen(t, f) {
			t.Error("the Mac doesn't see the port after the eject")
		}
	})
}

// A person can also press a button on the Flipper itself, which the Mac doesn't
// send. OK on the reader's start screen lends the card there too.
func TestClickOnTheFlipperItself(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetReader(true)
		f.LoadApp(sdCardReader.Path)
		time.Sleep(time.Second) // until it shows its start screen
		synctest.Wait()
		f.Click(flipperpb.InputKey_OK)
		synctest.Wait()
		if seen(t, f) {
			t.Error("the Mac still sees the port after OK on the reader's start screen")
		}
		if events := f.KeyEvents(); len(events) != 0 {
			t.Errorf("the Mac sent the key events %v, want none, because the button was pressed on the Flipper", events)
		}
	})
}
