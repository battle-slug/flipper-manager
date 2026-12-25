package signals

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"time"

	"flippermanager/internal/session"
)

var (
	// ErrNoName means that a name can't be one of the app's folders or recordings.
	ErrNoName = errors.New("signals: the app gives no such name")
	// ErrBroken means that a recording was cut off, or isn't from the app.
	ErrBroken = errors.New("signals: this recording can't be read")
)

// Card is the SD card in the Flipper. *device.Service implements it.
type Card interface {
	List(ctx context.Context, dir string) ([]session.Entry, error)
	Size(ctx context.Context, path string) (int, error)
	Read(ctx context.Context, path string, most int) ([]byte, error)
	Clock(ctx context.Context) (time.Time, error) // the Flipper's, as if it were UTC
	AppOpen() bool
}

const (
	dataFolder = "/ext/apps_data/signal_scanner"
	nameLayout = "2006-01-02_150405" // of a folder, by the time of its start

	longestTable     = 4 << 20   // bytes, more than a very noisy night has
	longestRecording = 100 << 10 // bytes. The app's have at most 4,096 lengths
	mostSignals      = 5000      // that a page can show
	shift            = time.Second
)

var recordingName = regexp.MustCompile(`^\d{5}$`)

// Library is what the manager knows of the app's data. It reads the SD card only
// while somebody asks, for about a second each time, and remembers what it has read.
// Its methods may be called from several goroutines at once.
type Library struct {
	card    Card
	find    Finder
	most    int           // signals
	turn    chan struct{} // holds a value while somebody uses what is below
	folders map[string]*folder
}

// folder is what is known of one start of the app.
type folder struct {
	name    string
	began   time.Time
	ended   bool // and its totals are the last
	totals  *Totals
	signals []Signal // the oldest first
	bad     int      // lines of either table
	heard   map[string]*heard

	stops, minutes tableFile
}

// tableFile is what was read of a table, and when.
type tableFile struct {
	size, bad int
	known     bool
	read      time.Time
	took      time.Duration
}

// heard is what is known of a recording.
type heard struct {
	broken  bool
	asked   bool // a decoder
	shape   Shape
	devices []Device
}

// NewLibrary returns a library that knows nothing yet.
func NewLibrary(card Card, find Finder) *Library {
	return &Library{card: card, find: find, most: mostSignals, turn: make(chan struct{}, 1), folders: map[string]*folder{}}
}

// Folders is the list of the app's folders.
type Folders struct {
	Folders []Folder `json:"folders"` // the newest first, never nil
	Left    int      `json:"left"`    // how many have yet to be read
	Decoder string   `json:"decoder"` // the version of rtl_433, or empty without it
	Problem string   `json:"problem"` // why rtl_433 doesn't work
}

// Folder is one start of the app.
type Folder struct {
	Name      string  `json:"name"`      // as 2026-12-25_104207, by the Flipper's clock
	Listening bool    `json:"listening"` // the app still adds to it
	Totals    *Totals `json:"totals"`    // nil in the first minute, or while they have yet to be read
}

// Contents is what is in a folder.
type Contents struct {
	Folder
	Signals []Signal `json:"signals"` // the newest first, never nil
	Older   int      `json:"older"`   // how many more there are than a page can show
	Bad     int      `json:"bad"`     // lines of the tables that make no sense
	Left    int      `json:"left"`    // how many recordings have yet to be read
	Decoder string   `json:"decoder"`
	Problem string   `json:"problem"`
}

// RecordingContents is a recording with all its lengths.
type RecordingContents struct {
	Frequency int      `json:"frequency"` // Hz
	FM        bool     `json:"fm"`
	Lengths   []int    `json:"lengths"` // us, negative for off
	Packets   [][2]int `json:"packets"` // parts of the lengths, from and to
	Shape     Shape    `json:"shape"`
	Devices   []Device `json:"devices"` // that rtl_433 has named, never nil
}

