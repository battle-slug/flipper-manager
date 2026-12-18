package fakeflipper

import (
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"

	"google.golang.org/protobuf/proto"
)

// loader open takes a name in quotes, or else up to the first space. The line
// break comes at once, the prompt only once the app has loaded.
func TestLoaderOpenStartsAnAppAndAnswersOnceItHasLoaded(t *testing.T) {
	for _, command := range []string{
		`loader open "/ext/apps/NFC/nfc.fap"`,
		"loader open /ext/apps/NFC/nfc.fap",
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", StartTakes: 2 * time.Second}})
			m := connect(t, f)
			m.text()
			m.write(command + "\r")
			time.Sleep(2*time.Second - time.Nanosecond)
			if got, _ := m.arrived(); string(got) != command+"\r\n" {
				t.Errorf("%s: while the app loads got %q, want the command and a line break", command, got)
			}
			time.Sleep(time.Nanosecond)
			if got, want := m.text(), command+"\r\n\r\n>: "; got != want {
				t.Errorf("%s: got %q, want %q", command, got, want)
			}
			if got := f.OpenAppName(); got != "NFC" {
				t.Errorf("%s: OpenAppName() = %q, want NFC", command, got)
			}
			if got := f.Started(); !slices.Equal(got, []string{"/ext/apps/NFC/nfc.fap"}) {
				t.Errorf("%s: Started() = %q, want the path", command, got)
			}
		})
	}
}

// These are the words of firmware 1.5.1.
func TestLoaderOpenSaysWhyAnAppDoesNotStart(t *testing.T) {
	for name, test := range map[string]struct {
		path    string
		prepare func(f *Flipper)
		want    string
	}{
		"unknown path":          {"/ext/apps/NFC/other.fap", func(*Flipper) {}, `Application "/ext/apps/NFC/other.fap" not found`},
		"no SD card":            {"/ext/apps/NFC/nfc.fap", func(f *Flipper) { f.SetSDCard(false) }, `Application "/ext/apps/NFC/nfc.fap" not found`},
		"another app is open":   {"/ext/apps/NFC/nfc.fap", func(f *Flipper) { f.OpenApp("Sub-GHz") }, `Loader is locked, please close the "Sub-GHz" first`},
		"another app is loaded": {"/ext/apps/NFC/nfc.fap", func(f *Flipper) { f.LoadApp("/ext/apps/Sub-GHz/subghz.fap") }, `Loader is locked, please close the "Sub-GHz" first`},
		"broken file":           {"/ext/apps/Games/broken.fap", func(*Flipper) {}, "Preload failed, /ext/apps/Games/broken.fap: Invalid file"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := New()
				f.SetApps([]App{
					{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC"},
					{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", StartTakes: time.Second},
					{Path: "/ext/apps/Games/broken.fap", Name: "Broken", StartError: flipperpb.CommandStatus_ERROR_APP_CANT_START},
				})
				m := connect(t, f)
				m.text()
				test.prepare(f)
				command := `loader open "` + test.path + `"`
				if got, want := m.command(command), command+"\r\n"+test.want+"\r\n\r\n>: "; got != want {
					t.Errorf("got %q, want %q", got, want)
				}
				time.Sleep(time.Minute)
				if got, want := f.OpenAppName(), map[bool]string{true: "Sub-GHz"}[test.want[0] == 'L']; got != want {
					t.Errorf("OpenAppName() = %q, want %q", got, want)
				}
				if got := f.Started(); !slices.Equal(got, []string{test.path}) {
					t.Errorf("Started() = %q, want the path although it failed", got)
				}
			})
		})
	}
}

// NFC of firmware 1.5.1 needs one free block of 106 KB. A session with its screen
// leaves the largest free block 10 KB smaller than the console does.
func TestNFCNeedsOneFreeBlockOf106KB(t *testing.T) {
	const nfc = "/ext/apps/NFC/nfc.fap"
	for _, test := range []struct {
		free                 int
		inSession, inConsole bool
	}{
		{116 << 10, true, true},
		{116<<10 - 1, false, true},
		{106 << 10, false, true},
		{106<<10 - 1, false, false},
	} {
		t.Run(strconv.Itoa(test.free), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := New()
				f.SetLargestBlock(test.free)
				m := openSession(t, f)
				m.request(start(3, nfc))
				want := map[bool]flipperpb.CommandStatus{true: flipperpb.CommandStatus_OK, false: flipperpb.CommandStatus_ERROR_APP_CANT_START}[test.inSession]
				if got := m.message(); !proto.Equal(got, answered(3, want)) {
					t.Errorf("in a session: got %v, want %v", got, want)
				}
				f.ExitApp()
				m.toggleDTR()
				m.text()
				command := `loader open "` + nfc + `"`
				reason := map[bool]string{true: "", false: "Preload failed, " + nfc + ": Not enough memory\r\n"}[test.inConsole]
				if got, want := m.command(command), command+"\r\n"+reason+"\r\n>: "; got != want {
					t.Errorf("in the console: got %q, want %q", got, want)
				}
				if got, want := f.OpenAppName(), map[bool]string{true: "NFC"}[test.inConsole]; got != want {
					t.Errorf("OpenAppName() = %q, want %q", got, want)
				}
			})
		})
	}
}
