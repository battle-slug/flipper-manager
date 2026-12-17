package fakeflipper

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"

	"google.golang.org/protobuf/proto"
)

func ping(id uint32, data string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_SystemPingRequest{
		SystemPingRequest: &flipperpb.PingRequest{Data: []byte(data)},
	}}
}

func pong(id uint32, data string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_SystemPingResponse{
		SystemPingResponse: &flipperpb.PingResponse{Data: []byte(data)},
	}}
}

func TestPingsAreAnsweredInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(ping(7, "hello"), ping(8, ""), ping(3, "again"))
		m.expect(pong(7, "hello"), pong(8, ""), pong(3, "again"))
	})
}

// answered is a reply that carries nothing but a status.
func answered(id uint32, status flipperpb.CommandStatus) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, CommandStatus: status, Content: &flipperpb.Main_Empty{Empty: &flipperpb.Empty{}}}
}

func TestNonsenseEndsTheSession(t *testing.T) {
	for name, nonsense := range map[string]string{
		"not a message":           "\x03\xff\xff\xff",
		"ping with a broken end":  "\x05\x08\x042\x00\xff",
		"endless length":          "\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff",
		"empty message":           "\x00",
		"message without content": "\x02\x08\x05", // only command_id 5
		"too long":                "\x81\x80\x04", // announces 65537 bytes
	} {
		synctest.Test(t, func(t *testing.T) {
			m := openSession(t, New())
			m.write(nonsense)
			if got, want := m.message(), answered(0, flipperpb.CommandStatus_ERROR_DECODE); !proto.Equal(got, want) {
				t.Fatalf("%s: got %v, want %v", name, got, want)
			}
			m.quiet(time.Minute) // the Flipper notices the end only when more arrives
			m.write("x")
			if got, want := m.text(), "\r\n>: "; got != want {
				t.Errorf("%s: got %q, want %q", name, got, want)
			}
			want := "loader info\r\nNo application is running\r\n\r\n>: "
			if got := m.command("loader info"); got != want {
				t.Errorf("%s: got %q, want %q", name, got, want)
			}
		})
	}
}

func TestStopSessionLeadsBackToTheConsole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(&flipperpb.Main{CommandId: 9, Content: &flipperpb.Main_StopSession{StopSession: &flipperpb.StopSession{}}})
		m.expect(answered(9, flipperpb.CommandStatus_OK))
		m.quiet(time.Minute)
		// The 64 bytes that end the session are lost. The console gets the rest.
		m.write(strings.Repeat("x", 64) + "loader info\r")
		want := "\r\n>: loader info\r\nNo application is running\r\n\r\n>: "
		if got := m.text(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestUnknownRequestIsNotImplemented(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(
			&flipperpb.Main{CommandId: 4, Content: &flipperpb.Main_SystemRebootRequest{SystemRebootRequest: &flipperpb.RebootRequest{}}},
			&flipperpb.Main{CommandId: 5, Content: &flipperpb.Main_Empty{Empty: &flipperpb.Empty{}}},
		)
		m.expect(
			answered(4, flipperpb.CommandStatus_ERROR_NOT_IMPLEMENTED),
			answered(5, flipperpb.CommandStatus_ERROR_NOT_IMPLEMENTED),
		)
	})
}

func TestPingInPartsIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		part := ping(6, "part")
		part.HasNext = true
		m.request(part)
		m.expect(answered(6, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS))
	})
}

func lockStatus(id uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_AppLockStatusRequest{AppLockStatusRequest: &flipperpb.LockStatusRequest{}}}
}

func appOpen(id uint32, open bool) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_AppLockStatusResponse{AppLockStatusResponse: &flipperpb.LockStatusResponse{Locked: open}}}
}

func TestLockStatusTellsWhetherAnAppIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		m.request(lockStatus(2))
		m.expect(appOpen(2, false))
		f.OpenApp("NFC")
		m.request(lockStatus(3))
		m.expect(appOpen(3, true))
	})
}