// lock waits until nobody else uses the library.
func (l *Library) lock(ctx context.Context) error {
	select {
	case l.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (l *Library) unlock() { <-l.turn }

// decoder returns the decoder, its version, and why it doesn't work.
func (l *Library) decoder(ctx context.Context) (d Decoder, version, problem string) {
	d, err := l.find(ctx)
	if err != nil {
		return nil, "", err.Error()
	}
	if d == nil {
		return nil, "", ""
	}
	return d, d.Version(), ""
}

// Folders lists the app's folders. With a new card, call it again while something is
// left.
func (l *Library) Folders(ctx context.Context) (Folders, error) {
	if err := l.lock(ctx); err != nil {
		return Folders{}, err
	}
	defer l.unlock()
	names, err := l.names(ctx)
	if err != nil {
		return Folders{}, err
	}
	list := Folders{Folders: []Folder{}}
	_, list.Decoder, list.Problem = l.decoder(ctx)
	for until, i := time.Now().Add(shift), 0; i < len(names); i++ {
		f := l.folder(names[i])
		switch {
		case i == 0 || !f.ended && time.Now().Before(until):
			// A folder of another version is no reason to hide the others.
			if err := l.readMinutes(ctx, f); err != nil && !errors.Is(err, ErrOtherVersion) {
				return Folders{}, err
			}
			f.ended = i > 0 // the app only adds to the newest
		case !f.ended:
			list.Left++
		}
		shown, err := l.show(ctx, f, i == 0)
		if err != nil {
			return Folders{}, err
		}
		list.Folders = append(list.Folders, shown)
	}
	return list, nil
}

// names returns the names of the app's folders, the newest first.
func (l *Library) names(ctx context.Context) ([]string, error) {
	entries, err := l.card.List(ctx, dataFolder)
	if err != nil && !errors.Is(err, session.ErrNotFound) {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if _, err := time.Parse(nameLayout, entry.Name); err == nil && entry.Dir {
			names = append(names, entry.Name)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Compare(b, a) })
	return names, nil
}

// folder returns what is known of a folder whose name is one of the app's.
func (l *Library) folder(name string) *folder {
	if l.folders[name] == nil {
		began, _ := time.Parse(nameLayout, name)
		l.folders[name] = &folder{name: name, began: began, heard: map[string]*heard{}}
	}
	return l.folders[name]
}

// show returns what a page shows of a folder. The app can only add to the newest.
func (l *Library) show(ctx context.Context, f *folder, newest bool) (Folder, error) {
	shown := Folder{Name: f.name, Totals: f.totals}
	if !newest || !l.card.AppOpen() {
		return shown, nil
	}
	now, err := l.card.Clock(ctx)
	if err != nil {
		return shown, err
	}
	last := f.began
	if f.totals != nil {
		last = last.Add(time.Duration(f.totals.MS) * time.Millisecond)
	}
	// It adds a line every minute.
	since := now.Sub(last)
	shown.Listening = since > -time.Minute && since < 90*time.Second
	return shown, nil
}

// readTable reads a table if it has grown, and gives its text to use. The longer
// that takes, the less often it is done, because the Flipper does nothing else
// meanwhile. A table that isn't there has nothing in it: the app may have ended
// before it could write one.
func (l *Library) readTable(ctx context.Context, f *folder, name string, t *tableFile, use func(text string) (bad int, err error)) error {
	path := dataFolder + "/" + f.name + "/" + name
	size, err := l.card.Size(ctx, path)
	if errors.Is(err, session.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if t.known && (size == t.size || time.Since(t.read) < 20*t.took) {
		return nil
	}
	began := time.Now()
	text, err := l.card.Read(ctx, path, longestTable)
	if err != nil {
		return err
	}
	bad, err := use(string(text))
	*t = tableFile{size: len(text), bad: bad, known: true, read: time.Now(), took: time.Since(began)}
	return err
}

// readMinutes brings the totals up to date.
func (l *Library) readMinutes(ctx context.Context, f *folder) error {
	return l.readTable(ctx, f, "minutes.csv", &f.minutes, func(text string) (bad int, err error) {
		f.totals, bad, err = readMinutes(text)
		return bad, err
	})
}

// Contents returns what is in a folder, as far as it is known, and reads more of it.
// Call it again while something is left.
func (l *Library) Contents(ctx context.Context, name string) (Contents, error) {
	if _, err := time.Parse(nameLayout, name); err != nil {
		return Contents{}, ErrNoName
	}
	if err := l.lock(ctx); err != nil {
		return Contents{}, err
	}
	defer l.unlock()
	names, err := l.names(ctx)
	if err != nil {
		return Contents{}, err
	}
	if !slices.Contains(names, name) {
		return Contents{}, session.ErrNotFound
	}
	f := l.folder(name)
	err = l.readTable(ctx, f, "stops.csv", &f.stops, func(text string) (bad int, err error) {
		f.signals, bad, err = readStops(text)
		return bad, err
	})
	if err != nil {
		return Contents{}, err
	}
	if err := l.readMinutes(ctx, f); err != nil {
		return Contents{}, err
	}
	d, version, problem := l.decoder(ctx)
	for until, wait := time.Now().Add(shift), l.waiting(f, d); len(wait) > 0 && time.Now().Before(until); wait = wait[1:] {
		if err := l.listen(ctx, f, wait[0].File, d); err != nil && !errors.Is(err, errDecoder) {
			return Contents{}, err
		} else if err != nil {
			d, problem = nil, errors.Unwrap(err).Error()
		}
	}
	return l.contents(ctx, f, name == names[0], d, version, problem)
}

// older returns how many signals of a folder are more than a page can show.
func (l *Library) older(f *folder) int { return max(0, len(f.signals)-l.most) }

// waiting returns the signals whose recordings have yet to be read, the strongest
// first, because these are the most likely to be whole.
func (l *Library) waiting(f *folder, d Decoder) (wait []Signal) {
	for _, s := range f.signals[l.older(f):] {
		if h := f.heard[s.File]; s.File != "" && (h == nil || !h.broken && !h.asked && d != nil) {
			wait = append(wait, s)
		}
	}
	slices.SortStableFunc(wait, func(a, b Signal) int { return b.Strength - a.Strength })
	return wait
}

// errDecoder marks an error of the decoder, which says nothing about the card.
var errDecoder = errors.New("signals: the decoder failed")

type decoderError struct{ error }

func (decoderError) Is(target error) bool { return target == errDecoder }
func (e decoderError) Unwrap() error      { return e.error }

// listen reads a recording and lets the decoder name it.
func (l *Library) listen(ctx context.Context, f *folder, file string, d Decoder) error {
	recording, err := l.recording(ctx, f.name, file)
	if errors.Is(err, ErrBroken) || errors.Is(err, session.ErrNotFound) {
		f.heard[file] = &heard{broken: true}
		return nil
	}
	if err != nil {
		return err
	}
	return f.learn(ctx, file, recording, d)
}

// learn keeps what is known of a recording: its shape, and who sent it. The manager
// itself reads the remote controls that rtl_433 leaves without a name.
func (f *folder) learn(ctx context.Context, file string, recording Recording, d Decoder) error {
	h := &heard{devices: []Device{}}
	h.shape, _ = recording.Shape()
	f.heard[file] = h
	versions := recording.versions(h.shape)
	for _, version := range versions {
		if len(h.devices) == 0 {
			h.devices = append(h.devices, version.KeeLoq()...)
		}
	}
	if d == nil {
		return nil
	}
	for _, version := range versions {
		devices, err := d.Devices(ctx, version)
		if err != nil {
			return decoderError{err}
		}
		if len(devices) > 0 {
			h.devices = devices
			break
		}
	}
	h.asked = true
	return nil
}

// recording reads a recording from the card.
func (l *Library) recording(ctx context.Context, folder, file string) (Recording, error) {
	text, err := l.card.Read(ctx, dataFolder+"/"+folder+"/"+file+".sub", longestRecording)
	if errors.Is(err, session.ErrTooLong) {
		return Recording{}, ErrBroken
	}
	if err != nil {
		return Recording{}, err
	}
	recording, err := ReadRecording(string(text))
	if err != nil {
		return Recording{}, errors.Join(ErrBroken, err)
	}
	return recording, nil
}

// contents returns what is known of a folder now.
func (l *Library) contents(ctx context.Context, f *folder, newest bool, d Decoder, version, problem string) (Contents, error) {
	shown, err := l.show(ctx, f, newest)
	if err != nil {
		return Contents{}, err
	}
	c := Contents{
		Folder: shown, Signals: []Signal{}, Older: l.older(f), Bad: f.stops.bad + f.minutes.bad,
		Left: len(l.waiting(f, d)), Decoder: version, Problem: problem,
	}
	for _, s := range slices.Backward(f.signals[c.Older:]) {
		switch h := f.heard[s.File]; {
		case s.File == "":
		case h == nil:
			s.State = Waiting
		case h.broken:
			s.State = Broken
		default:
			s.State, s.Shape, s.Devices = Read, &h.shape, h.devices
		}
		c.Signals = append(c.Signals, s)
	}
	return c, nil
}

// Recording returns a recording with all its lengths. It is named at once, however
// many others are still waiting for that.
func (l *Library) Recording(ctx context.Context, folder, file string) (RecordingContents, error) {
	if _, err := time.Parse(nameLayout, folder); err != nil || !recordingName.MatchString(file) {
		return RecordingContents{}, ErrNoName
	}
	if err := l.lock(ctx); err != nil {
		return RecordingContents{}, err
	}
	defer l.unlock()
	recording, err := l.recording(ctx, folder, file)
	if err != nil {
		return RecordingContents{}, err
	}
	f := l.folder(folder)
	if h := f.heard[file]; h == nil || !h.asked {
		d, _, _ := l.decoder(ctx)
		_ = f.learn(ctx, file, recording, d) // the folder says why a decoder doesn't work
	}
	shape, packets := recording.Shape()
	return RecordingContents{recording.Frequency, recording.FM, recording.Lengths, packets, shape, f.heard[file].devices}, nil
}
