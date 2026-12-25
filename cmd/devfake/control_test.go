package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/fakesignals"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/signals"
	"flippermanager/internal/usb"
)

// do types commands and returns what is printed.
func do(fake *fakeflipper.Flipper, commands ...string) string {
	return doAll(fake, new(fakesignals.Decoder), commands...)
}

func doAll(fake *fakeflipper.Flipper, decoder *fakesignals.Decoder, commands ...string) string {
	var out strings.Builder
	control(strings.NewReader(strings.Join(commands, "\n")), &out, fake, decoder)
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
	if want := "Commands: battery, card, eject, evening, exit, firmware, hear, hide, holder, inuse, listen, load, lock, name, open, pin, plug, qflipper, reader, refuse, rtl_433, show, silent, unreadable, watch\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if plugged(t, fake) {
		t.Error("the next command did nothing")
	}
}

// lend starts the SD Card Reader with "lend" and closes the port again. Unless the
// reader refuses, it takes the port.
func lend(t *testing.T, fake *fakeflipper.Flipper) error {
	t.Helper()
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
	err = flipper.StartApp(t.Context(), "/ext/apps/USB/sd_card_reader.fap", "lend")
	time.Sleep(time.Second) // the app sets itself up
	synctest.Wait()
	return err
}

// Browser tests lend the SD card, and eject it as Finder does.
func TestCommandsLendTheSDCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := fakeflipper.New()
		do(fake, "reader", "refuse")
		if err := lend(t, fake); err != nil {
			t.Fatal(err)
		}
		if got, want := seen(t, fake), "1.5.1, 80% discharging, SD Card Reader is open"; got != want {
			t.Errorf("after a refusal: got %q, want %q", got, want)
		}
		do(fake, "exit", "refuse off")
		if err := lend(t, fake); err != nil {
			t.Fatal(err)
		}
		if got, want := seen(t, fake), "no Flipper"; got != want {
			t.Errorf("while lent: got %q, want %q", got, want)
		}
		do(fake, "eject")
		if got, want := seen(t, fake), "1.5.1, 80% discharging, no card, SD Card Reader is open"; got != want {
			t.Errorf("right after the eject: got %q, want %q", got, want)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if got, want := seen(t, fake), "1.5.1, 80% discharging"; got != want {
			t.Errorf("a second after the eject: got %q, want %q", got, want)
		}
		do(fake, "reader off")
		if err := lend(t, fake); !errors.Is(err, session.ErrNotFound) {
			t.Errorf("without the reader the start gave %v, want session.ErrNotFound", err)
		}
	})
}

// Browser tests set the watch, with Set My Watch on the card and without it.
func TestCommandsPutSetMyWatchOnTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := fakeflipper.New()
		for command, want := range map[string]string{"watch": "Set My Watch", "watch off": ""} {
			do(fake, command)
			fake.LoadApp("/ext/apps/Tools/set_my_watch.fap")
			time.Sleep(time.Second)
			if got := fake.OpenAppName(); got != want {
				t.Errorf("after %q the app that opens is %q, want %q", command, got, want)
			}
			fake.ExitApp()
		}
	})
}

