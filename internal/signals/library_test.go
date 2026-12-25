package signals_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/fakesignals"
	"flippermanager/internal/session"
	"flippermanager/internal/signals"
)

const (
	data  = "/ext/apps_data/signal_scanner/"
	first = "2026-12-24_220000"
	today = "2026-12-25_104207"
)

// card is an SD card in memory.
type card struct {
	files   map[string]string
	open    bool // an app
	clock   time.Time
	takes   time.Duration // for each file that is read
	fails   map[string]error
	read    []string // the files that were read, without the folder
	started int      // how many readings
}

func newCard(folders ...string) *card {
	c := &card{files: map[string]string{}, fails: map[string]error{}, clock: time.Date(2026, 12, 25, 23, 0, 0, 0, time.UTC)}
	for _, folder := range folders {
		for name, text := range evening() {
			c.files[data+folder+"/"+name] = text
		}
	}
	return c
}

func (c *card) List(_ context.Context, dir string) (entries []session.Entry, err error) {
	if err := c.fails["list"]; err != nil {
		return nil, err
	}
	for path := range c.files {
		if rest, inside := strings.CutPrefix(path, dir+"/"); inside {
			name, _, deeper := strings.Cut(rest, "/")
			if entry := (session.Entry{Name: name, Dir: deeper}); !slices.Contains(entries, entry) {
				entries = append(entries, entry)
			}
		}
	}
	if entries == nil {
		return nil, session.ErrNotFound
	}
	return entries, nil
}

func (c *card) Size(_ context.Context, path string) (int, error) {
	text, there := c.files[path]
	if !there {
		return 0, session.ErrNotFound
	}
	return len(text), nil
}

func (c *card) Read(ctx context.Context, path string, most int) ([]byte, error) {
	name := path[strings.LastIndex(path, "/")+1:]
	c.read = append(c.read, name)
	time.Sleep(c.takes)
	if err := errors.Join(ctx.Err(), c.fails[name]); err != nil {
		return nil, err
	}
	size, err := c.Size(ctx, path)
	if size > most {
		return nil, session.ErrTooLong
	}
	return []byte(c.files[path]), err
}

func (c *card) Clock(context.Context) (time.Time, error) { return c.clock, c.fails["clock"] }
func (c *card) AppOpen() bool                            { return c.open }

// names is a decoder that knows some made-up recordings by their first pause.
type names map[int]signals.Device

func (n names) Version() string { return "made up" }

func (n names) Devices(_ context.Context, r signals.Recording) ([]signals.Device, error) {
	if r.Lengths[1] == -8000 {
		return nil, nil
	}
	device, known := n[r.Lengths[1]]
	if !known {
		return nil, errors.New("out of memory")
	}
	return []signals.Device{device}, nil
}

var known = names{
	-5000: {Model: "Thermo-A", Decoder: "Thermo thermometer", Times: 2, Values: []signals.Value{{Name: "id", Value: []byte("17")}, {Name: "temperature_C", Value: []byte("21.5")}}},
	-6000: {Model: "Thermo-A", Decoder: "Thermo thermometer", Times: 1, Values: []signals.Value{{Name: "id", Value: []byte(`"0x99"`)}}},
	-4000: {Model: "Door-B", Decoder: "Door contact", Times: 1},
}

func with(d signals.Decoder) signals.Finder {
	return func(context.Context) (signals.Decoder, error) { return d, nil }
}

func without(context.Context) (signals.Decoder, error) { return nil, nil }

