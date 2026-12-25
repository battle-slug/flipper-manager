package fakesignals_test

import (
	"context"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"flippermanager/internal/fakesignals"
	"flippermanager/internal/session"
	"flippermanager/internal/signals"
)

// card is an SD card with only these files.
type card map[string]string

func (c card) List(_ context.Context, dir string) (entries []session.Entry, err error) {
	for file := range c {
		folder := path.Dir(file)
		if entry := (session.Entry{Name: path.Base(folder), Dir: true}); path.Dir(folder) == dir && !slices.Contains(entries, entry) {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func (c card) Size(_ context.Context, file string) (int, error) { return len(c[file]), nil }

func (c card) Read(_ context.Context, file string, _ int) ([]byte, error) {
	return []byte(c[file]), nil
}

func (card) Clock(context.Context) (time.Time, error) { return fakesignals.Now, nil }
func (card) AppOpen() bool                            { return true }

func contents(t *testing.T, files map[string]string, find signals.Finder, folder string) signals.Contents {
	t.Helper()
	got, err := signals.NewLibrary(card(files), find).Contents(t.Context(), folder)
	if err != nil || got.Left != 0 || got.Bad != 0 {
		t.Fatalf("%d left, %d bad, %v", got.Left, got.Bad, err)
	}
	return got
}

// The manager must be able to read what the made-up app writes, as it reads what
// the real one does.
func TestEveningCanBeRead(t *testing.T) {
	decoder := new(fakesignals.Decoder)
	list, err := signals.NewLibrary(card(fakesignals.Evening()), decoder.Find).Folders(t.Context())
	if err != nil || len(list.Folders) != 2 || !list.Folders[0].Listening || list.Folders[0].Totals.MS != 600_000 || list.Folders[1].Totals.MS != 28_800_000 {
		t.Fatalf("Folders = %+v, %v", list, err)
	}
	got := contents(t, fakesignals.Evening(), decoder.Find, list.Folders[0].Name)
	var lines []string
	for _, s := range got.Signals {
		line := s.Time + " " + s.Band + " " + s.File + " " + string(s.State)
		if s.Shape != nil {
			line += " " + string(s.Shape.Coding)
		}
		for _, d := range s.Devices {
			line += " " + d.Model
			for _, v := range d.Values {
				line += " " + v.Name + "=" + string(v.Value)
			}
		}
		lines = append(lines, line)
	}
	want := []string{
		"10:51:37 433.92 00007 read pauses Nexus-TH id=165 channel=1 battery_ok=1 temperature_C=21.500 humidity=45",
		"10:50:30 315.00 00006 broken",
		"10:49:07 433.92 00005 read none",
		"10:47:22 915.00 00004 read levels",
		"10:46:50 868.35  ",
		"10:45:13 345.00 00003 read changes Honeywell-Security id=74565 state=\"open\" battery_ok=1",
		"10:44:02 433.92 00002 read pulses",
		"10:43:20 315.00  ",
		"10:42:37 433.92 00001 read pauses Nexus-TH id=165 channel=1 battery_ok=1 temperature_C=-3.500 humidity=80",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if device := got.Signals[0].Devices[0]; device.Times != 12 || !strings.HasPrefix(device.Decoder, "Nexus") {
		t.Errorf("%+v, want it 12 times", device)
	}
}

func TestAStartGrows(t *testing.T) {
	start := fakesignals.NewStart(fakesignals.Now)
	if start.Name() != start.Began().Format("2006-01-02_150405") {
		t.Errorf("the folder of a start at %v is %s", start.Began(), start.Name())
	}
	if got := contents(t, start.Files(), new(fakesignals.Decoder).Find, start.Name()); len(got.Signals) != 0 || got.Totals != nil || !got.Listening {
		t.Errorf("at first: %+v", got)
	}
	start.Hear(70*time.Second, fakesignals.Tyre())
	start.Minute(70 * time.Second)
	got := contents(t, start.Files(), new(fakesignals.Decoder).Find, start.Name())
	if len(got.Signals) != 1 || !got.Signals[0].FM || got.Signals[0].Shape.Coding != signals.InChanges || got.Totals.Saved != 1 {
		t.Errorf("%+v", got)
	}
}

func TestADecoderThatIsMissingOrBroken(t *testing.T) {
	decoder := new(fakesignals.Decoder)
	decoder.Set("off")
	if d, err := decoder.Find(t.Context()); d != nil || err != nil {
		t.Errorf("off: found %v, %v", d, err)
	}
	decoder.Set("broken")
	if d, err := decoder.Find(t.Context()); d != nil || err == nil {
		t.Errorf("broken: found %v, %v", d, err)
	}
	decoder.Set("on")
	if d, err := decoder.Find(t.Context()); err != nil || d.Version() == "" {
		t.Errorf("on: found %v, %v", d, err)
	}
}

// A sender repeats itself, or tests could fail by chance.
func TestTheSameSignalEachTime(t *testing.T) {
	if !reflect.DeepEqual(fakesignals.Evening(), fakesignals.Evening()) {
		t.Error("two evenings differ")
	}
	cold := fakesignals.Thermometer(-0.5, 100)
	devices, err := new(fakesignals.Decoder).Devices(t.Context(), signals.Recording{Frequency: 433920000, Lengths: cold.Lengths})
	if err != nil || len(devices) != 1 || string(devices[0].Values[3].Value) != "-0.500" || string(devices[0].Values[4].Value) != "100" {
		t.Errorf("%+v, %v", devices, err)
	}
}