func TestIsLockedAnswersWithAnErrorWhenNotLocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		ask := &flipperpb.Main{CommandId: 2, Content: &flipperpb.Main_DesktopIsLockedRequest{DesktopIsLockedRequest: &flipperpb.IsLockedRequest{}}}
		m.request(ask)
		m.expect(answered(2, flipperpb.CommandStatus_ERROR))
		f.SetKeypadLock(true)
		m.request(ask)
		m.expect(answered(2, flipperpb.CommandStatus_OK))
		f.SetKeypadLock(false)
		m.request(ask)
		m.expect(answered(2, flipperpb.CommandStatus_ERROR))
	})
}

func start(id uint32, path string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_AppStartRequest{AppStartRequest: &flipperpb.StartRequest{Name: path}}}
}

func TestAppIsStartedByItsPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"}})
		m := openSession(t, f)
		m.request(start(3, "/ext/apps/NFC/nfc.fap"))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q, want NFC", got)
		}
		if got := f.Started(); !slices.Equal(got, []string{"/ext/apps/NFC/nfc.fap"}) {
			t.Errorf("Started() = %q", got)
		}
	})
}

func TestStartingAnAppFails(t *testing.T) {
	for name, c := range map[string]struct {
		path    string
		prepare func(f *Flipper)
		want    flipperpb.CommandStatus
	}{
		"unknown path":        {"/ext/apps/NFC/other.fap", func(f *Flipper) {}, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS},
		"another app is open": {"/ext/apps/NFC/other.fap", func(f *Flipper) { f.OpenApp("NFC") }, flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED},
		"no SD card":          {"/ext/apps/NFC/nfc.fap", func(f *Flipper) { f.SetSDCard(false) }, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS},
		"app does not load":   {"/ext/apps/Games/old.fap", func(f *Flipper) {}, flipperpb.CommandStatus_ERROR_APP_CANT_START},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			f.SetApps([]App{
				{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"},
				{Path: "/ext/apps/Games/old.fap", Name: "Old", StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START},
			})
			c.prepare(f)
			open := f.OpenAppName()
			m := openSession(t, f)
			m.request(start(3, c.path))
			if got, want := m.message(), answered(3, c.want); !proto.Equal(got, want) {
				t.Errorf("%s: got %v, want %v", name, got, want)
			}
			if got := f.OpenAppName(); got != open {
				t.Errorf("%s: OpenAppName() = %q, want still %q", name, got, open)
			}
			if got := f.Started(); !slices.Equal(got, []string{c.path}) {
				t.Errorf("%s: Started() = %q, want the path although it failed", name, got)
			}
		})
	}
}

func TestLoadingAnAppHoldsBackAllReplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", StartTakes: 4 * time.Second}})
		m := openSession(t, f)
		m.request(start(3, "/ext/apps/NFC/nfc.fap"), ping(4, ""))
		m.quiet(4*time.Second - time.Nanosecond)
		if got := f.OpenAppName(); got != "" {
			t.Errorf("while loading: OpenAppName() = %q, want none", got)
		}
		time.Sleep(time.Nanosecond)
		m.expect(answered(3, flipperpb.CommandStatus_OK), pong(4, ""))
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q, want NFC", got)
		}
	})
}

func TestLoadTimeCountsForAllAppsOfOneFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow := New()
		slow.SetLoadTime(4 * time.Second)
		m := openSession(t, slow)
		m.request(start(3, "/ext/apps/NFC/nfc.fap"))
		m.quiet(4*time.Second - time.Nanosecond)
		time.Sleep(time.Nanosecond)
		m.expect(answered(3, flipperpb.CommandStatus_OK))

		m = openSession(t, New())
		m.request(start(3, "/ext/apps/NFC/nfc.fap"))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
	})
}

