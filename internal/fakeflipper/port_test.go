package fakeflipper

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

func TestFindReportsTheConnectedFlipper(t *testing.T) {
	ports, err := New().Host().Find(t.Context())
	want := []usb.Port{{Path: "/dev/cu.usbmodemflip_Testname1", Name: "Testname"}}
	if err != nil || !slices.Equal(ports, want) {
		t.Errorf("Find() = %v, %v, want %v", ports, err, want)
	}
}

func TestUnpluggedFlipperIsNotFoundUntilItReturns(t *testing.T) {
	f := New()
	f.Unplug()
	if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 0 {
		t.Errorf("unplugged: Find() = %v, %v, want nothing", ports, err)
	}
	f.Plug()
	if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 1 {
		t.Errorf("plugged in again: Find() = %v, %v, want one port", ports, err)
	}
}

func TestOpeningAPortThatIsNotThereFails(t *testing.T) {
	f := New()
	if _, err := f.Host().Open(usb.Port{Path: "/dev/cu.usbmodemflip_Testname2", Name: "Testname"}); !errors.Is(err, usb.ErrGone) {
		t.Errorf("another Flipper's port: Open() error = %v, want ErrGone", err)
	}
	f.Unplug()
	if _, err := f.Host().Open(port); !errors.Is(err, usb.ErrGone) {
		t.Errorf("unplugged: Open() error = %v, want ErrGone", err)
	}
}

func TestOnlyOneProgramCanHaveThePortOpen(t *testing.T) {
	f := New()
	first, err := f.Host().Open(port)
	if err != nil {
		t.Fatal(err)
	}
	if !f.PortOpen() {
		t.Error("PortOpen() = false while the port is open")
	}
	if _, err := f.Host().Open(port); !errors.Is(err, usb.ErrBusy) {
		t.Errorf("second Open() error = %v, want ErrBusy", err)
	}
	first.Close()
	if f.PortOpen() {
		t.Error("PortOpen() = true after Close")
	}
	second, err := f.Host().Open(port)
	if err != nil {
		t.Fatalf("Open() after Close: %v", err)
	}
	second.Close()
	if got := f.Opens(); got != 2 {
		t.Errorf("Opens() = %d, want 2: the refused one does not count", got)
	}
}

func TestAnotherProgramHoldingThePortKeepsItBusy(t *testing.T) {
	f := New()
	screen := usb.Holder{PID: 4242, Name: "screen"}
	f.SetHolders(screen)
	if holders, err := f.Host().Holders(t.Context(), port); err != nil || !slices.Equal(holders, []usb.Holder{screen}) {
		t.Errorf("Holders() = %v, %v, want %v", holders, err, screen)
	}
	if _, err := f.Host().Open(port); !errors.Is(err, usb.ErrBusy) {
		t.Errorf("Open() error = %v, want ErrBusy", err)
	}
	f.SetHolders()
	if holders, err := f.Host().Holders(t.Context(), port); err != nil || len(holders) != 0 {
		t.Errorf("after it quit: Holders() = %v, %v, want none", holders, err)
	}
	conn, err := f.Host().Open(port)
	if err != nil {
		t.Fatalf("after it quit: Open() error = %v", err)
	}
	conn.Close()
}

// Opening must still work then: noticing qFlipper is the program's job.
func TestQFlipperRunningDoesNotKeepThePortBusy(t *testing.T) {
	f := New()
	if running, err := f.Host().QFlipperRunning(t.Context()); err != nil || running {
		t.Errorf("QFlipperRunning() = %v, %v, want false at first", running, err)
	}
	f.SetQFlipper(true)
	if running, err := f.Host().QFlipperRunning(t.Context()); err != nil || !running {
		t.Errorf("QFlipperRunning() = %v, %v, want true", running, err)
	}
	conn, err := f.Host().Open(port)
	if err != nil {
		t.Fatalf("Open() error = %v while qFlipper runs", err)
	}
	conn.Close()
}

