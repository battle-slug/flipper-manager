package fakeflipper

import (
	"strings"
	"testing"
	"testing/synctest"

	"flippermanager/internal/flipperpb"
)

func space(id uint32, path string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_StorageInfoRequest{StorageInfoRequest: &flipperpb.InfoRequest{Path: path}}}
}

func TestSDCardSpace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(space(1, "/ext"))
		m.expect(&flipperpb.Main{CommandId: 1, Content: &flipperpb.Main_StorageInfoResponse{
			StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: 16_000_000_000, FreeSpace: 12_000_000_000},
		}})
	})
}

func TestStorageNeedsTheCardAndAPathOnIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		m.request(space(1, "/extra"), space(2, ""))
		m.expect(
			answered(1, flipperpb.CommandStatus_ERROR_STORAGE_INVALID_NAME),
			answered(2, flipperpb.CommandStatus_ERROR_STORAGE_INVALID_NAME),
		)
		f.SetSDCard(false)
		m.request(space(3, "/ext"), space(4, "/extra"))
		m.expect(
			answered(3, flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY),
			answered(4, flipperpb.CommandStatus_ERROR_STORAGE_INVALID_NAME),
		)
	})
}

func list(id uint32, path string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_StorageListRequest{StorageListRequest: &flipperpb.ListRequest{Path: path}}}
}

// listed is one part of the reply to a list request. A name that ends in "/"
// stands for a folder, any other for a file.
func listed(id uint32, more bool, names ...string) *flipperpb.Main {
	var files []*flipperpb.File
	for _, name := range names {
		file := &flipperpb.File{Type: flipperpb.File_FILE, Name: name, Size: 4096}
		if folder, ok := strings.CutSuffix(name, "/"); ok {
			file = &flipperpb.File{Type: flipperpb.File_DIR, Name: folder}
		}
		files = append(files, file)
	}
	return &flipperpb.Main{CommandId: id, HasNext: more, Content: &flipperpb.Main_StorageListResponse{
		StorageListResponse: &flipperpb.ListResponse{File: files},
	}}
}

func TestShippedAppsAreOnTheSDCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		m.request(list(1, "/ext/apps"))
		m.expect(
			listed(1, true, "Sub-GHz/", "RFID/", "NFC/", "Infrared/", "GPIO/", "iButton/", "USB/", "Bluetooth/"),
			listed(1, false, "Games/", "Scripts/"),
		)
		m.request(list(2, "/ext"), list(3, "/ext/apps/USB"), list(4, "/ext/apps/Games"))
		m.expect(
			listed(2, false, "apps/"),
			listed(3, false, "bad_usb.fap", "u2f.fap", "hid_usb.fap"),
			listed(4, false, "snake_game.fap"),
		)
		m.request(list(5, "/ext/apps/Scripts"))
		m.expect(
			listed(5, true, "uart_echo.js", "load.js", "console.js", "gpio.js", "interactive.js", "uart_echo_8e1.js", "array_buf_test.js", "badusb_demo.js"),
			listed(5, true, "math.js", "bad_uart.js", "storage.js", "notify.js", "event_loop.js", "delay.js", "path.js", "load_api.js"),
			listed(5, false, "stringutils.js", "gui.js"),
		)
	})
}

func TestListingAFolderFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		m.request(list(1, "/ext/apps/Tools"), list(2, "/ext/apps/NFC/nfc.fap"), list(3, "/extra"))
		m.expect(
			answered(1, flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST),
			answered(2, flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST),
			answered(3, flipperpb.CommandStatus_ERROR_STORAGE_INVALID_NAME),
		)
		f.SetSDCard(false)
		m.request(list(4, "/ext/apps"))
		m.expect(answered(4, flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY))
	})
}

func TestCardWithoutAppsHasNoAppsFolder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps(nil)
		m := openSession(t, f)
		m.request(list(1, "/ext"), list(2, "/ext/apps"))
		m.expect(
			listed(1, false),
			answered(2, flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST),
		)
	})
}

// The Flipper leaves out names with characters that not every system allows.
func TestSomeNamesAreNeverListed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		var apps []App
		for _, name := range []string{"1", "2", "3", "4", "a:b", "5", "6", "7", "8", "Café", "tab\t"} {
			apps = append(apps, App{Path: "/ext/apps/Games/" + name + ".fap"})
		}
		f.SetApps(append(apps, App{Path: "/ext/apps/Spiele für alle/snake.fap"}, App{Path: "/ext/apps/Tools/what?.fap"}))
		m := openSession(t, f)
		m.request(list(1, "/ext/apps"), list(2, "/ext/apps/Games"), list(3, "/ext/apps/Tools"))
		m.expect(
			listed(1, false, "Games/", "Tools/", "Scripts/"),
			// Exactly 8 are left, so there is no second part.
			listed(2, false, "1.fap", "2.fap", "3.fap", "4.fap", "5.fap", "6.fap", "7.fap", "8.fap"),
			listed(3, false),
		)
	})
}