// The thread that loads an app also answers what others ask about apps.
func TestQuestionsAboutAppsWaitWhileOneFromTheMenuLoads(t *testing.T) {
	for name, c := range map[string]struct{ asked, want *flipperpb.Main }{
		"is one open?": {lockStatus(2), appOpen(2, true)},
		"start one":    {start(2, "/ext/apps/NFC/nfc.fap"), answered(2, flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED)},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			f.SetApps([]App{
				{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", StartTakes: 4 * time.Second},
				{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"},
			})
			m := openSession(t, f)
			m.tap(ok)
			m.tap(ok)
			m.request(ping(1, "a"), c.asked, ping(3, "b"))
			m.expect(pong(1, "a"))
			m.quiet(4*time.Second - time.Nanosecond)
			time.Sleep(time.Nanosecond)
			if got := m.message(); !proto.Equal(got, c.want) {
				t.Errorf("%s got %v, want %v", name, got, c.want)
			}
			m.expect(pong(3, "b")) // it had to wait for its turn
			if got := f.OpenAppName(); got != "Sub-GHz" {
				t.Errorf("%s OpenAppName() = %q, want Sub-GHz", name, got)
			}
		})
	}
}

func TestLoadAppLoadsAsTheMenuDoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetLoadTime(4 * time.Second)
		m := openSession(t, f)
		f.LoadApp("/ext/apps/NFC/nfc.fap")
		m.request(lockStatus(2))
		m.quiet(4*time.Second - time.Nanosecond)
		time.Sleep(time.Nanosecond)
		m.expect(appOpen(2, true))
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q, want NFC", got)
		}
		if got := f.Started(); got != nil {
			t.Errorf("Started() = %q, want nothing, because the Mac asked for nothing", got)
		}
	})
}

func TestHangingUpDoesNotStopAnAppFromLoading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", StartTakes: 4 * time.Second}})
		m := openSession(t, f)
		m.request(start(3, "/ext/apps/NFC/nfc.fap"), ping(4, ""))
		m.quiet(time.Second)
		m.toggleDTR()
		// Three more seconds of loading, then 200 ms for the new console.
		m.quiet(3200*time.Millisecond - time.Nanosecond)
		time.Sleep(time.Nanosecond)
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want only the banner", got)
		}
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q, want NFC", got)
		}
	})
}

func TestRequestsThatHaveArrivedAreCarriedOutAfterTheDTRDrop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{
			{Path: "/ext/apps/Games/old.fap", Name: "Old", StartTakes: time.Second, StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START},
			{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"},
		})
		m := openStream(t, f)
		m.do(event(1, up, press))
		m.request(start(2, "/ext/apps/Games/old.fap"), start(3, "/ext/apps/NFC/nfc.fap"))
		m.toggleDTR()
		m.quiet(time.Second - time.Nanosecond)
		if got := f.HeldKeys(); !slices.Equal(got, []flipperpb.InputKey{up}) || !f.Streaming() {
			t.Errorf("HeldKeys() = %v, Streaming() = %t, want Up and true until the old session has ended", got, f.Streaming())
		}
		m.quiet(200 * time.Millisecond) // for the new console
		time.Sleep(time.Nanosecond)
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want only the banner", got)
		}
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("OpenAppName() = %q, want NFC, because its request had arrived", got)
		}
		if got := f.HeldKeys(); len(got) != 0 || f.Streaming() {
			t.Errorf("HeldKeys() = %v, Streaming() = %t, want none and false after the old session has ended", got, f.Streaming())
		}
	})
}

func TestStartingAnAppThatTakesUSBIsAnsweredBeforeThePortGoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote", TakesUSB: true}})
		m := openSession(t, f)
		m.request(start(3, "/ext/apps/USB/hid_usb.fap"))
		m.expect(answered(3, flipperpb.CommandStatus_OK))
		time.Sleep(time.Second)
		if got, err := m.arrived(); !errors.Is(err, usb.ErrGone) || len(got) > 0 {
			t.Errorf("a second later: got %q, read error %v, want only ErrGone", got, err)
		}
		if ports, err := f.Host().Find(t.Context()); err != nil || len(ports) != 0 {
			t.Errorf("a second later: Find() = %v, %v, want nothing", ports, err)
		}
	})
}

