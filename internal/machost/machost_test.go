package machost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go.bug.st/serial/enumerator"

	"flippermanager/internal/usb"
)

// A Flipper and two ports every Mac has, as the enumerator describes them.
var (
	testname = enumerator.PortDetails{
		Name:         "/dev/cu.usbmodemflip_Testname1",
		IsUSB:        true,
		VID:          "0483",
		PID:          "5740",
		SerialNumber: "flip_Testname",
		Manufacturer: "Flipper Devices Inc.",
		Product:      "Flipper Testname",
	}
	bluetooth    = enumerator.PortDetails{Name: "/dev/cu.Bluetooth-Incoming-Port"}
	debugConsole = enumerator.PortDetails{Name: "/dev/cu.debug-console"}
)

// macWithPorts is a Mac with these serial ports.
func macWithPorts(ports ...enumerator.PortDetails) *host {
	return &host{listPorts: func(...func(vid, pid string) bool) ([]*enumerator.PortDetails, error) {
		var list []*enumerator.PortDetails
		for _, port := range ports {
			list = append(list, &port)
		}
		return list, nil
	}}
}

func TestFindReturnsTheFlipper(t *testing.T) {
	got, err := macWithPorts(debugConsole, testname, bluetooth).Find(t.Context())
	want := []usb.Port{{Path: "/dev/cu.usbmodemflip_Testname1", Name: "Testname"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Find = %v, %v, want %v", got, err, want)
	}
}

func TestFindLeavesOutOtherDevices(t *testing.T) {
	otherVendor, otherProduct, otherSerial, notReady := testname, testname, testname, testname
	otherVendor.VID = "0484"
	otherProduct.PID = "5741"
	otherSerial.SerialNumber = "Testname" // many devices use the Flipper's USB chip and its IDs
	notReady.Name = ""                    // the enumerator can be too early for the path
	got, err := macWithPorts(otherVendor, otherProduct, otherSerial, notReady).Find(t.Context())
	if err != nil || len(got) != 0 {
		t.Errorf("Find = %v, %v, want nothing", got, err)
	}
}

func TestFindSortsByPath(t *testing.T) {
	second := testname
	second.Name = "/dev/cu.usbmodemflip_Testname2"
	got, err := macWithPorts(second, testname).Find(t.Context())
	want := []usb.Port{
		{Path: "/dev/cu.usbmodemflip_Testname1", Name: "Testname"},
		{Path: "/dev/cu.usbmodemflip_Testname2", Name: "Testname"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Find = %v, %v, want %v", got, err, want)
	}
}

func TestFindReportsAFailedList(t *testing.T) {
	cause := errors.New("data changed while iterating")
	mac := &host{listPorts: func(...func(vid, pid string) bool) ([]*enumerator.PortDetails, error) {
		return nil, cause
	}}
	if _, err := mac.Find(t.Context()); !errors.Is(err, cause) || !strings.HasPrefix(err.Error(), "machost: ") {
		t.Errorf("Find = %v, want a machost error about %q", err, cause)
	}
}

func TestFindStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := macWithPorts(testname).Find(ctx); err != context.Canceled || got != nil {
		t.Errorf("Find = %v, %v, want nothing and context.Canceled", got, err)
	}
}

// Probing opens USB devices, which can disturb them.
func TestFindNeverProbesDevices(t *testing.T) {
	mac := &host{listPorts: func(probe ...func(vid, pid string) bool) ([]*enumerator.PortDetails, error) {
		if len(probe) > 0 {
			t.Error("Find asked for USB probing")
		}
		return nil, nil
	}}
	if _, err := mac.Find(t.Context()); err != nil {
		t.Error(err)
	}
}

// answer is what one of the Mac's own programs prints.
type answer struct {
	stdout, stderr string
	exit           int
	err            error // the program could not run at all
}

// macWithPrograms is a Mac on which exactly these command lines are run.
func macWithPrograms(t *testing.T, answers map[string]answer) *host {
	asked := make(map[string]bool)
	t.Cleanup(func() {
		for line := range answers {
			if !asked[line] {
				t.Errorf("this was not run: %s", line)
			}
		}
	})
	return &host{run: func(_ context.Context, program string, args ...string) (string, string, int, error) {
		line := program + " " + strings.Join(args, " ")
		a, ok := answers[line]
		if !ok {
			t.Errorf("this should not run: %s", line)
		}
		asked[line] = true
		return a.stdout, a.stderr, a.exit, a.err
	}}
}

var port = usb.Port{Path: "/dev/cu.usbmodemflip_Testname1", Name: "Testname"}

// The Mac has two names for the port, and lsof tells them apart.
const lsof = "/usr/sbin/lsof -w -F p -- /dev/cu.usbmodemflip_Testname1 /dev/tty.usbmodemflip_Testname1"

func TestHoldersNamesTheProgram(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{
		lsof:                            {stdout: "p4711\nf3\n"},
		"/bin/ps -o pid=,comm= -p 4711": {stdout: " 4711 /Applications/picocom\n"},
	})
	got, err := mac.Holders(t.Context(), port)
	want := []usb.Holder{{PID: 4711, Name: "picocom"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Holders = %v, %v, want %v", got, err, want)
	}
}

// lsof exits with 1 when nothing has the file open.
func TestHoldersOfAFreePort(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{lsof: {exit: 1}})
	if got, err := mac.Holders(t.Context(), port); err != nil || len(got) != 0 {
		t.Errorf("Holders = %v, %v, want nobody", got, err)
	}
}

