package signals

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Scan is what one start of the app saved, and who sent it.
type Scan struct {
	name    string
	stops   []*stop
	broken  []string // recordings that can't be read
	unknown []string // recordings without a line in stops.csv
	minutes int      // lines in minutes.csv
	last    minute
}

// stop is a line of stops.csv.
type stop struct {
	band     string // MHz
	strength int    // dBm
	length   int    // ms
	file     string // empty without a recording

	recording Recording
	senders   []sender
}

// minute is a line of minutes.csv. All of it is counted from the app's start.
type minute struct {
	ms, rounds, stopped, tune, lost, least int
}

// sender is a device that rtl_433 has named.
type sender struct{ model, id string }

// The first lines of the two tables.
const (
	stopsHeader   = "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file"
	minutesHeader = "time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915"
)

// Look reads the folder that one start of the app has made, and asks the
// program rtl433 who sent the recordings in it. It writes nothing to the disk.
func Look(ctx context.Context, folder, rtl433 string) (*Scan, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	scan := &Scan{name: filepath.Base(folder)}
	if err := table(root, "stops.csv", stopsHeader, scan.addStop); err != nil {
		return nil, err
	}
	if err := table(root, "minutes.csv", minutesHeader, scan.addMinute); err != nil {
		return nil, err
	}
	if err := scan.readRecordings(root); err != nil {
		return nil, err
	}
	return scan, scan.ask(ctx, rtl433)
}

// table reads one of the app's tables and gives the fields of each line to add.
// A last line without its end was cut off when the Flipper stopped, and is left
// out.
func table(root *os.Root, name, header string, add func(fields []string) error) error {
	text, err := root.ReadFile(name)
	if err != nil {
		return err
	}
	number := 0
	for line := range strings.Lines(string(text)) {
		line, whole := strings.CutSuffix(line, "\n")
		if !whole {
			break
		}
		number++
		fields := strings.Split(line, ",")
		switch {
		case number == 1 && line != header, len(fields) != strings.Count(header, ",")+1:
			err = errors.New("not from this version of the app")
		case number > 1:
			err = add(fields)
		}
		if err != nil {
			return fmt.Errorf("%s: line %d: %w", name, number, err)
		}
	}
	return nil
}

// numbers reads fields that are whole numbers.
func numbers(fields ...string) ([]int, error) {
	values := make([]int, len(fields))
	for i, field := range fields {
		var err error
		if values[i], err = strconv.Atoi(field); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func (s *Scan) addStop(fields []string) error {
	if _, err := strconv.ParseFloat(fields[2], 64); err != nil {
		return err
	}
	n, err := numbers(fields[4], fields[6])
	if err != nil {
		return err
	}
	s.stops = append(s.stops, &stop{band: fields[2], strength: n[0], length: n[1], file: fields[9]})
	return nil
}

func (s *Scan) addMinute(fields []string) error {
	n, err := numbers(fields[1], fields[2], fields[3], fields[4], fields[6], fields[8])
	if err != nil {
		return err
	}
	s.minutes++
	s.last = minute{ms: n[0], rounds: n[1], stopped: n[2], tune: n[3], lost: n[4], least: n[5]}
	return nil
}

// readRecordings reads the recordings that stops.csv names. One that was cut off
// when the Flipper stopped doesn't keep the others from being read.
func (s *Scan) readRecordings(root *os.Root) error {
	listed := map[string]bool{}
	for _, stop := range s.stops {
		if stop.file == "" {
			continue
		}
		listed[stop.file] = true
		text, err := root.ReadFile(stop.file)
		if err != nil {
			return err
		}
		if stop.recording, err = ReadRecording(string(text)); err != nil {
			s.broken = append(s.broken, stop.file)
			stop.file = ""
		}
	}
	files, err := filepath.Glob(filepath.Join(root.Name(), "*.sub"))
	for _, file := range files {
		if name := filepath.Base(file); !listed[name] {
			s.unknown = append(s.unknown, name)
		}
	}
	return err
}

// ask lets rtl_433 name all recordings, several at a time.
func (s *Scan) ask(ctx context.Context, rtl433 string) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	waiting := make(chan *stop)
	var workers sync.WaitGroup
	for range max(1, runtime.NumCPU()/2) {
		workers.Go(func() {
			for stop := range waiting {
				var err error
				if stop.senders, err = stop.recording.senders(ctx, rtl433); err != nil {
					cancel(fmt.Errorf("%s: %w", stop.file, err)) // the first one counts
				}
			}
		})
	}
	for _, stop := range s.stops {
		if stop.file != "" {
			waiting <- stop
		}
	}
	close(waiting)
	workers.Wait()
	return context.Cause(ctx)
}

// senders asks rtl_433 who sent a recording. It gets the samples through a pipe.
func (r Recording) senders(ctx context.Context, rtl433 string) ([]sender, error) {
	command := exec.CommandContext(ctx, rtl433,
		"-c", "/dev/null", // not the settings that someone may have on this Mac
		"-r", "cs16:-", "-s", strconv.Itoa(sampleRate), "-F", "json")
	command.Stdin = bytes.NewReader(r.Samples())
	var said bytes.Buffer
	command.Stderr = &said
	answer, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("rtl_433: %w: %s", err, bytes.TrimSpace(said.Bytes()))
	}
	var senders []sender
	for line := range bytes.Lines(answer) {
		if line[0] != '{' {
			continue
		}
		var found struct {
			Model string
			ID    json.RawMessage // a number or a text
		}
		if err := json.Unmarshal(line, &found); err != nil {
			return nil, fmt.Errorf("rtl_433 answered %q: %w", line, err)
		}
		// Many devices send the same several times.
		if from := (sender{found.Model, string(found.ID)}); from.model != "" && !slices.Contains(senders, from) {
			senders = append(senders, from)
		}
	}
	return senders, nil
}