func property(id uint32, key string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_PropertyGetRequest{PropertyGetRequest: &flipperpb.GetRequest{Key: key}}}
}

// values asks for a property and returns "key=value" for each part of the
// reply. It checks that an empty message ends the reply.
func (m *mac) values(key string) (values []string) {
	m.t.Helper()
	m.request(property(5, key))
	for {
		part := m.message()
		if !part.GetHasNext() {
			if want := answered(5, flipperpb.CommandStatus_OK); !proto.Equal(part, want) {
				m.t.Errorf("the reply ends with %v, want %v", part, want)
			}
			return values
		}
		if part.GetCommandId() != 5 || part.GetCommandStatus() != flipperpb.CommandStatus_OK {
			m.t.Errorf("got %v, want command_id 5 and OK", part)
		}
		value := part.GetPropertyGetResponse()
		values = append(values, value.GetKey()+"="+value.GetValue())
	}
}

func TestPowerInfoComesOneValuePerMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got := openSession(t, New()).values("pwrinfo")
		want := []string{
			"format.major=2", "format.minor=1",
			"charge.level=80", "charge.state=discharging", "charge.voltage.limit=4208",
			"battery.voltage=3987", "battery.current=-96", "battery.temp=25", "battery.health=100",
			"capacity.remain=1680", "capacity.full=2100", "capacity.design=2100",
		}
		if !slices.Equal(got, want) {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	})
}

func TestPartOfThePowerInfo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		for key, want := range map[string][]string{
			"pwrinfo.charge.": {"charge.level=80", "charge.state=discharging", "charge.voltage.limit=4208"},
			"pwrinfo.nothing": nil,
		} {
			if got := m.values(key); !slices.Equal(got, want) {
				t.Errorf("%s: got %q, want %q", key, got, want)
			}
		}
	})
}

func TestUnknownPropertyIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(property(5, "weather.today"), property(6, ""))
		m.expect(
			answered(5, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS),
			answered(6, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS),
		)
	})
}

func TestBatteryCanBeChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		f.SetBattery(7, "charging")
		want := []string{"charge.level=7", "charge.state=charging"}
		if got := append(m.values("pwrinfo.charge.level"), m.values("pwrinfo.charge.state")...); !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestPicturesKeepComingWhileAnAppLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", StartTakes: 4 * time.Second}})
		m := openStream(t, f)
		m.tap(flipperpb.InputKey_OK)
		m.request(start(3, "/ext/apps/NFC/nfc.fap"))
		m.quiet(time.Second)
		f.SetKeypadLock(true) // the simplest way to change the picture meanwhile
		if got := m.message(); !proto.Equal(got, frame(recorded(t, "frame_desktop.bin"))) {
			t.Errorf("a second into loading: got %.80v, want the home screen", got)
		}
		m.quiet(3*time.Second - time.Nanosecond)
		time.Sleep(time.Nanosecond)
		m.expect(answered(3, flipperpb.CommandStatus_OK))
	})
}

// Without this a test that sets a broken text would only see a Flipper that
// sends garbage.
func TestTextThatCannotBeSentPanics(t *testing.T) {
	defer func() {
		if got := fmt.Sprint(recover()); !strings.HasPrefix(got, "fakeflipper: ") {
			t.Errorf("encode() panicked with %q, want a message from fakeflipper", got)
		}
	}()
	encode(&flipperpb.Main{Content: &flipperpb.Main_PropertyGetResponse{
		PropertyGetResponse: &flipperpb.GetResponse{Key: "charge.state", Value: "not UTF-8: \xff"},
	}})
}