// A failed check must not look like a free port, or the manager would open it.
func TestHoldersReportsAFailedCheck(t *testing.T) {
	const ps = "/bin/ps -o pid=,comm= -p 4711"
	held := answer{stdout: "p4711\nf3\n"}
	for name, answers := range map[string]map[string]answer{
		"lsof does not start":    {lsof: {err: errors.New("no such program")}},
		"lsof complains":         {lsof: {exit: 1, stderr: "lsof: status error on /dev/cu.usbmodemflip_Testname1: No such file or directory\n"}},
		"lsof was killed":        {lsof: {exit: -1}},
		"lsof names a wrong PID": {lsof: {stdout: "p47x11\nf3\n"}},
		"ps does not start":      {lsof: held, ps: {err: errors.New("no such program")}},
		"ps complains":           {lsof: held, ps: {exit: 1, stderr: "ps: Invalid process id: 4711\n"}},
		"ps names a wrong PID":   {lsof: held, ps: {stdout: "47x11 /Applications/picocom\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := macWithPrograms(t, answers).Holders(t.Context(), port)
			if err == nil || !strings.HasPrefix(err.Error(), "machost: ") || got != nil {
				t.Errorf("Holders = %v, %v, want only a machost error", got, err)
			}
			if err != nil && strings.Contains(err.Error(), "Testname") {
				t.Errorf("the error names the Flipper: %v", err)
			}
		})
	}
}

func TestHoldersRefusesImpossibleProcessIDs(t *testing.T) {
	for _, pid := range []string{"-4711", "2147483648"} {
		mac := macWithPrograms(t, map[string]answer{lsof: {stdout: "p" + pid + "\nf3\n"}})
		if got, err := mac.Holders(t.Context(), port); err == nil || !strings.HasPrefix(err.Error(), "machost: ") || got != nil {
			t.Errorf("process %s: Holders = %v, %v, want only a machost error", pid, got, err)
		}
	}
}

// lsof also exits with 1 when only one of the two paths is open.
func TestHoldersOfOnlyOnePath(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{
		lsof:                            {stdout: "p4711\nf3\n", exit: 1},
		"/bin/ps -o pid=,comm= -p 4711": {stdout: " 4711 /Applications/picocom\n"},
	})
	got, err := mac.Holders(t.Context(), port)
	want := []usb.Holder{{PID: 4711, Name: "picocom"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Holders = %v, %v, want %v", got, err, want)
	}
}