// contents reads a folder until nothing is left.
func contents(t *testing.T, l *signals.Library, name string) signals.Contents {
	t.Helper()
	for range 100 {
		got, err := l.Contents(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		if got.Left == 0 {
			return got
		}
	}
	t.Fatal("something is always left")
	panic("unreachable")
}

func TestFolders(t *testing.T) {
	c := newCard(first, today)
	c.files[data+"notes/a.txt"] = "not from the app"
	c.files[data+"2026-12-25_104208"] = "a file with the name of a folder"
	delete(c.files, data+first+"/minutes.csv")
	got, err := signals.NewLibrary(c, with(known)).Folders(t.Context())
	want := signals.Folders{Decoder: "made up", Folders: []signals.Folder{
		{Name: today, Totals: &signals.Totals{MS: 600000, Rounds: 49500, Stopped: 6000, Tune: 861, Saved: 7, Lost: 2, Free: 61000, Least: 51200, Quiet: []int{-101, -99, -99, -99, -101, -101}}},
		{Name: first},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Folders = %+v, %v\nwant %+v", got, err, want)
	}
}

func TestNoFolders(t *testing.T) {
	c := newCard()
	l := signals.NewLibrary(c, without)
	if got, err := l.Folders(t.Context()); err != nil || got.Folders == nil || len(got.Folders) != 0 || got.Decoder != "" {
		t.Errorf("Folders = %+v, %v, want none and no error", got, err)
	}
	c.fails["list"] = session.ErrNoCard
	if _, err := l.Folders(t.Context()); err != session.ErrNoCard {
		t.Errorf("Folders = %v, want ErrNoCard", err)
	}
}

// Whoever starts the app again within a minute has two folders with a recent end.
func TestOnlyTheNewestFolderIsListening(t *testing.T) {
	c := newCard("2026-12-25_104207", "2026-12-25_104238")
	c.open = true
	c.clock = time.Date(2026, 12, 25, 10, 52, 50, 0, time.UTC)
	got, err := signals.NewLibrary(c, without).Folders(t.Context())
	if err != nil || !got.Folders[0].Listening || got.Folders[1].Listening {
		t.Errorf("%+v, %v", got.Folders, err)
	}
}

// Many folders take time. The newest come first, and nothing is read twice.
func TestFoldersComeBitByBit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCard()
		c.takes = 300 * time.Millisecond
		for i := range 10 {
			c.files[fmt.Sprintf("%s2026-12-%02d_100000/minutes.csv", data, i+10)] = evening()["minutes.csv"]
		}
		l := signals.NewLibrary(c, without)
		for _, left := range []int{6, 2, 0, 0} {
			got, err := l.Folders(t.Context())
			if err != nil || got.Left != left || len(got.Folders) != 10 || got.Folders[0].Totals == nil {
				t.Errorf("%d left, %v, want %d", got.Left, err, left)
			}
		}
		if len(c.read) != 10 {
			t.Errorf("read %d tables, want 10", len(c.read))
		}
	})
}

// The app adds to a folder until its end. So what was read before that isn't all.
func TestAFolderThatHasEnded(t *testing.T) {
	c := newCard(first)
	l := signals.NewLibrary(c, without)
	totals := func(name string) int {
		list, err := l.Folders(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list.Folders, func(f signals.Folder) bool { return f.Name == name })
		return list.Folders[i].Totals.MS
	}
	if got := totals(first); got != 600000 {
		t.Errorf("after %d ms, want 600000", got)
	}
	c.files[data+first+"/minutes.csv"] += "22:11:00,660000,49500,6000,861,7,2,61000,51200,-101,-99,-99,-99,-101,-101\n"
	c.files[data+today+"/minutes.csv"] = evening()["minutes.csv"]
	time.Sleep(time.Millisecond)
	if got := totals(first); got != 660000 {
		t.Errorf("after %d ms, want 660000", got)
	}
	c.read = nil
	if totals(first); len(c.read) != 0 {
		t.Errorf("read %v again", c.read)
	}
}

func TestListening(t *testing.T) {
	for name, test := range map[string]struct {
		open  bool
		clock string
		want  bool
	}{
		"now":                     {true, "10:52:50", true},
		"the owner has left it":   {false, "10:52:50", false},
		"another app, much later": {true, "10:54:00", false},
		"a clock that was set":    {true, "09:00:00", false},
	} {
		c := newCard(first, today)
		c.open = test.open
		c.clock, _ = time.Parse(time.DateTime, "2026-12-25 "+test.clock)
		l := signals.NewLibrary(c, without)
		got, err := l.Folders(t.Context())
		if err != nil || got.Folders[0].Listening != test.want || got.Folders[1].Listening {
			t.Errorf("%s: %+v, %v", name, got.Folders, err)
		}
		if got := contents(t, l, today); got.Listening != test.want {
			t.Errorf("%s: the open folder says %v", name, got.Listening)
		}
		// In the first minute there are no totals.
		l = signals.NewLibrary(c, without)
		c.files[data+today+"/minutes.csv"] = minutesHeader
		c.clock, _ = time.Parse(time.DateTime, "2026-12-25 10:42:30")
		if got, _ := l.Folders(t.Context()); got.Folders[0].Listening != test.open {
			t.Errorf("%s: in the first minute: %+v", name, got.Folders)
		}
		c.fails["clock"] = session.ErrNoAnswer
		if got, err := l.Folders(t.Context()); test.open && (err != session.ErrNoAnswer) {
			t.Errorf("%s: without a clock: %+v, %v", name, got, err)
		}
	}
}

