package fakeflipper

import (
	"slices"
	"strings"
	"time"

	"flippermanager/internal/flipperpb"
)

// checkCard reports why nothing at a path can be used, or OK.
func (f *Flipper) checkCard(path string) flipperpb.CommandStatus {
	switch {
	case path != "/ext" && !strings.HasPrefix(path, "/ext/"):
		return flipperpb.CommandStatus_ERROR_STORAGE_INVALID_NAME
	case f.noCard || f.unmounted:
		return flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY
	}
	return flipperpb.CommandStatus_OK
}

// space returns the size of the SD card.
func (f *Flipper) space(path string) []*flipperpb.Main {
	if err := f.checkCard(path); err != 0 {
		return status(err)
	}
	return []*flipperpb.Main{{Content: &flipperpb.Main_StorageInfoResponse{
		StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: 16e9, FreeSpace: 12e9},
	}}}
}

// shippedApps are the apps that come with firmware 1.5.1.
var shippedApps = []App{
	{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz"},
	{Path: "/ext/apps/RFID/lfrfid.fap", Name: "125 kHz RFID"},
	{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", Memory: 106 << 10},
	{Path: "/ext/apps/Infrared/infrared.fap", Name: "Infrared"},
	{Path: "/ext/apps/GPIO/gpio.fap", Name: "GPIO"},
	{Path: "/ext/apps/iButton/ibutton.fap", Name: "iButton"},
	{Path: "/ext/apps/USB/bad_usb.fap", Name: "Bad USB", TakesFreeUSB: true},
	{Path: "/ext/apps/USB/u2f.fap", Name: "U2F", TakesFreeUSB: true},
	{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote", TakesUSB: true},
	{Path: "/ext/apps/Bluetooth/hid_ble.fap", Name: "Remote"},
	{Path: "/ext/apps/Games/snake_game.fap", Name: "Snake Game", Manual: true},
}

// sdCardReader is the SD Card Reader that this project builds. Like the real one,
// it takes about 0.3 seconds to mount the card again. See SetReader.
var sdCardReader = App{Path: "/ext/apps/USB/sd_card_reader.fap", Name: "SD Card Reader", Lends: true, MountTakes: 300 * time.Millisecond}

// setMyWatch is the Set My Watch that this project builds.
var setMyWatch = App{Path: "/ext/apps/Tools/set_my_watch.fap", Name: "Set My Watch"}

// scripts come with the apps. They are no apps themselves.
var scripts = []string{
	"uart_echo.js", "load.js", "console.js", "gpio.js", "interactive.js", "uart_echo_8e1.js",
	"array_buf_test.js", "badusb_demo.js", "math.js", "bad_uart.js", "storage.js", "notify.js",
	"event_loop.js", "delay.js", "path.js", "load_api.js", "stringutils.js", "gui.js",
}

// neverListed reports whether the Flipper leaves out names with this character.
func neverListed(r rune) bool {
	return r < ' ' || r > '~' || strings.ContainsRune(`\<>*|":?`, r)
}

// file is something on the SD card.
type file struct {
	path string
	data string
}

// SetFile puts a file on the SD card, or replaces it. The folders above it need no
// call of their own.
func (f *Flipper) SetFile(path, data string) {
	f.update(func() {
		if i := slices.IndexFunc(f.files, func(old file) bool { return old.path == path }); i >= 0 {
			f.files[i].data = data
		} else {
			f.files = append(f.files, file{path, data})
		}
	})
}

// HoldFile lets an app on the Flipper have this file open, and closes the one
// before. An empty path closes it only.
func (f *Flipper) HoldFile(path string) { f.update(func() { f.held = path }) }

// allFiles returns what is on the SD card: the apps, their scripts, and what
// SetFile has put there.
func (f *Flipper) allFiles() (files []file) {
	some := strings.Repeat("\x00", 4096)
	for _, app := range f.apps {
		files = append(files, file{app.Path, some})
	}
	if len(f.apps) > 0 {
		for _, script := range scripts {
			files = append(files, file{"/ext/apps/Scripts/" + script, some})
		}
	}
	return append(files, f.files...)
}

// list returns what is in a folder, at most 8 entries per message.
func (f *Flipper) list(folder string) (replies []*flipperpb.Main) {
	if err := f.checkCard(folder); err != 0 {
		return status(err)
	}
	exists := folder == "/ext"
	var files []*flipperpb.File
	for _, there := range f.allFiles() {
		rest, inside := strings.CutPrefix(there.path, folder+"/")
		if !inside {
			continue
		}
		exists = true
		file := &flipperpb.File{Name: rest, Size: uint32(len(there.data))}
		if name, _, deeper := strings.Cut(rest, "/"); deeper {
			file = &flipperpb.File{Name: name, Type: flipperpb.File_DIR}
		}
		known := slices.ContainsFunc(files, func(f *flipperpb.File) bool { return f.Name == file.Name })
		if !known && !strings.ContainsFunc(file.Name, neverListed) {
			files = append(files, file)
		}
	}
	if !exists {
		return status(flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST)
	}
	for {
		n := min(len(files), 8)
		replies = append(replies, &flipperpb.Main{Content: &flipperpb.Main_StorageListResponse{
			StorageListResponse: &flipperpb.ListResponse{File: files[:n]},
		}})
		if files = files[n:]; len(files) == 0 {
			return replies
		}
	}
}

// stat returns the size of a file, or that the path is a folder.
func (f *Flipper) stat(path string) []*flipperpb.Main {
	if err := f.checkCard(path); err != 0 {
		return status(err)
	}
	for _, there := range f.allFiles() {
		var found *flipperpb.File
		switch {
		case there.path == path:
			found = &flipperpb.File{Size: uint32(len(there.data))}
		case strings.HasPrefix(there.path, path+"/"):
			found = &flipperpb.File{Type: flipperpb.File_DIR}
		default:
			continue
		}
		return []*flipperpb.Main{{Content: &flipperpb.Main_StorageStatResponse{
			StorageStatResponse: &flipperpb.StatResponse{File: found},
		}}}
	}
	return status(flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST)
}

// read returns what is in a file, 512 bytes per message.
func (f *Flipper) read(path string) (replies []*flipperpb.Main) {
	if err := f.checkCard(path); err != 0 {
		return status(err)
	}
	files := f.allFiles()
	i := slices.IndexFunc(files, func(there file) bool { return there.path == path })
	if i < 0 {
		return status(flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST)
	}
	for data := files[i].data; ; {
		n := min(len(data), 512)
		replies = append(replies, &flipperpb.Main{Content: &flipperpb.Main_StorageReadResponse{
			StorageReadResponse: &flipperpb.ReadResponse{File: &flipperpb.File{Data: []byte(data[:n])}},
		}})
		if data = data[n:]; data == "" {
			return replies
		}
	}
}