func TestHostQuestionsFailOnceTheirContextHasEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	host := New().Host()
	if ports, err := host.Find(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Find() = %v, %v, want context.Canceled", ports, err)
	}
	if holders, err := host.Holders(ctx, port); !errors.Is(err, context.Canceled) {
		t.Errorf("Holders() = %v, %v, want context.Canceled", holders, err)
	}
	if running, err := host.QFlipperRunning(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("QFlipperRunning() = %v, %v, want context.Canceled", running, err)
	}
}

func TestClosingThePortLeavesNothingRunning(t *testing.T) {
	// synctest.Test fails if a goroutine is still there at the end.
	synctest.Test(t, func(t *testing.T) {
		conn, err := New().Host().Open(port)
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
	})
}

func TestUnpluggingMakesPendingAndLaterCallsFail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		conn, err := f.Host().Open(port)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		time.Sleep(time.Second) // the banner has arrived and is not read yet
		f.Unplug()
		if n, err := conn.Read(make([]byte, 100)); n != 0 || !errors.Is(err, usb.ErrGone) {
			t.Errorf("Read() = %d, %v, want ErrGone and no old data", n, err)
		}
		if n, err := conn.Write([]byte("x")); n != 0 || !errors.Is(err, usb.ErrGone) {
			t.Errorf("Write() = %d, %v, want ErrGone", n, err)
		}
		if err := conn.SetDTR(true); !errors.Is(err, usb.ErrGone) {
			t.Errorf("SetDTR() error = %v, want ErrGone", err)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := connect(t, f)
		m.text()
		f.Unplug()
		if _, err := m.arrived(); !errors.Is(err, usb.ErrGone) {
			t.Errorf("the pending Read ended with %v, want ErrGone", err)
		}
	})
}

func TestCableIsPulledAtTheChosenCall(t *testing.T) {
	for calls := range 6 {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			f.UnplugAfter(calls)
			conn, err := f.Host().Open(port)
			results := []error{err}
			if err == nil {
				defer conn.Close()
				_, wrote := conn.Write([]byte("x"))
				_, read := conn.Read(make([]byte, 100))
				results = append(results, wrote, read, conn.SetDTR(false), conn.SetDTR(true))
			}
			for i, err := range results {
				if i < calls && err != nil || i >= calls && !errors.Is(err, usb.ErrGone) {
					t.Errorf("UnplugAfter(%d): call %d returned %v", calls, i+1, err)
				}
			}
		})
	}
}

func TestPortCanBeOpenedAgainAfterReplugging(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		old := connect(t, f)
		old.text()
		f.Unplug()
		f.Plug()
		if !f.PortOpen() {
			t.Error("PortOpen() = false although the dead port was never closed")
		}
		m := connect(t, f)
		m.text()
		old.conn.Close()
		if !f.PortOpen() {
			t.Error("closing the dead port closed the new one")
		}
		m.command("loader info")
	})
}

func TestCallsOnAClosedPortFail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := connect(t, f)
		m.text()
		if err := m.conn.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := m.arrived(); !errors.Is(err, usb.ErrGone) {
			t.Errorf("the pending Read ended with %v, want ErrGone", err)
		}
		if n, err := m.conn.Write([]byte("x")); n != 0 || !errors.Is(err, usb.ErrGone) {
			t.Errorf("Write() = %d, %v, want ErrGone", n, err)
		}
		f.Unplug() // must not matter to a port that is closed already
		if err := m.conn.SetDTR(true); !errors.Is(err, usb.ErrGone) {
			t.Errorf("SetDTR() error = %v, want ErrGone", err)
		}
		if err := m.conn.Close(); err != nil {
			t.Errorf("second Close() error = %v", err)
		}
	})
}

func TestClosedPortGivesNoOldData(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, err := New().Host().Open(port)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second) // the banner has arrived and is not read yet
		conn.Close()
		if n, err := conn.Read(make([]byte, 100)); n != 0 || !errors.Is(err, usb.ErrGone) {
			t.Errorf("Read() = %d, %v, want ErrGone and no old data", n, err)
		}
	})
}

func TestPINLockHidesThePortUntilUnlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := connect(t, f)
		m.text()
		f.LockWithPIN()
		if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 0 {
			t.Errorf("locked: Find() = %v, %v, want nothing", ports, err)
		}
		if _, err := f.Host().Open(port); !errors.Is(err, usb.ErrGone) {
			t.Errorf("locked: Open() error = %v, want ErrGone", err)
		}
		if _, err := m.arrived(); !errors.Is(err, usb.ErrGone) {
			t.Errorf("locked: the pending Read ended with %v, want ErrGone", err)
		}
		f.UnlockPIN()
		connect(t, f).text()
	})
}

func TestPINLockDuringASessionLeavesASilentPort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openStream(t, f)
		f.UnlockPIN() // changes nothing, because it is not locked
		m.request(ping(1, "a"))
		m.expect(pong(1, "a"))
		silent := func(when string) {
			t.Helper()
			m.quiet(time.Hour)
			if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 1 {
				t.Errorf("%s: Find() = %v, %v, want the port", when, ports, err)
			}
		}
		f.LockWithPIN()
		m.request(ping(1, "a"))
		silent("locked")
		m.toggleDTR()
		silent("after a reset")
		m.conn.Close()
		m = connect(t, f)
		silent("opened again")
		f.UnlockPIN()
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("unlocked: got %q, want the banner", got)
		}
		f.LockWithPIN() // without a session, but the port has stayed once
		silent("locked again")
	})
}

func TestAppThatTakesUSBHidesThePortWhileOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote", TakesUSB: true}})
		m := connect(t, f)
		m.text()
		f.OpenApp("Remote")
		if _, err := m.arrived(); !errors.Is(err, usb.ErrGone) {
			t.Errorf("the pending Read ended with %v, want ErrGone", err)
		}
		if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 0 {
			t.Errorf("app open: Find() = %v, %v, want nothing", ports, err)
		}
		f.ExitApp()
		if got := f.OpenAppName(); got != "" {
			t.Errorf("OpenAppName() = %q after ExitApp", got)
		}
		connect(t, f).text()
	})
}

func TestPortMovesAtMost64BytesPerCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, err := New().Host().Open(port)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if n, err := conn.Read(make([]byte, 1000)); n != 64 || err != nil {
			t.Errorf("Read() = %d, %v, want 64 of the 950 bytes that wait", n, err)
		}
		if n, err := conn.Read(make([]byte, 10)); n != 10 || err != nil {
			t.Errorf("Read() into 10 bytes = %d, %v, want 10", n, err)
		}
		if n, err := conn.Write(make([]byte, 100)); n != 64 || err != nil {
			t.Errorf("Write() = %d, %v, want 64 of the 100 bytes", n, err)
		}
	})
}

// A session keeps the USB connection as it is. These two show only an error then.
func TestBadUSBAndU2FTakeThePortOnlyWithoutASession(t *testing.T) {
	for _, app := range []string{"/ext/apps/USB/bad_usb.fap", "/ext/apps/USB/u2f.fap"} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			ports := func(when string, want int) {
				t.Helper()
				if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != want {
					t.Errorf("%s, %s: Find() = %v, %v, want %d ports", app, when, ports, err, want)
				}
			}
			m := openSession(t, f)
			m.do(start(1, app))
			time.Sleep(time.Second)
			ports("started by the Mac", 1)
			m.toggleDTR()
			m.text()
			ports("after the session", 1) // it shows its error and does not try again
			f.ExitApp()
			f.OpenApp(app)
			ports("opened without a session", 0)
		})
	}
}