func TestContents(t *testing.T) {
	c := newCard(today)
	got := contents(t, signals.NewLibrary(c, with(known)), today)
	if got.Name != today || got.Decoder != "made up" || got.Problem != "" || got.Totals.Saved != 7 || got.Older != 0 || got.Bad != 0 {
		t.Errorf("%+v", got)
	}
	var lines []string
	for _, s := range got.Signals {
		line := fmt.Sprintf("%s %s %v %d/%d %d ms %d/%d %s %s", s.Time, s.Band, s.FM, s.Strength, s.Quiet, s.Length, s.Strong, s.Lengths, s.File, s.State)
		for _, d := range s.Devices {
			line += " " + d.Model
		}
		if s.Shape != nil {
			line += fmt.Sprintf(" %s %d", s.Shape.Coding, s.Shape.Packets)
		}
		lines = append(lines, line)
	}
	want := []string{
		"10:48:08 315.00 false -85/-101 588 ms 65/80 00007 broken",
		"10:47:08 315.00 false -65/-101 100 ms 65/80 00006 read none 1",
		"10:46:08 315.00 false -75/-101 100 ms 65/80 00005 read none 1",
		"10:45:08 868.35 true -80/-101 300 ms 65/400 00004 read Door-B none 1",
		"10:44:08 433.92 false -71/-99 240 ms 65/285 00003 read Thermo-A none 1",
		"10:43:10 433.92 false -88/-99 12 ms 0/0  ",
		"10:43:09 433.92 false -61/-99 250 ms 65/285 00002 read Thermo-A none 1",
		"10:42:08 433.92 false -59/-99 240 ms 65/285 00001 read Thermo-A none 1",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if order := c.read[2:]; !slices.Equal(order, []string{"00001.sub", "00002.sub", "00006.sub", "00003.sub", "00005.sub", "00004.sub", "00007.sub"}) {
		t.Errorf("read %v, want the strongest first", order)
	}
}

// A folder that the app still adds to is read again when it has grown, and only
// what is new.
func TestAFolderThatGrows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCard(today)
		l := signals.NewLibrary(c, with(known))
		contents(t, l, today)
		c.read = nil
		contents(t, l, today)
		if len(c.read) != 0 {
			t.Errorf("read %v again", c.read)
		}
		whole, _, _ := strings.Cut(evening()["stops.csv"], "10:49:08")
		c.files[data+today+"/stops.csv"] = whole + "10:49:08,421000,433.92,AM,-59,-99,240,65,285,00009.sub\n"
		c.files[data+today+"/00009.sub"] = evening()["00001.sub"]
		got := contents(t, l, today)
		if !slices.Equal(c.read, []string{"stops.csv", "00009.sub"}) || len(got.Signals) != 9 || got.Signals[0].Devices[0].Model != "Thermo-A" {
			t.Errorf("read %v: %+v", c.read, got.Signals[0])
		}
	})
}

// A long table keeps the Flipper busy. So the longer it takes, the less often it
// is read.
func TestALongTableIsReadLessOften(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCard(today)
		c.takes = 2 * time.Second
		l := signals.NewLibrary(c, without)
		contents(t, l, today)
		c.read = nil
		read := func() bool {
			c.files[data+today+"/stops.csv"] += "\n"
			contents(t, l, today)
			return slices.Contains(c.read, "stops.csv")
		}
		if read() {
			t.Error("read again at once")
		}
		time.Sleep(40 * time.Second)
		if !read() {
			t.Error("not read after 40 seconds")
		}
	})
}

func TestWorkEndsAfterASecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCard(today)
		c.takes = 300 * time.Millisecond
		l := signals.NewLibrary(c, with(known))
		began := time.Now()
		got, err := l.Contents(t.Context(), today)
		if took := time.Since(began); err != nil || got.Left == 0 || took > 2*time.Second {
			t.Errorf("%d left after %v, %v", got.Left, took, err)
		}
		waiting := 0
		for _, s := range got.Signals {
			if s.State == signals.Waiting {
				waiting++
			}
		}
		if waiting != got.Left {
			t.Errorf("%d signals wait, and %d are left", waiting, got.Left)
		}
	})
}

// Whoever installs rtl_433 while the page is open gets the names too.
func TestADecoderThatComesLater(t *testing.T) {
	c := newCard(today)
	var decoder signals.Decoder
	l := signals.NewLibrary(c, func(context.Context) (signals.Decoder, error) { return decoder, nil })
	got := contents(t, l, today)
	if last := got.Signals[len(got.Signals)-1]; last.State != signals.Read || last.Shape == nil || last.Devices == nil || len(last.Devices) != 0 || got.Decoder != "" {
		t.Errorf("without a decoder: %+v", last)
	}
	decoder = known
	got = contents(t, l, today)
	if last := got.Signals[len(got.Signals)-1]; len(last.Devices) != 1 || got.Decoder != "made up" {
		t.Errorf("with a decoder: %+v", last)
	}
}

func TestADecoderThatFails(t *testing.T) {
	broken := func(context.Context) (signals.Decoder, error) { return nil, errors.New("no such library") }
	got := contents(t, signals.NewLibrary(newCard(today), broken), today)
	if got.Decoder != "" || got.Problem != "no such library" || got.Signals[1].Shape == nil {
		t.Errorf("a decoder that can't start: %+v", got)
	}
	got = contents(t, signals.NewLibrary(newCard(today), with(names{-5000: {}})), today)
	if got.Decoder != "made up" || got.Problem != "out of memory" || got.Signals[4].State != signals.Read || got.Signals[4].Devices == nil {
		t.Errorf("a decoder that fails on some: %+v", got)
	}
}

func TestOneRecording(t *testing.T) {
	c := newCard(today)
	s := fakesignals.NewSender(false)
	s.InPauses(0xA580D7F2D, 3)
	text := strings.Trim(fmt.Sprint(s.Lengths), "[]")
	c.files[data+today+"/00003.sub"] = sub(433920000, am, text)
	l := signals.NewLibrary(c, without)
	got, err := l.Recording(t.Context(), today, "00003")
	if err != nil || !slices.Equal(got.Lengths, s.Lengths) || got.Frequency != 433920000 || got.FM || len(got.Packets) != 3 || got.Devices == nil {
		t.Errorf("Recording = %+v, %v", got, err)
	}
	c.files[data+today+"/00006.sub"] = strings.Repeat("a", 200_000)
	for file, want := range map[string]error{
		"00006": signals.ErrBroken, "00007": signals.ErrBroken, "00055": session.ErrNotFound,
		"../../a": signals.ErrNoName, "00003.sub": signals.ErrNoName, "": signals.ErrNoName, "stops": signals.ErrNoName,
	} {
		if _, err := l.Recording(t.Context(), today, file); !errors.Is(err, want) {
			t.Errorf("Recording(%q) = %v, want %v", file, err, want)
		}
	}
}

// An opened recording is named at once, however many others are waiting for that. The
// decoder needs to say it only once.
func TestAnOpenedRecordingIsNamedAtOnce(t *testing.T) {
	c := newCard(today)
	maps.Copy(c.files, fakesignals.Evening())
	decoder, asked := new(fakesignals.Decoder), 0
	l := signals.NewLibrary(c, func(ctx context.Context) (signals.Decoder, error) {
		found, err := decoder.Find(ctx)
		if found == nil {
			return nil, err
		}
		return counting{found, &asked}, nil
	})
	open := func(file, want string, times int) {
		t.Helper()
		got, err := l.Recording(t.Context(), today, file)
		if err != nil || got.Devices == nil || len(got.Devices) != len(want)/len("Nexus-TH") || want != "" && got.Devices[0].Model != want || asked != times {
			t.Errorf("Recording(%s) = %+v, %v after %d questions, want %q after %d", file, got.Devices, err, asked, want, times)
		}
	}
	decoder.Set("off")
	open("00001", "", 0)
	decoder.Set("broken")
	open("00001", "", 0)
	decoder.Set("on")
	open("00001", "Nexus-TH", 1)
	open("00001", "Nexus-TH", 1)
	open("00002", "", 2)
	got := contents(t, l, today)
	if asked != 6 || got.Signals[len(got.Signals)-1].Devices[0].Model != "Nexus-TH" {
		t.Errorf("the folder then needs %d questions, and shows %+v", asked, got)
	}
	for _, s := range got.Signals {
		if s.Devices == nil {
			t.Errorf("the page needs a list, if only an empty one: %+v", s)
		}
	}
}