func TestHoldersLeavesOutTheManagerItself(t *testing.T) {
	self := fmt.Sprintf("p%d\nf7\n", os.Getpid())
	mac := macWithPrograms(t, map[string]answer{lsof: {stdout: self}})
	if got, err := mac.Holders(t.Context(), port); err != nil || len(got) != 0 {
		t.Errorf("only the manager has the port: Holders = %v, %v, want nobody", got, err)
	}

	mac = macWithPrograms(t, map[string]answer{
		lsof:                            {stdout: self + "p4711\nf3\n"},
		"/bin/ps -o pid=,comm= -p 4711": {stdout: " 4711 /Applications/picocom\n"},
	})
	got, err := mac.Holders(t.Context(), port)
	want := []usb.Holder{{PID: 4711, Name: "picocom"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("another program has it too: Holders = %v, %v, want %v", got, err, want)
	}
}

// People know the app, not the helper inside it. The path stays private
// because it can contain the login name.
func TestHoldersNamesTheAppPeopleKnow(t *testing.T) {
	for program, want := range map[string]string{
		"/Applications/qFlipper.app/Contents/MacOS/qFlipper": "qFlipper",
		"/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/1.2.3/Helpers/Google Chrome Helper (Renderer).app/Contents/MacOS/Google Chrome Helper (Renderer)": "Google Chrome",
		"/Applications/Zoë  Tést.app/Contents/MacOS/zoe": "Zoë  Tést",
		"/Applications/some folder/serial monitor":       "serial monitor",
		"/Applications/not.application/tool":             "tool",
		"screen":                                         "screen",
	} {
		mac := macWithPrograms(t, map[string]answer{
			lsof:                            {stdout: "p4711\nf3\n"},
			"/bin/ps -o pid=,comm= -p 4711": {stdout: " 4711 " + program + "\n"},
		})
		got, err := mac.Holders(t.Context(), port)
		if err != nil || len(got) != 1 || got[0].Name != want {
			t.Errorf("Holders = %v, %v, want the name %q for %s", got, err, want, program)
		}
	}
}

// A program chooses the name ps shows, so it can be anything.
func TestHoldersWithAnOddName(t *testing.T) {
	long := strings.Repeat("é", 101)
	for program, want := range map[string]string{
		"":                        "Another program",
		"/":                       "Another program",
		"/Applications/.app/tool": "tool",
		long:                      long[:2*100],
		"/Applications/" + long + ".app/Contents/MacOS/x": long[:2*100],
	} {
		mac := macWithPrograms(t, map[string]answer{
			lsof:                            {stdout: "p4711\nf3\n"},
			"/bin/ps -o pid=,comm= -p 4711": {stdout: " 4711 " + program + "\n"},
		})
		got, err := mac.Holders(t.Context(), port)
		if err != nil || len(got) != 1 || got[0].Name != want {
			t.Errorf("Holders = %v, %v, want the name %q for %q", got, err, want, program)
		}
	}
}

func TestHoldersLeavesOutProgramsThatHaveEnded(t *testing.T) {
	for name, ps := range map[string]answer{
		"one of two": {stdout: " 4711 /Applications/picocom\n"},
		"all":        {exit: 1},
	} {
		mac := macWithPrograms(t, map[string]answer{
			lsof:                                 {stdout: "p4711\nf3\np4712\nf3\n"},
			"/bin/ps -o pid=,comm= -p 4711,4712": ps,
		})
		var want []usb.Holder
		if ps.stdout != "" {
			want = []usb.Holder{{PID: 4711, Name: "picocom"}}
		}
		if got, err := mac.Holders(t.Context(), port); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s ended: Holders = %v, %v, want %v", name, got, err, want)
		}
	}
}

const pgrep = "/usr/bin/pgrep -x -i qFlipper(-cli)?"

func TestQFlipperRunning(t *testing.T) {
	for _, test := range []struct {
		pgrep answer
		want  bool
	}{
		{answer{stdout: "4711\n"}, true},
		{answer{exit: 1}, false},
	} {
		mac := macWithPrograms(t, map[string]answer{pgrep: test.pgrep})
		if got, err := mac.QFlipperRunning(t.Context()); err != nil || got != test.want {
			t.Errorf("pgrep said %+v: QFlipperRunning = %v, %v, want %v", test.pgrep, got, err, test.want)
		}
	}
}

// The port must stay closed when nobody knows whether qFlipper is open.
func TestQFlipperRunningReportsAFailedCheck(t *testing.T) {
	for name, failure := range map[string]answer{
		"does not start": {err: errors.New("no such program")},
		"wrong usage":    {exit: 2, stderr: "pgrep: illegal option\n"},
		"internal error": {exit: 3},
		"was killed":     {exit: -1},
	} {
		mac := macWithPrograms(t, map[string]answer{pgrep: failure})
		if _, err := mac.QFlipperRunning(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "machost: ") {
			t.Errorf("pgrep %s: QFlipperRunning = %v, want a machost error", name, err)
		}
	}
}

func FuzzHolders(f *testing.F) {
	f.Add("p4711\nf3\np4712\nf5\n", " 4711 /Applications/Testname.app/Contents/MacOS/x\n 4712 screen\n")
	f.Add("p99999\n", "99999 /Applications/.app/")
	f.Add("f3\np", "4711")
	f.Add("p-1\n", "\n")
	f.Fuzz(func(t *testing.T, lsof, ps string) {
		askedPS := false
		mac := &host{run: func(_ context.Context, program string, _ ...string) (string, string, int, error) {
			if program == "/bin/ps" {
				askedPS = true
				return ps, "", 0, nil
			}
			return lsof, "", 0, nil
		}}
		holders, err := mac.Holders(t.Context(), port)
		if err != nil && holders != nil {
			t.Errorf("Holders returned %v together with the error %v", holders, err)
		}
		for line := range strings.SplitSeq(lsof, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "p") && line != fmt.Sprintf("p%d", os.Getpid()) && err == nil && !askedPS {
				t.Errorf("lsof said %q, but Holders says the port is free", line)
			}
		}
		for _, holder := range holders {
			if holder.PID < 0 || holder.Name == "" || strings.Contains(holder.Name, "/") || utf8.RuneCountInString(holder.Name) > 100 {
				t.Errorf("%+v is not fit to be shown", holder)
			}
		}
	})
}
