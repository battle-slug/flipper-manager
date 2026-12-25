package signals_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"flippermanager/internal/signals"
)

const (
	stopsHeader   = "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file\n"
	minutesHeader = "time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915\n"
)

// sub is the text of a recording. All recordings here are made up.
func sub(frequency int, preset string, lines ...string) string {
	text := "Filetype: " + "Flipper SubGhz RAW File\nVersion: 1\n" +
		fmt.Sprintf("Frequency: %d\nPreset: %s\nProtocol: RAW\n", frequency, preset)
	for _, line := range lines {
		text += "RAW_Data: " + line + "\n"
	}
	return text
}

const (
	am = "FuriHalSubGhzPresetOok650Async"
	fm = "FuriHalSubGhzPreset2FSKDev476Async"
)

func TestReadRecording(t *testing.T) {
	got, err := signals.ReadRecording(sub(433920000, am, "500 -1000 65535", "-4000 20"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Frequency != 433920000 || got.FM || !slices.Equal(got.Lengths, []int{500, -1000, 65535, -4000, 20}) {
		t.Errorf("read %+v", got)
	}
	got, err = signals.ReadRecording(sub(868350000, fm, "58 -116"))
	if err != nil || !got.FM || got.Frequency != 868350000 {
		t.Errorf("read %+v, %v", got, err)
	}
}

func TestReadRecordingRefuses(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("65535 -65535 ", 80))
	for name, text := range map[string]string{
		"nothing":             "",
		"another file":        "Filetype: Flipper something else\n",
		"no frequency":        strings.Replace(sub(1, am, "1 -1"), "Frequency: 1\n", "", 1),
		"no number":           strings.Replace(sub(1, am, "1 -1"), "Frequency: 1\n", "Frequency: x\n", 1),
		"another setting":     sub(433920000, "FuriHalSubGhzPresetCustom", "500 -500"),
		"no lengths":          sub(433920000, am),
		"a word":              sub(433920000, am, "500 -500 x"),
		"a length of 0":       sub(433920000, am, "500 0"),
		"a length too long":   sub(433920000, am, "65536 -5"),
		"more than 10 s":      sub(433920000, am, long),
		"a line of no fields": sub(433920000, am, "500 -500") + "what is this\n",
	} {
		if got, err := signals.ReadRecording(text); err == nil {
			t.Errorf("%s: read %+v", name, got)
		}
	}
}

// received is what a receiver makes of the samples: how long there was a signal
// and none in turns or, for FM, a higher and a lower frequency.
func received(samples []byte, fm bool) (lengths []int) {
	const quiet, low, high = 0, 1, 2
	var lastI, lastQ float64
	last, count := quiet, 0
	flush := func() {
		if last == high {
			lengths = append(lengths, count*4)
		} else {
			lengths = append(lengths, -count*4)
		}
	}
	for ; len(samples) > 0; samples = samples[4:] {
		i := float64(int16(binary.LittleEndian.Uint16(samples)))
		q := float64(int16(binary.LittleEndian.Uint16(samples[2:])))
		state := quiet
		if math.Hypot(i, q) > 4500 {
			state = high
			// The first sample after a silence has no other to be compared with.
			if fm && last != quiet && lastI*q-lastQ*i < 0 {
				state = low
			}
		}
		lastI, lastQ = i, q
		if state != last {
			flush()
			last, count = state, 0
		}
		count++
	}
	flush()
	return lengths
}

func TestSamples(t *testing.T) {
	for _, test := range []struct {
		recording signals.Recording
		want      []int // the silence around it is 20 and 30 ms long
	}{
		{signals.Recording{Lengths: []int{500, -1000, 40, -9000, 700}}, []int{-20000, 500, -1000, 40, -9000, 700, -30000}},
		{
			// In FM, off is the lower frequency, and a long off is no signal at all.
			signals.Recording{FM: true, Lengths: []int{58, -58, 116, -58, 58, -9000, 116, -58}},
			[]int{-20000, 58, -58, 116, -58, 58, -9000, 116, -58, -30000},
		},
	} {
		got := received(test.recording.Samples(), test.recording.FM)
		if len(got) != len(test.want) {
			t.Fatalf("received %v, want %v", got, test.want)
		}
		for i := range got {
			if off := got[i] - test.want[i]; off < -8 || off > 8 {
				t.Errorf("length %d is %d us, want %d", i, got[i], test.want[i])
			}
		}
	}
}

// The app and this package must mean the same by each column.
func TestTheAppWritesTheseHeaders(t *testing.T) {
	source, err := os.ReadFile("../../flipper-apps/signal_scanner/core/report.c")
	if err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{stopsHeader, minutesHeader} {
		joined := strings.NewReplacer("\"\n", "", "    \"", "").Replace(string(source))
		if !strings.Contains(joined, strings.TrimSpace(header)) {
			t.Errorf("report.c doesn't have %q", header)
		}
	}
}

// standIn writes a program that takes rtl_433's place. It says who sent a
// recording by its length in ms: 1,000 bytes each, after 50 ms of silence.
func standIn(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rtl_433")
	script := `#!/bin/sh
[ "$*" = "-c /dev/null -r cs16:- -s 250000 -F json" ] || { echo "asked for $*" >&2; exit 3; }
case $(($(wc -c) / 1000 - 50)) in
10) echo '{"time":"@0.02s","model":"Thermo-A","id":17,"temperature_C":21.5}'
    echo '{"time":"@0.03s","model":"Thermo-A","id":17,"temperature_C":21.5}' ;;
11) echo '{"time":"@0.02s","model":"Thermo-A","id":"0x99"}' ;;
12) echo '{"time":"@0.02s","model":"Door-B"}' ;;
13) echo '{"enabled":3}'; echo 'a line of something else' ;;
14) echo '{"model":' ;;
15) echo 'out of memory' >&2; exit 1 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// folder writes the files of one start of the app.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "2026-12-25_104207")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func evening() map[string]string {
	return map[string]string{
		"stops.csv": stopsHeader +
			"10:42:08,1521,433.92,AM,-59,-99,240,65,285,00001.sub\n" +
			"10:43:09,62000,433.92,AM,-61,-99,250,65,285,00002.sub\n" +
			"10:43:10,63000,433.92,AM,-88,-99,12,0,0,\n" +
			"10:44:08,121000,433.92,AM,-71,-99,240,65,285,00003.sub\n" +
			"10:45:08,181000,868.35,FM,-80,-101,300,65,400,00004.sub\n" +
			"10:46:08,241000,315.00,AM,-75,-101,100,65,80,00005.sub\n" +
			"10:47:08,301000,315.00,AM,-65,-101,100,65,80,00006.sub\n" +
			"10:48:08,361000,315.00,AM,-85,-101,588,65,80,00007.sub\n" +
			"10:49:08,42", // the battery was empty
		"minutes.csv": minutesHeader +
			"10:43:07,60000,4900,240,850,1,0,62500,60000,-99,-99,-99,-99,-101,-101\n" +
			"10:52:07,600000,49500,6000,861,7,2,61000,51200,-101,-99,-99,-99,-101,-101\n",
		"00001.sub": sub(433920000, am, "5000 -5000"),
		"00002.sub": sub(433920000, am, "5000 -5000"),
		"00003.sub": sub(433920000, am, "5000 -6000"),
		"00004.sub": sub(868350000, fm, "4000 -4000 4000"),
		"00005.sub": sub(315000000, am, "5000 -8000"),
		"00006.sub": sub(315000000, am, "5000 -8000"),
		"00007.sub": "",
		"00008.sub": sub(868350000, fm, "4000 -4000 4000"), // its stop is lost
		"notes.txt": "not from the app",
	}
}

func TestLook(t *testing.T) {
	scan, err := signals.Look(context.Background(), folder(t, evening()), standIn(t))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	scan.Print(&out)
	want := `2026-12-25_104207: 10 min, 8 stops, 6 recordings

    Band  Stops  Recordings  Named  Unknown
  315.00      3           2      0        2
  433.92      4           3      3        0
  868.35      1           1      1        0
Not whole: 00007.sub
Not in stops.csv: 00008.sub

Named by rtl_433
    Band  Recordings  Devices  Model
  433.92           3        2  Thermo-A
  868.35           1        1  Door-B

Unknown, the strongest first
  315.00  00006.sub -65 dBm, 00005.sub -75 dBm

For the plan
  A round             12.0 ms  at most 15
  Stops                1.0 %   of the time
  ... for nothing      0.1 %   under 10
  Longest tuning      0.86 ms
  Lost recordings        2
  Lowest free memory    50 KB  at least 24
`
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestLookWithoutAnything(t *testing.T) {
	scan, err := signals.Look(context.Background(), folder(t, map[string]string{
		"stops.csv":   stopsHeader,
		"minutes.csv": minutesHeader,
	}), standIn(t))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	scan.Print(&out)
	if want := "2026-12-25_104207: 0 stops, 0 recordings\n"; !strings.HasPrefix(out.String(), want) || strings.Contains(out.String(), "NaN") {
		t.Errorf("printed %q", out.String())
	}
}

func TestOnlyTheStrongestFiveUnknownAreListed(t *testing.T) {
	files := map[string]string{
		"stops.csv":   stopsHeader,
		"minutes.csv": minutesHeader + "22:13:07,41460000,3400000,6000,861,7,2,61000,51200,-101,-99,-99,-99,-101,-101\n",
	}
	for i := range 7 {
		name := fmt.Sprintf("%05d.sub", i+1)
		files["stops.csv"] += fmt.Sprintf("10:42:08,%d,345.00,AM,%d,-99,240,65,285,%s\n", 1000*i, -90+i, name)
		files[name] = sub(345000000, am, "5000 -8000")
	}
	scan, err := signals.Look(context.Background(), folder(t, files), standIn(t))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	scan.Print(&out)
	want := "  345.00  00007.sub -84 dBm, 00006.sub -85 dBm, 00005.sub -86 dBm, 00004.sub -87 dBm, 00003.sub -88 dBm, and 2 more\n"
	if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), ": 11 h 31 min, 7 stops") {
		t.Errorf("printed:\n%s", out.String())
	}
}

func TestLookFails(t *testing.T) {
	change := func(name, text string) map[string]string {
		files := evening()
		files[name] = text
		return files
	}
	without := func(name string) map[string]string {
		files := evening()
		delete(files, name)
		return files
	}
	for name, test := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no stops":           {without("stops.csv"), "stops.csv"},
		"no recording":       {without("00002.sub"), "00002.sub"},
		"no minutes":         {without("minutes.csv"), "minutes.csv"},
		"other stops":        {change("stops.csv", "a,b\n1,2\n"), "stops.csv: line 1"},
		"a stop too short":   {change("stops.csv", stopsHeader+"10:42:08,5\n"), "stops.csv: line 2"},
		"a band of no MHz":   {change("stops.csv", stopsHeader+"10:42:08,1,x,AM,-59,-99,240,65,285,\n"), "stops.csv: line 2"},
		"no strength":        {change("stops.csv", stopsHeader+"10:42:08,1,315.00,AM,x,-99,240,65,285,\n"), "stops.csv: line 2"},
		"no length":          {change("stops.csv", stopsHeader+"10:42:08,1,315.00,AM,-59,-99,x,65,285,\n"), "stops.csv: line 2"},
		"minutes of words":   {change("minutes.csv", minutesHeader+"10:43:07,a,b,c,d,e,f,g,h,i,j,k,l,m,n\n"), "minutes.csv: line 2"},
		"an answer cut off":  {change("00001.sub", sub(433920000, am, "7000 -7000")), "00001.sub"},
		"rtl_433 that fails": {change("00001.sub", sub(433920000, am, "7000 -8000")), "out of memory"},
	} {
		_, err := signals.Look(context.Background(), folder(t, test.files), standIn(t))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want %q", name, err, test.want)
		}
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := signals.Look(stopped, folder(t, evening()), standIn(t)); err == nil {
		t.Error("Look went on after it was stopped")
	}
}