// The manager reads the remote controls of garages itself. If rtl_433 knows a signal,
// its answer counts.
func TestARemoteControlNeedsNoDecoder(t *testing.T) {
	start := fakesignals.NewStart(fakesignals.Now)
	start.Hear(time.Second, fakesignals.Garage(0x9A3C51E6))
	start.Hear(time.Minute, fakesignals.Thermometer(21.5, 45))
	start.Minute(time.Minute)
	for how, want := range map[string][]string{
		"off":    {"KeeLoq remote", ""},
		"broken": {"KeeLoq remote", ""},
		"on":     {"KeeLoq remote", "Nexus-TH"},
		"wrong":  {"Something else", "Something else"},
	} {
		c := newCard(start.Name())
		c.files = start.Files()
		l := signals.NewLibrary(c, func(ctx context.Context) (signals.Decoder, error) {
			if how == "wrong" {
				return certain{}, nil
			}
			decoder := new(fakesignals.Decoder)
			decoder.Set(how)
			return decoder.Find(ctx)
		})
		for i, file := range []string{"00001", "00002"} {
			got, err := l.Recording(t.Context(), start.Name(), file)
			model := ""
			for _, d := range got.Devices {
				model += d.Model
				if d.Own != (d.Model == "KeeLoq remote") {
					t.Errorf("rtl_433 %s: who has read %s? %+v", how, file, d)
				}
			}
			if err != nil || model != want[i] {
				t.Errorf("rtl_433 %s: Recording(%s) = %+v, %v, want %q", how, file, got.Devices, err, want[i])
			}
		}
	}
}

// rtl_433 can't read a weak message with splinters of noise in it, and finds messages
// among them that nobody sent. So it gets the message without them. In FM and in quick
// messages, short lengths are part of the message.
func TestAWeakSignalIsNamed(t *testing.T) {
	quick := func(send func(*fakesignals.Sender)) fakesignals.Signal {
		s := fakesignals.NewSender(false)
		send(s)
		return fakesignals.Signal{Band: "433.92", Strength: -60, Lengths: s.Lengths}
	}
	weak := fakesignals.Disturb(fakesignals.Thermometer(22.1, 16))
	fm := weak
	fm.FM = true
	for name, test := range map[string]struct {
		signal fakesignals.Signal
		model  string
		asked  string
	}{
		"a clear one":              {fakesignals.Thermometer(22.1, 16), "Nexus-TH", "as it is"},
		"a weak one":               {weak, "Nexus-TH", "clean"},
		"a weak one, read by us":   {fakesignals.Disturb(fakesignals.Garage(0x9A3C51E6)), "KeeLoq remote", "clean"},
		"in FM":                    {fm, "", "as it is"},
		"unknown":                  {fakesignals.Remote(), "", "as it is"},
		"quick, with a pattern":    {quick(func(s *fakesignals.Sender) { s.InPulses(100, 24, 5) }), "", "as it is, clean"},
		"quick, without a pattern": {quick(func(s *fakesignals.Sender) { s.Lengths = []int{90, -700, 40, -120, 60, -130, 300, -80} }), "", "as it is"},
		"nothing but short ones":   {quick(func(s *fakesignals.Sender) { s.InChanges(70, 0xFFFE6A93C5D21B46) }), "", "as it is"},
	} {
		t.Run(name, func(t *testing.T) {
			start := fakesignals.NewStart(fakesignals.Now)
			start.Hear(time.Second, test.signal)
			start.Minute(time.Minute)
			c := newCard()
			c.files = start.Files()
			decoder := &curious{Decoder: new(fakesignals.Decoder)}
			l := signals.NewLibrary(c, func(context.Context) (signals.Decoder, error) { return decoder, nil })
			got, err := l.Recording(t.Context(), start.Name(), "00001")
			var asked []string
			for _, lengths := range decoder.asked {
				if slices.Equal(lengths, test.signal.Lengths) {
					asked = append(asked, "as it is")
				} else if slices.Equal(lengths, signals.Recording{Lengths: test.signal.Lengths}.WithoutSplinters().Lengths) {
					asked = append(asked, "clean")
				}
			}
			if err != nil || strings.Join(asked, ", ") != test.asked || len(decoder.asked) != len(asked) {
				t.Errorf("rtl_433 got it %q of %d times, want %q (%v)", asked, len(decoder.asked), test.asked, err)
			}
			if len(got.Devices) != min(1, len(test.model)) || test.model != "" && got.Devices[0].Model != test.model {
				t.Errorf("Recording = %+v, want %q", got.Devices, test.model)
			}
		})
	}
}