// Browser tests need the time to pull the cable while an app is loading.
// Browser tests and checks by hand change what the Mac makes of the lent card.
func TestCommandsChangeWhatTheMacMakesOfTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := fakeflipper.New()
		host := fake.Host()
		shown := func() *usb.Card {
			t.Helper()
			card, err := host.LentCard(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			return card
		}
		do(fake, "reader", "name Zebra 7", "hide")
		if err := lend(t, fake); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second) // the Mac takes a moment to show the card
		if card := shown(); card != nil {
			t.Errorf("hidden, the Mac shows %+v", *card)
		}
		do(fake, "hide off", "unreadable")
		if card := shown(); card == nil || *card != (usb.Card{Disk: "disk4"}) {
			t.Errorf("unreadable, the Mac shows %v, want only the disk", card)
		}
		do(fake, "unreadable off", "inuse")
		want := usb.Card{Disk: "disk4", Volume: "Zebra 7", MountPoint: "/Volumes/Zebra 7"}
		if card := shown(); card == nil || *card != want {
			t.Fatalf("the Mac shows %v, want %+v", card, want)
		}
		if err := host.EjectCard(t.Context(), want); err == nil {
			t.Error("the Mac ejected a card that a program uses")
		}
		do(fake, "inuse off")
		if err := host.OpenCard(t.Context(), want); err != nil {
			t.Fatal(err)
		}
		if err := host.EjectCard(t.Context(), want); err != nil {
			t.Fatal(err)
		}
		if got := do(fake, "show"); !strings.Contains(got, `"opened":["/Volumes/Zebra 7"]`) {
			t.Errorf("show says %s, want the folder that Finder opened", got)
		}
	})
}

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
		if err := flipper.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap", ""); err != nil {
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
		nothing := `{"open":"","started":[],"keys":[],"held":[],"streaming":false,"opened":[]}` + "\n"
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
		if err := flipper.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap", ""); err != nil {
			t.Fatal(err)
		}
		if err := flipper.StartScreen(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := flipper.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		want := `{"open":"NFC","started":["/ext/apps/NFC/nfc.fap"],"keys":["OK PRESS"],"held":["OK"],"streaming":true,"opened":[]}` + "\n"
		if got := do(fake, "show"); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})
}

// recorded says in a few words what a page shows of Signal Scanner's folders: their
// names, and what was heard in them, the newest first.
func recorded(t *testing.T, fake *fakeflipper.Flipper, decoder *fakesignals.Decoder) string {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	service := device.New(fake.Host())
	ended := make(chan struct{})
	go func() { service.Run(ctx); close(ended) }()
	defer func() { stop(); <-ended }()
	defer service.Open().Close() // the Flipper is only asked while a page is open
	time.Sleep(5 * time.Second)
	library := signals.NewLibrary(service, decoder.Find)
	folders, err := library.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, folder := range folders.Folders {
		text := folder.Name
		if folder.Listening {
			text += " listening"
		}
		contents, err := library.Contents(ctx, folder.Name)
		for err == nil && contents.Left > 0 {
			contents, err = library.Contents(ctx, folder.Name)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, signal := range contents.Signals {
			text += " " + signal.Band
			for _, device := range signal.Devices {
				text += "=" + device.Model
			}
		}
		seen = append(seen, text)
	}
	return strings.Join(seen, ", ")
}

func TestCommandsLetSignalScannerListen(t *testing.T) {
	const evening = "2026-12-25_104207 433.92=Nexus-TH 315.00 433.92 915.00 868.35 345.00=Honeywell-Security 433.92 315.00 433.92=Nexus-TH, " +
		"2026-12-24_220000 915.00 315.00"
	for _, test := range []struct{ commands, want string }{
		{"", ""},
		{"evening", evening},
		{"evening/rtl_433 off", strings.NewReplacer("=Nexus-TH", "", "=Honeywell-Security", "").Replace(evening)},
		{"evening/rtl_433 off/rtl_433 on", evening},
		{"evening/listen", "2026-12-25_105230 listening, " + evening},
		{"evening/listen/exit", "2026-12-25_105230, " + evening},
		{"listen/hear thermometer/hear remote/hear door/hear tyre/hear station/hear hiss/hear nothing",
			"2026-01-01_000000 listening 390.00 433.92 915.00 315.00 345.00=Honeywell-Security 433.92 433.92=Nexus-TH"},
		{"listen/rtl_433 off/hear garage", "2026-01-01_000000 listening 433.92=KeeLoq remote"},
		{"hear thermometer", ""}, // nobody listens
		{"listen/hear an elephant", "2026-01-01_000000 listening"},
	} {
		t.Run(test.commands, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake, decoder := fakeflipper.New(), new(fakesignals.Decoder)
				doAll(fake, decoder, strings.Split(test.commands, "/")...)
				if got := recorded(t, fake, decoder); got != test.want {
					t.Errorf("got  %q,\nwant %q", got, test.want)
				}
			})
		})
	}
}
