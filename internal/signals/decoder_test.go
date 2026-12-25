package signals_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"flippermanager/internal/signals"
)

func program(t *testing.T, folder, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, "rtl_433"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestRTL433NamesDevices(t *testing.T) {
	d, err := signals.FindRTL433(t.TempDir()+"/rtl_433", standIn(t))(t.Context())
	if err != nil || d == nil || d.Version() != "1.2" {
		t.Fatalf("found %v, %v", d, err)
	}
	devices := func(text string) []signals.Device {
		r, err := signals.ReadRecording(sub(433920000, am, text))
		if err != nil {
			t.Fatal(err)
		}
		devices, err := d.Devices(t.Context(), r)
		if err != nil {
			t.Errorf("%s: %v", text, err)
		}
		return devices
	}
	want := []signals.Device{{Model: "Thermo-A", Decoder: "Thermo thermometer", Times: 2, Values: []signals.Value{
		{Name: "id", Value: []byte("17")}, {Name: "temperature_C", Value: []byte("21.500")},
	}}}
	if got := devices("5000 -5000"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := devices("5000 -7000"); len(got) != 1 || got[0].Decoder != "Door contact" || got[0].Times != 1 {
		t.Errorf("got %+v", got)
	}
	if got := devices("5000 -8000"); got == nil || len(got) != 0 {
		t.Errorf("got %+v, want nobody", got)
	}
}

// A new installation counts at once, and asking for the version costs time only once.
func TestFindRTL433(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	find := signals.FindRTL433(first+"/rtl_433", second+"/rtl_433")
	version := func() string {
		d, err := find(t.Context())
		if err != nil {
			return err.Error()
		}
		if d == nil {
			return "none"
		}
		return d.Version()
	}
	mustBe := func(want string) {
		t.Helper()
		if got := version(); !strings.Contains(got, want) {
			t.Errorf("found %q, want %q", got, want)
		}
	}
	mustBe("none")
	if err := os.Mkdir(filepath.Join(first, "rtl_433"), 0o700); err != nil {
		t.Fatal(err)
	}
	program(t, second, "echo asked >> "+second+"/log; echo 'rtl_433 version 25.12 (x)'")
	mustBe("25.12")
	mustBe("25.12")
	if log, _ := os.ReadFile(second + "/log"); string(log) != "asked\n" {
		t.Errorf("asked %q, want once", log)
	}
	program(t, second, "echo 'rtl_433 version 26.1 (x)'")
	if err := os.Chtimes(second+"/rtl_433", time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	mustBe("26.1")
	program(t, second, "echo 'something else'")
	if err := os.Chtimes(second+"/rtl_433", time.Now(), time.Now().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	mustBe("doesn't say its version")
	program(t, second, "echo 'no library'; exit 1")
	mustBe("no library")
	if err := os.Chmod(second+"/rtl_433", 0o600); err != nil {
		t.Fatal(err)
	}
	mustBe("none")
}

// A program that Finder starts doesn't have Homebrew's folders in its path. And a
// folder that depends on where the manager runs is no place to take a program from.
func TestPrograms(t *testing.T) {
	t.Setenv("PATH", "/a::.:b:/c")
	want := []string{"/a/rtl_433", "/c/rtl_433", "/opt/homebrew/bin/rtl_433", "/usr/local/bin/rtl_433"}
	if got := signals.Programs(); !reflect.DeepEqual(got, want) {
		t.Errorf("Programs = %q, want %q", got, want)
	}
}