// curious keeps what a decoder is asked.
type curious struct {
	signals.Decoder
	asked [][]int
}

func (c *curious) Devices(ctx context.Context, r signals.Recording) ([]signals.Device, error) {
	c.asked = append(c.asked, r.Lengths)
	return c.Decoder.Devices(ctx, r)
}

// certain takes everything for the same device.
type certain struct{}

func (certain) Version() string { return "0" }

func (certain) Devices(context.Context, signals.Recording) ([]signals.Device, error) {
	return []signals.Device{{Model: "Something else", Times: 1}}, nil
}

// counting counts the questions to a decoder.
type counting struct {
	signals.Decoder
	asked *int
}

func (c counting) Devices(ctx context.Context, r signals.Recording) ([]signals.Device, error) {
	*c.asked++
	return c.Decoder.Devices(ctx, r)
}

// Nothing but the app's folders can be read, whatever a page asks for.
func TestOnlyTheAppsFolders(t *testing.T) {
	c := newCard(today)
	l := signals.NewLibrary(c, without)
	for _, name := range []string{"", ".", "..", "../nfc", today + "/..", today + "\x00", "2026-12-25", "2026-13-45_999999"} {
		if _, err := l.Contents(t.Context(), name); err != signals.ErrNoName {
			t.Errorf("Contents(%q) = %v, want ErrNoName", name, err)
		}
		if _, err := l.Recording(t.Context(), name, "00001"); err != signals.ErrNoName {
			t.Errorf("Recording(%q) = %v, want ErrNoName", name, err)
		}
	}
	if len(c.read) != 0 {
		t.Errorf("read %v", c.read)
	}
}

