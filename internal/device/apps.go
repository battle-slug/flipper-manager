package device

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"flippermanager/internal/session"
)

// appsFolder is where the SD card has its apps, in one folder for each category.
const appsFolder = "/ext/apps"

const needsUSB = "Needs the USB connection. Use it on the Flipper with the manager stopped."

// knownApps are the apps that come with the firmware, and this project's own SD
// Card Reader and Set My Watch, by their path below appsFolder. appList fills in
// the rest.
var knownApps = map[string]App{
	"Sub-GHz/subghz.fap":     {Name: "Sub-GHz"},
	"RFID/lfrfid.fap":        {Name: "125 kHz RFID"},
	"NFC/nfc.fap":            {Name: "NFC"},
	"Infrared/infrared.fap":  {Name: "Infrared"},
	"GPIO/gpio.fap":          {Name: "GPIO", Hint: "Its USB-UART bridge only works with the manager stopped."},
	"iButton/ibutton.fap":    {Name: "iButton"},
	"USB/bad_usb.fap":        {Name: "Bad USB", Unavailable: needsUSB},
	"USB/u2f.fap":            {Name: "U2F", Unavailable: needsUSB},
	"USB/hid_usb.fap":        {Name: "Remote (USB)", TakesUSB: true, Hint: "Disconnects the manager while it is open."},
	"Bluetooth/hid_ble.fap":  {Name: "Remote (Bluetooth)"},
	"Games/snake_game.fap":   {Name: "Snake Game"},
	"USB/sd_card_reader.fap": {Name: "SD Card Reader", TakesUSB: true, Lends: true},
	watchFile:                {Name: "Set My Watch", Hint: "Start it with the button above. That gives it the time."},
}

// appList returns the apps in the folders below appsFolder, in the order in which
// people see them. folders holds the files of each folder by its name.
func appList(folders map[string][]session.Entry) []App {
	var apps []App
	for category, files := range folders {
		for _, file := range files {
			// macOS leaves files such as ._nfc.fap next to the real ones.
			if file.Dir || strings.HasPrefix(file.Name, ".") || !strings.HasSuffix(file.Name, ".fap") {
				continue
			}
			path := category + "/" + file.Name
			app, known := knownApps[path]
			if !known {
				app.Name = nameOfFile(file.Name)
			}
			app.Path = appsFolder + "/" + path
			app.Category = category
			apps = append(apps, app)
		}
	}
	slices.SortFunc(apps, func(a, b App) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Category), strings.ToLower(b.Category)),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Path, b.Path), // names are not unique
		)
	})
	return apps
}

// nameOfFile makes a name for people from the file name of an app.
func nameOfFile(file string) string {
	name := strings.TrimSpace(strings.ReplaceAll(strings.TrimSuffix(file, ".fap"), "_", " "))
	if name == "" {
		return file
	}
	first, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(first)) + name[size:]
}

// shownName returns what people see for a name from "loader info". Both remotes
// are called Remote there, but the USB one takes the port away, so nobody could
// ask for its name.
func shownName(loaderName string) string {
	if loaderName == "Remote" {
		return "Remote (Bluetooth)"
	}
	return loaderName
}

// isOpen reports whether a name from "loader info" is the name of this app. Only
// capital letters may differ, because names made from a file have just one.
func (a App) isOpen(loaderName string) bool {
	return strings.EqualFold(a.Name, shownName(loaderName))
}
