package signals

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// ErrOtherVersion means that a table has other columns than the app writes.
var ErrOtherVersion = errors.New("signals: this table is not from this version of the app")

// The first lines of the two tables.
const (
	stopsHeader   = "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file"
	minutesHeader = "time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915"
)

// Signal is a line of stops.csv: a moment in which a band was louder than its own
// silence, and what became of its recording.
type Signal struct {
	Time     string `json:"time"` // of day, by the Flipper's clock, as 10:42:08
	MS       int    `json:"ms"`   // since the app's start
	Band     string `json:"band"` // MHz, as 433.92
	FM       bool   `json:"fm"`
	Strength int    `json:"strength"` // dBm, the strongest
	Quiet    int    `json:"quiet"`    // dBm, the band's silence
	Length   int    `json:"length"`   // ms
	Strong   int    `json:"strong"`   // how many of the readings of its strength were above the silence
	Lengths  int    `json:"lengths"`  // pulses and pauses
	File     string `json:"file"`     // the name of the recording, as 00001, or empty without one

	State   State    `json:"state"`   // of the recording, empty without one
	Shape   *Shape   `json:"shape"`   // nil until it is read
	Devices []Device `json:"devices"` // that rtl_433 has named, never nil
}

// State says whether a recording has been read.
type State string

const (
	Waiting State = "waiting"
	Read    State = "read"
	Broken  State = "broken" // cut off, deleted, or not from the app
)

// Totals is the last line of minutes.csv: what the app has counted since its start.
type Totals struct {
	MS      int   `json:"ms"`
	Rounds  int   `json:"rounds"`
	Stopped int   `json:"stopped"` // ms, for all signals together
	Tune    int   `json:"tune"`    // us, the longest change of the band
	Saved   int   `json:"saved"`   // recordings
	Lost    int   `json:"lost"`    // recordings without a free place in memory
	Free    int   `json:"free"`    // bytes of memory
	Least   int   `json:"least"`   // the lowest of that
	Quiet   []int `json:"quiet"`   // dBm, the silence of 315, 345, 390, 433.92, 868.35 and 915 MHz
}

var (
	timeOfDay = regexp.MustCompile(`^\d\d:\d\d:\d\d$`)
	megahertz = regexp.MustCompile(`^\d{3}\.\d\d$`)
	subFile   = regexp.MustCompile(`^(\d{5}\.sub)?$`)
)

// table gives the fields of each line but the first to add, and returns how many
// make no sense. A last line without its end was cut off when the Flipper stopped,
// or is being written, and is left out.
func table(text, header string, add func(fields []string) error) (bad int, err error) {
	whole := text[:strings.LastIndexByte(text, '\n')+1]
	first, lines, _ := strings.Cut(whole, "\n")
	if first != header {
		return 0, ErrOtherVersion
	}
	for line := range strings.Lines(lines) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), ",")
		if len(fields) != strings.Count(header, ",")+1 || add(fields) != nil {
			bad++
		}
	}
	return bad, nil
}

// numbers reads fields that are whole numbers.
func numbers(fields ...string) (values []int, err error) {
	for _, field := range fields {
		value, wrong := strconv.Atoi(field)
		values, err = append(values, value), errors.Join(err, wrong)
	}
	return values, err
}

// readStops reads stops.csv, the oldest signal first.
func readStops(text string) (signals []Signal, bad int, err error) {
	bad, err = table(text, stopsHeader, func(f []string) error {
		n, err := numbers(f[1], f[4], f[5], f[6], f[7], f[8])
		if !timeOfDay.MatchString(f[0]) || !megahertz.MatchString(f[2]) || f[3] != "AM" && f[3] != "FM" || !subFile.MatchString(f[9]) {
			err = ErrOtherVersion
		}
		if err == nil {
			signals = append(signals, Signal{
				Time: f[0], MS: n[0], Band: f[2], FM: f[3] == "FM", Strength: n[1], Quiet: n[2], Length: n[3], Strong: n[4], Lengths: n[5],
				File: strings.TrimSuffix(f[9], ".sub"), Devices: []Device{},
			})
		}
		return err
	})
	return signals, bad, err
}

// readMinutes reads the last line of minutes.csv. It is nil in the first minute.
func readMinutes(text string) (totals *Totals, bad int, err error) {
	bad, err = table(text, minutesHeader, func(f []string) error {
		n, err := numbers(f[1:]...)
		if err == nil {
			totals = &Totals{MS: n[0], Rounds: n[1], Stopped: n[2], Tune: n[3], Saved: n[4], Lost: n[5], Free: n[6], Least: n[7], Quiet: n[8:]}
		}
		return err
	})
	return totals, bad, err
}
