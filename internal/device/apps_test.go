package device

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"flippermanager/internal/session"
)

func TestUnknownAppIsNamedAfterItsFile(t *testing.T) {
	for file, want := range map[string]string{
		"flappy_bird.fap":    "Flappy bird",
		"2048.fap":           "2048",
		"NFC_magic.fap":      "NFC magic",
		"x.fap":              "X",
		"nfc.fap":            "Nfc", // the shipped one is in another folder
		"a.b.fap.fap":        "A.b.fap",
		"my app.fap":         "My app",
		"élan_vital.fap":     "Élan vital",
		"e\u0301lan.fap":     "E\u0301lan", // the same letter, written the way macOS does
		"_private_thing.fap": "Private thing",
		"___.fap":            "___.fap", // without the extension nothing is left to read
	} {
		got := appList(map[string][]session.Entry{"Games": {{Name: file}}})
		if want := []App{{Path: "/ext/apps/Games/" + file, Name: want, Category: "Games"}}; !slices.Equal(got, want) {
			t.Errorf("%q is listed as %+v, want %+v", file, got, want)
		}
	}
}

func TestOnlyAppFilesAreListed(t *testing.T) {
	got := appList(map[string][]session.Entry{
		"Games": {
			{Name: "._snake.fap"}, {Name: ".fap"}, {Name: ".hidden.fap"}, // macOS leaves such files
			{Name: "load.js"}, {Name: "snake.fap.bak"}, {Name: "snakefap"}, {Name: "fap"}, {Name: ""},
			{Name: "old.fap", Dir: true},
			{Name: "snake.fap"},
		},
		"Scripts": {{Name: "load.js"}},
		"Empty":   {},
	})
	if want := []App{{Path: "/ext/apps/Games/snake.fap", Name: "Snake", Category: "Games"}}; !slices.Equal(got, want) {
		t.Errorf("listed %+v, want only snake.fap", got)
	}
}

// This project's own app lends the SD card to the Mac. A card that was in a Mac
// may hold a copy of the file's details next to it.
func TestSDCardReaderIsKnown(t *testing.T) {
	got := appList(map[string][]session.Entry{"USB": {{Name: "._sd_card_reader.fap"}, {Name: "sd_card_reader.fap"}}})
	want := []App{{Path: "/ext/apps/USB/sd_card_reader.fap", Name: "SD Card Reader", Category: "USB", TakesUSB: true, Lends: true}}
	if !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}

// While it is open, the Flipper calls it by the name in the app itself.
func TestSignalScannerIsKnown(t *testing.T) {
	got := appList(map[string][]session.Entry{"Sub-GHz": {{Name: "signal_scanner.fap"}}})
	want := []App{{Path: "/ext/apps/Sub-GHz/signal_scanner.fap", Name: "Signal Scanner", Category: "Sub-GHz"}}
	if !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}

// Opened from the list, Set My Watch would get no time.
func TestSetMyWatchIsKnown(t *testing.T) {
	got := appList(map[string][]session.Entry{"Tools": {{Name: "set_my_watch.fap"}}})
	want := []App{{Path: "/ext/apps/Tools/set_my_watch.fap", Name: "Set My Watch", Category: "Tools"}}
	if !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}