// band is what one band had.
type band struct{ stops, recordings, named int }

// device is a model on one band.
type device struct{ band, model string }

// Print says what the scan has found: the bands, the devices that have a name,
// the strongest recordings that have none, and the numbers for the plan.
func (s *Scan) Print(out io.Writer) {
	bands := map[string]*band{}
	devices := map[device][]*stop{}
	unnamed := map[string][]*stop{}
	recordings, forNothing := 0, 0
	for _, stop := range s.stops {
		if bands[stop.band] == nil {
			bands[stop.band] = &band{}
		}
		b := bands[stop.band]
		b.stops++
		if stop.file == "" {
			forNothing += stop.length
			continue
		}
		recordings++
		b.recordings++
		if len(stop.senders) == 0 {
			unnamed[stop.band] = append(unnamed[stop.band], stop)
			continue
		}
		b.named++
		for _, from := range stop.senders {
			key := device{stop.band, from.model}
			if known := devices[key]; len(known) == 0 || known[len(known)-1] != stop {
				devices[key] = append(known, stop)
			}
		}
	}

	fmt.Fprintf(out, "%s: ", s.name)
	if s.minutes > 0 {
		fmt.Fprintf(out, "%s, ", duration(s.last.ms))
	}
	fmt.Fprintf(out, "%d stops, %d recordings\n", len(s.stops), recordings)
	if len(bands) > 0 {
		fmt.Fprintln(out, "\n    Band  Stops  Recordings  Named  Unknown")
	}
	for _, name := range slices.Sorted(maps.Keys(bands)) {
		b := bands[name]
		fmt.Fprintf(out, "%8s  %5d  %10d  %5d  %7d\n", name, b.stops, b.recordings, b.named, b.recordings-b.named)
	}
	list(out, "Not whole", s.broken)
	list(out, "Not in stops.csv", s.unknown)
	printDevices(out, devices)
	printUnnamed(out, unnamed)
	if s.minutes > 0 {
		s.printPlan(out, forNothing)
	}
}

func list(out io.Writer, what string, files []string) {
	if len(files) > 0 {
		fmt.Fprintf(out, "%s: %s\n", what, strings.Join(files, ", "))
	}
}

func duration(ms int) string {
	minutes := ms / 60_000
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
}

// printDevices has a line for each model, the most frequent first.
func printDevices(out io.Writer, devices map[device][]*stop) {
	if len(devices) == 0 {
		return
	}
	fmt.Fprintln(out, "\nNamed by rtl_433\n    Band  Recordings  Devices  Model")
	keys := slices.SortedFunc(maps.Keys(devices), func(a, b device) int {
		return cmp.Or(len(devices[b])-len(devices[a]), cmp.Compare(a.band, b.band), cmp.Compare(a.model, b.model))
	})
	for _, key := range keys {
		ids := map[string]bool{}
		for _, stop := range devices[key] {
			for _, from := range stop.senders {
				if from.model == key.model {
					ids[from.id] = true
				}
			}
		}
		fmt.Fprintf(out, "%8s  %10d  %7d  %s\n", key.band, len(devices[key]), len(ids), key.model)
	}
}

// printUnnamed has a line for each band, with the recordings that are the most
// worth a look: strong ones come from nearby.
func printUnnamed(out io.Writer, unnamed map[string][]*stop) {
	if len(unnamed) == 0 {
		return
	}
	const most = 5
	fmt.Fprintln(out, "\nUnknown, the strongest first")
	for _, name := range slices.Sorted(maps.Keys(unnamed)) {
		stops := unnamed[name]
		slices.SortStableFunc(stops, func(a, b *stop) int { return b.strength - a.strength })
		var texts []string
		for _, stop := range stops[:min(most, len(stops))] {
			texts = append(texts, fmt.Sprintf("%s %d dBm", stop.file, stop.strength))
		}
		if len(stops) > most {
			texts = append(texts, fmt.Sprintf("and %d more", len(stops)-most))
		}
		fmt.Fprintf(out, "%8s  %s\n", name, strings.Join(texts, ", "))
	}
}

// printPlan has the numbers that settle the plan's open questions.
func (s *Scan) printPlan(out io.Writer, forNothing int) {
	m := s.last
	total := float64(max(1, m.ms))
	fmt.Fprintf(out, "\nFor the plan\n"+
		"  A round            %5.1f ms  at most 15\n"+
		"  Stops              %5.1f %%   of the time\n"+
		"  ... for nothing    %5.1f %%   under 10\n"+
		"  Longest tuning     %5.2f ms\n"+
		"  Lost recordings    %5d\n"+
		"  Lowest free memory %5d KB  at least 24\n",
		float64(m.ms-m.stopped)/float64(max(1, m.rounds)),
		100*float64(m.stopped)/total,
		100*float64(forNothing)/total,
		float64(m.tune)/1000, m.lost, m.least/1024)
}
