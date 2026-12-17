package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// do types commands and returns what is printed.
func do(fake *fakeflipper.Flipper, commands ...string) string {
	var out strings.Builder
	control(strings.NewReader(strings.Join(commands, "\n")), &out, fake)
	return out.String()
}

func plugged(t *testing.T, fake *fakeflipper.Flipper) bool {
	t.Helper()
	ports, err := fake.Host().Find(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return len(ports) == 1
}

// seen says in a few words what the Mac sees of the Flipper.
func seen(t *testing.T, fake *fakeflipper.Flipper) string {
	t.Helper()
	var seen []string
	host := fake.Host()
	if running, err := host.QFlipperRunning(t.Context()); err != nil {
		t.Fatal(err)
	} else if running {
		seen = append(seen, "qFlipper runs")
	}
	ports, err := host.Find(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) == 0 {
		return strings.Join(append(seen, "no Flipper"), ", ")
	}
	holders, err := host.Holders(t.Context(), ports[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, holder := range holders {
		seen = append(seen, "held by "+holder.Name)
	}
	conn, err := host.Open(ports[0])
	if err != nil {
		return strings.Join(append(seen, "can't open"), ", ")
	}
	stream := usb.NewStream(conn)
	defer stream.Close()
	text, err := console.Open(t.Context(), stream)
	if err != nil {
		return strings.Join(append(seen, "silent"), ", ")
	}
	info, err := text.DeviceInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := text.StartSession(t.Context()); err != nil {
		t.Fatal(err)
	}
	flipper, err := session.Start(t.Context(), stream, func(session.Frame) {})
	if err != nil {
		t.Fatal(err)
	}
	defer flipper.Stop()
	battery, err := flipper.Battery(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen = append(seen, info.Firmware, fmt.Sprintf("%d%% %s", battery.Level, battery.State))
	if locked, err := flipper.Locked(t.Context()); err != nil {
		t.Fatal(err)
	} else if locked {
		seen = append(seen, "locked")
	}
	if _, err := flipper.Storage(t.Context()); errors.Is(err, session.ErrNoCard) {
		seen = append(seen, "no card")
	} else if err != nil {
		t.Fatal(err)
	}
	if name := fake.OpenAppName(); name != "" {
		seen = append(seen, name+" is open")
	}
	return strings.Join(seen, ", ")
}

func TestCommandsChangeTheFlipper(t *testing.T) {
	for _, test := range []struct{ commands, want string }{
		{"", "1.5.1, 80% discharging"},
		{"plug off", "no Flipper"},
		{"plug off/plug", "1.5.1, 80% discharging"},
		{"pin", "no Flipper"},
		{"pin/plug", "no Flipper"}, // only the PIN brings it back
		{"pin/pin off", "1.5.1, 80% discharging"},
		{"lock", "1.5.1, 80% discharging, locked"},
		{"lock/lock off", "1.5.1, 80% discharging"},
		{"card off", "1.5.1, 80% discharging, no card"},
		{"card off/card", "1.5.1, 80% discharging"},
		{"silent", "silent"},
		{"silent/silent off", "1.5.1, 80% discharging"},
		{"qflipper", "qFlipper runs, 1.5.1, 80% discharging"},
		{"qflipper/qflipper off", "1.5.1, 80% discharging"},
		{"open NFC", "1.5.1, 80% discharging, NFC is open"},
		{"open Snake Game", "1.5.1, 80% discharging, Snake Game is open"},
		{"open NFC/exit", "1.5.1, 80% discharging"},
		{"holder Some Program", "held by Some Program, can't open"},
		{"holder Some Program/holder", "1.5.1, 80% discharging"},
		{"battery 15 charging", "1.5.1, 15% charging"},
		{"firmware 1.4.0", "1.4.0, 80% discharging"},
	} {
		t.Run(test.commands, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake := fakeflipper.New()
				do(fake, strings.Split(test.commands, "/")...)
				if got := seen(t, fake); got != test.want {
					t.Errorf("got %q, want %q", got, test.want)
				}
			})
		})
	}
}

func TestUnknownCommandListsTheKnownOnes(t *testing.T) {
	fake := fakeflipper.New()
	got := do(fake, "dance", "plug off")
	if want := "Commands: battery, card, exit, firmware, holder, load, lock, open, pin, plug, qflipper, show, silent\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if plugged(t, fake) {
		t.Error("the next command did nothing")
	}
}

// Browser tests need the time to pull the cable while an app is loading.
func TestLoadSaysHowLongAppsTakeToLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := fakeflipper.New()
		do(fake, "load 3s")
		ports, _ := fake.Host().Find(t.Context())
		conn, err := fake.Host().Open(ports[0])
		if err != nil {
			t.Fatal(err)
		}
		stream := usb.NewStream(conn)
		defer stream.Close()
		text, err := console.Open(t.Context(), stream)
		if err != nil {
			t.Fatal(err)
		}
		if err := text.StartSession(t.Context()); err != nil {
			t.Fatal(err)
		}
		flipper, err := session.Start(t.Context(), stream, func(session.Frame) {})
		if err != nil {
			t.Fatal(err)
		}
		defer flipper.Stop()
		start := time.Now()
		if err := flipper.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap"); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took != 3*time.Second {
			t.Errorf("NFC loaded for %v, want 3s", took)
		}
	})
}

func TestShowTellsWhatTheFlipperReceived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := fakeflipper.New()
		nothing := `{"open":"","started":[],"keys":[],"held":[],"streaming":false}` + "\n"
		if got := do(fake, "show"); got != nothing {
			t.Errorf("at the start: got %s, want %s", got, nothing)
		}
		ports, _ := fake.Host().Find(t.Context())
		conn, err := fake.Host().Open(ports[0])
		if err != nil {
			t.Fatal(err)
		}
		stream := usb.NewStream(conn)
		defer stream.Close()
		text, err := console.Open(t.Context(), stream)
		if err != nil {
			t.Fatal(err)
		}
		if err := text.StartSession(t.Context()); err != nil {
			t.Fatal(err)
		}
		flipper, err := session.Start(t.Context(), stream, func(session.Frame) {})
		if err != nil {
			t.Fatal(err)
		}
		defer flipper.Stop()
		if err := flipper.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap"); err != nil {
			t.Fatal(err)
		}
		if err := flipper.StartScreen(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := flipper.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		want := `{"open":"NFC","started":["/ext/apps/NFC/nfc.fap"],"keys":["OK PRESS"],"held":["OK"],"streaming":true}` + "\n"
		if got := do(fake, "show"); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})
}