func TestAppsAreSortedByCategoryThenName(t *testing.T) {
	folders := map[string][]session.Entry{
		"Sub-GHz":  {{Name: "a.fap"}},
		"iButton":  {{Name: "z.fap"}, {Name: "B.fap"}, {Name: "a.fap"}},
		"Infrared": {{Name: "NFC_tools.fap"}, {Name: "nfc_magic.fap"}}, // NFC tools, Nfc magic
		"GPIO":     {{Name: "same name.fap"}, {Name: "same_name.fap"}, {Name: "Same_name.fap"}},
	}
	want := []string{
		"/ext/apps/GPIO/Same_name.fap", // three equal names, so the path decides
		"/ext/apps/GPIO/same name.fap",
		"/ext/apps/GPIO/same_name.fap",
		"/ext/apps/iButton/a.fap",
		"/ext/apps/iButton/B.fap",
		"/ext/apps/iButton/z.fap",
		"/ext/apps/Infrared/nfc_magic.fap",
		"/ext/apps/Infrared/NFC_tools.fap",
		"/ext/apps/Sub-GHz/a.fap",
	}
	for range 20 { // the folders come in a random order
		var got []string
		for _, app := range appList(folders) {
			got = append(got, app.Path)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("listed\n\t%s\nwant\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
		}
	}
}

// The made-up Flipper has the apps of firmware 1.5.1 on its card, and a folder
// with nothing but scripts.
func TestShippedApps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, running := connect(t, New(nil))
		list := func(dir string) []session.Entry {
			entries, err := running.List(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			return entries
		}
		folders := make(map[string][]session.Entry)
		for _, folder := range list("/ext/apps") {
			folders[folder.Name] = list("/ext/apps/" + folder.Name)
		}
		const needsUSB = "Needs the USB connection. Use it on the Flipper with the manager stopped."
		want := []App{
			{Path: "/ext/apps/Bluetooth/hid_ble.fap", Name: "Remote (Bluetooth)", Category: "Bluetooth"},
			{Path: "/ext/apps/Games/snake_game.fap", Name: "Snake Game", Category: "Games"},
			{Path: "/ext/apps/GPIO/gpio.fap", Name: "GPIO", Category: "GPIO", Hint: "Its USB-UART bridge only works with the manager stopped."},
			{Path: "/ext/apps/iButton/ibutton.fap", Name: "iButton", Category: "iButton"},
			{Path: "/ext/apps/Infrared/infrared.fap", Name: "Infrared", Category: "Infrared"},
			{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", Category: "NFC"},
			{Path: "/ext/apps/RFID/lfrfid.fap", Name: "125 kHz RFID", Category: "RFID"},
			{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", Category: "Sub-GHz"},
			{Path: "/ext/apps/USB/bad_usb.fap", Name: "Bad USB", Category: "USB", Unavailable: needsUSB},
			{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote (USB)", Category: "USB", Hint: "Disconnects the manager while it is open.", TakesUSB: true},
			{Path: "/ext/apps/USB/u2f.fap", Name: "U2F", Category: "USB", Unavailable: needsUSB},
		}
		got := appList(folders)
		if len(got) != len(want) {
			t.Fatalf("listed %d apps, want %d: %+v", len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("listed %+v, want %+v", got[i], want[i])
			}
		}
	})
}

func TestNameOfTheOpenApp(t *testing.T) {
	for loaderName, want := range map[string]string{
		"Remote":       "Remote (Bluetooth)", // the USB one would have taken the port away
		"125 kHz RFID": "125 kHz RFID",
		"About":        "About", // a part of the firmware
		"remote":       "remote",
		"":             "", // the Flipper does not say
	} {
		if got := shownName(loaderName); got != want {
			t.Errorf("shownName(%q) = %q, want %q", loaderName, got, want)
		}
	}
}

func TestOpenAppIsTheChosenOne(t *testing.T) {
	for _, test := range []struct {
		path       string
		loaderName string
		want       bool
	}{
		{"NFC/nfc.fap", "NFC", true},
		{"NFC/nfc.fap", "Sub-GHz", false},
		{"NFC/nfc.fap", "", false}, // the Flipper does not say
		{"Bluetooth/hid_ble.fap", "Remote", true},
		{"USB/hid_usb.fap", "Remote", false},
		{"Tools/remote.fap", "Remote", false},
		{"Games/flappy_bird.fap", "Flappy Bird", true}, // the list shows Flappy bird
		{"Games/flappy_bird.fap", "Flappy", false},
	} {
		category, file, _ := strings.Cut(test.path, "/")
		app := appList(map[string][]session.Entry{category: {{Name: file}}})[0]
		if got := app.isOpen(test.loaderName); got != test.want {
			t.Errorf("%s isOpen(%q) = %t, want %t", test.path, test.loaderName, got, test.want)
		}
	}
}