func TestContentsFail(t *testing.T) {
	change := func(name, text string) func(*card) {
		return func(c *card) { c.files[data+today+"/"+name] = text }
	}
	fail := func(name string, err error) func(*card) { return func(c *card) { c.fails[name] = err } }
	for name, test := range map[string]struct {
		happens func(*card)
		want    error
	}{
		"no folder":             {func(c *card) { clear(c.files) }, session.ErrNotFound},
		"another app's table":   {change("stops.csv", "a,b\n1,2\n"), signals.ErrOtherVersion},
		"another app's minutes": {change("minutes.csv", "a,b\n1,2\n"), signals.ErrOtherVersion},
		"a table too long":      {change("stops.csv", strings.Repeat("a", 5<<20)), session.ErrTooLong},
		"there is no card":      {fail("list", session.ErrNoCard), session.ErrNoCard},
		"no answer to the time": {func(c *card) { c.open = true; c.fails["clock"] = session.ErrNoAnswer }, session.ErrNoAnswer},
		"the card is pulled":    {fail("stops.csv", session.ErrNoCard), session.ErrNoCard},
		"it is pulled later":    {fail("minutes.csv", session.ErrNoCard), session.ErrNoCard},
		"it is pulled at last":  {fail("00001.sub", session.ErrNoCard), session.ErrNoCard},
	} {
		c := newCard(today)
		test.happens(c)
		if _, err := signals.NewLibrary(c, without).Contents(t.Context(), today); !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
	c := newCard(today)
	c.files[data+today+"/minutes.csv"] = "a,b\n"
	if _, err := signals.NewLibrary(c, without).Folders(t.Context()); err != nil {
		t.Errorf("another app's folder hides all others: %v", err)
	}
	c.fails["minutes.csv"] = session.ErrNoCard
	if _, err := signals.NewLibrary(c, without).Folders(t.Context()); !errors.Is(err, session.ErrNoCard) {
		t.Errorf("Folders = %v, want ErrNoCard", err)
	}
	delete(c.files, data+today+"/00001.sub") // somebody has deleted it
	delete(c.fails, "minutes.csv")
	delete(c.files, data+today+"/minutes.csv")
	if got := contents(t, signals.NewLibrary(c, without), today); got.Totals != nil || got.Signals[7].State != signals.Broken {
		t.Errorf("%+v", got)
	}
	delete(c.files, data+today+"/stops.csv") // the card was full
	if got := contents(t, signals.NewLibrary(c, without), today); got.Signals == nil || len(got.Signals) != 0 {
		t.Errorf("%+v", got)
	}
}

// A line that makes no sense costs only itself.
func TestBadLines(t *testing.T) {
	c := newCard(today)
	good := "10:42:08,1521,433.92,AM,-59,-99,240,65,285,00001.sub\n"
	bad := []string{
		"10:42:08,5\n", "x,1,433.92,AM,-59,-99,240,65,285,\n", "10:42:08,x,433.92,AM,-59,-99,240,65,285,\n", "10:42:08,1,x,AM,-59,-99,240,65,285,\n",
		"10:42:08,1,433.92,PM,-59,-99,240,65,285,\n", "10:42:08,1,433.92,AM,-59,-99,240,65,285,../a.sub\n", "10:42:08,1,433.920000001,AM,-59,-99,240,65,285,\n",
	}
	c.files[data+today+"/stops.csv"] = stopsHeader + good + strings.Join(bad, "")
	c.files[data+today+"/minutes.csv"] = minutesHeader + "10:43:07,a,b,c,d,e,f,g,h,i,j,k,l,m,n\n"
	got := contents(t, signals.NewLibrary(c, without), today)
	if len(got.Signals) != 1 || got.Bad != len(bad)+1 || got.Totals != nil {
		t.Errorf("%d signals, %d bad lines, want 1 and %d", len(got.Signals), got.Bad, len(bad)+1)
	}
}

// A page can't show more than some thousands.
func TestOnlyTheNewestOfVeryMany(t *testing.T) {
	c := newCard(today)
	var table strings.Builder
	table.WriteString(stopsHeader + "10:42:08,1,433.92,AM,-59,-99,240,65,285,00001.sub\n")
	for i := range 6000 {
		fmt.Fprintf(&table, "10:42:08,%d,433.92,AM,-59,-99,240,0,0,\n", i)
	}
	c.files[data+today+"/stops.csv"] = table.String()
	got := contents(t, signals.NewLibrary(c, without), today)
	if len(got.Signals) != 5000 || got.Older != 1001 || got.Signals[0].MS != 5999 {
		t.Errorf("%d signals and %d older ones, the first at %d", len(got.Signals), got.Older, got.Signals[0].MS)
	}
	if slices.Contains(c.read, "00001.sub") {
		t.Error("read a recording that nobody can see")
	}
}

// Several tabs can ask at once. Each waits for its turn, but not for ever.
func TestTabsTakeTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCard(today)
		c.takes = 300 * time.Millisecond
		l := signals.NewLibrary(c, with(known))
		go l.Contents(t.Context(), today)
		synctest.Wait()
		impatient, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if _, err := l.Folders(impatient); err != context.DeadlineExceeded {
			t.Errorf("Folders = %v, want DeadlineExceeded", err)
		}
		if _, err := l.Contents(impatient, today); err != context.DeadlineExceeded {
			t.Errorf("Contents = %v, want DeadlineExceeded", err)
		}
		if _, err := l.Recording(impatient, today, "00001"); err != context.DeadlineExceeded {
			t.Errorf("Recording = %v, want DeadlineExceeded", err)
		}
		if _, err := l.Folders(t.Context()); err != nil {
			t.Error(err)
		}
	})
}