// Automatic reconnecting to a Flipper that is stuck ends like this.
func TestTooManyChangesOfDTRCrashABusyFlipper(t *testing.T) {
	for name, stuck := range map[string]func(t *testing.T, f *Flipper) (m *mac, changes int){
		"it hangs from the start": func(t *testing.T, f *Flipper) (*mac, int) {
			f.SetSilent(true)
			return connect(t, f), 1
		},
		"an app loads": func(t *testing.T, f *Flipper) (*mac, int) {
			f.SetApps([]App{{Path: "/ext/apps/Games/big.fap", Name: "Big", StartTakes: time.Hour}})
			m := openSession(t, f)
			m.request(start(1, "/ext/apps/Games/big.fap"))
			return m, 0
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			m, changes := stuck(t, f)
			ready := true
			change := func() {
				ready = !ready
				if err := m.conn.SetDTR(ready); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			for range 9 - changes { // it deals with one, and 8 can wait
				change()
			}
			if f.Crashed() {
				t.Errorf("%s: Crashed() = true although all changes had room", name)
			}
			change()
			if _, err := m.arrived(); !f.Crashed() || !errors.Is(err, usb.ErrGone) {
				t.Errorf("%s: Crashed() = %t, read error %v, want a crash and ErrGone", name, f.Crashed(), err)
			}
			if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 0 {
				t.Errorf("%s: after the crash Find() = %v, %v, want nothing", name, ports, err)
			}
		})
	}
}

func TestAppsAreOpenedByNameOrPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, c := range []struct {
			name, want string
			ports      int
		}{
			{"Remote", "Remote", 0}, // two apps have this name: this is the one for USB
			{"/ext/apps/Bluetooth/hid_ble.fap", "Remote", 1},
			{"Passport", "Passport", 1}, // part of the firmware, not on the SD card
		} {
			f := New()
			f.OpenApp(c.name)
			ports, err := f.Host().Find(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got := f.OpenAppName(); got != c.want || len(ports) != c.ports {
				t.Errorf("OpenApp(%q): %q is open and there are %d ports, want %q and %d", c.name, got, len(ports), c.want, c.ports)
			}
		}
	})
}

// On a real Mac lsof complains about a port that is not there. A program must
// not take that for a port that another program holds, or for a free one.
func TestNobodyKnowsTheHoldersOfAPortThatIsNotThere(t *testing.T) {
	f := New()
	f.SetHolders(usb.Holder{PID: 4242, Name: "screen"})
	other := usb.Port{Path: "/dev/cu.usbmodemflip_Testname2", Name: "Testname"}
	if holders, err := f.Host().Holders(t.Context(), other); err == nil || len(holders) != 0 {
		t.Errorf("another port: Holders() = %v, %v, want only an error", holders, err)
	}
	f.Unplug()
	if holders, err := f.Host().Holders(t.Context(), port); err == nil || len(holders) != 0 {
		t.Errorf("unplugged: Holders() = %v, %v, want only an error", holders, err)
	}
}

func TestFlipperKeepsItsOwnLists(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		apps := []App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"}}
		f.SetApps(apps)
		apps[0].Name = "changed"
		f.OpenApp("/ext/apps/NFC/nfc.fap")
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q after the caller changed its own list", got)
		}

		holders := []usb.Holder{{PID: 4242, Name: "screen"}}
		f.SetHolders(holders...)
		holders[0].Name = "changed"
		got, err := f.Host().Holders(t.Context(), port)
		if err != nil || got[0].Name != "screen" {
			t.Fatalf("Holders() = %v, %v after the caller changed its own list", got, err)
		}
		got[0].Name = "changed"
		if got, err := f.Host().Holders(t.Context(), port); err != nil || got[0].Name != "screen" {
			t.Errorf("Holders() = %v, %v after the caller changed the last answer", got, err)
		}
		f.SetHolders()

		m := openSession(t, f)
		m.do(event(1, up, press))
		m.request(start(2, "/ext/apps/NFC/nfc.fap"))
		m.expect(answered(2, flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED))
		f.KeyEvents()[0].Key = down
		f.Started()[0] = "changed"
		if key, path := f.KeyEvents()[0].Key, f.Started()[0]; key != up || path != "/ext/apps/NFC/nfc.fap" {
			t.Errorf("KeyEvents() has %v and Started() %q after the caller changed the last answer", key, path)
		}
	})
}
