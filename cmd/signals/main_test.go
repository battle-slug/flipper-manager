package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// start runs the program and returns its exit code and what it printed.
func start(t *testing.T, args ...string) (code int, printed string) {
	t.Helper()
	var out strings.Builder
	code = run(t.Context(), args, &out)
	return code, out.String()
}

// write makes a file with a made-up text.
func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// folder has a start of the app with one made-up recording, and a stand-in for
// rtl_433 that names it.
func folder(t *testing.T) (dir, rtl433 string) {
	t.Helper()
	dir = t.TempDir()
	write(t, filepath.Join(dir, "stops.csv"), "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file\n"+
		"10:42:08,1521,433.92,AM,-59,-99,240,65,285,00001.sub\n", 0o600)
	write(t, filepath.Join(dir, "minutes.csv"),
		"time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915\n", 0o600)
	write(t, filepath.Join(dir, "00001.sub"), "Filetype: "+"Flipper SubGhz RAW File\nVersion: 1\nFrequency: 433920000\n"+
		"Preset: FuriHalSubGhzPresetOok650Async\nProtocol: RAW\nRAW_Data: 500 -1000\n", 0o600)
	rtl433 = filepath.Join(t.TempDir(), "rtl_433")
	write(t, rtl433, "#!/bin/sh\necho 'rtl_433 version 1.2'\necho '{\"model\":\"Made-Up\",\"id\":1}'\n", 0o700)
	return dir, rtl433
}

func TestNames(t *testing.T) {
	dir, rtl433 := folder(t)
	code, printed := start(t, "-rtl_433", rtl433, dir)
	if code != 0 || !strings.Contains(printed, "1 stops, 1 recordings") || !strings.Contains(printed, "Made-Up") {
		t.Errorf("exit code %d, printed:\n%s", code, printed)
	}
}

func TestRefuses(t *testing.T) {
	dir, rtl433 := folder(t)
	broken := filepath.Join(t.TempDir(), "rtl_433")
	write(t, broken, "#!/bin/sh\necho 'no library'; exit 1\n", 0o700)
	for name, test := range map[string]struct {
		args []string
		code int
		want string
	}{
		"no folder":         {nil, 2, "signals [-rtl_433 program] folder"},
		"two folders":       {[]string{dir, dir}, 2, "signals [-rtl_433 program] folder"},
		"another flag":      {[]string{"-x", dir}, 2, "-x"},
		"no such folder":    {[]string{"-rtl_433", rtl433, dir + "/none"}, 1, "no such file"},
		"no rtl_433 at all": {[]string{"-rtl_433", rtl433 + "-none", dir}, 1, "brew install rtl_433"},
		"a broken rtl_433":  {[]string{"-rtl_433", broken, dir}, 1, "no library"},
	} {
		if code, printed := start(t, test.args...); code != test.code || !strings.Contains(printed, test.want) {
			t.Errorf("%s: exit code %d, printed:\n%s", name, code, printed)
		}
	}
}

func TestMainExitsWithTheCode(t *testing.T) {
	args, was := os.Args, exit
	defer func() { os.Args, exit = args, was }()
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"signals"}
	main()
	if code != 2 {
		t.Errorf("exit code %d, want 2", code)
	}
}
