// Package signals reads what the Signal Scanner app saved on the SD card, and
// asks rtl_433, a program that knows many devices, who sent it.
package signals

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

// Recording is one .sub file of the app: how long a signal was on and off.
type Recording struct {
	Frequency int // Hz
	FM        bool
	Lengths   []int // us, negative for off
}

// isFM has the settings that the app records with, by their names in the file.
var isFM = map[string]bool{
	"FuriHalSubGhzPresetOok650Async":     false,
	"FuriHalSubGhzPreset2FSKDev476Async": true,
}

const (
	longestLength = 65535      // us, as in the app
	longestTotal  = 10_000_000 // us. The app stops after 3 s
)

// ReadRecording reads the text of a .sub file. It refuses one that isn't from
// the app, or that was cut off before its first length.
func ReadRecording(text string) (Recording, error) {
	var lengths []int
	total := 0
	fields := map[string]string{}
	for line := range strings.Lines(text) {
		key, value, found := strings.Cut(strings.TrimSpace(line), ": ")
		if !found {
			return Recording{}, fmt.Errorf("cannot read the line %q", line)
		}
		if key != "RAW_Data" {
			fields[key] = value
			continue
		}
		for word := range strings.FieldsSeq(value) {
			length, err := strconv.Atoi(word)
			if err != nil || length == 0 || max(length, -length) > longestLength {
				return Recording{}, fmt.Errorf("cannot read the length %q", word)
			}
			lengths = append(lengths, length)
			total += max(length, -length)
		}
	}
	frequency, err := strconv.Atoi(fields["Frequency"])
	fm, known := isFM[fields["Preset"]]
	if fields["Filetype"] != "Flipper SubGhz RAW File" || err != nil || !known {
		return Recording{}, errors.New("not a recording of the Signal Scanner")
	}
	if total == 0 || total > longestTotal {
		return Recording{}, fmt.Errorf("a recording of %d us", total)
	}
	return Recording{frequency, fm, lengths}, nil
}

const (
	sampleRate = 250_000 // a second
	lead, tail = 20_000, 30_000
	loud       = 9000   // of 32767
	noise      = 250    // without any, rtl_433 finds no level to compare with
	tone       = 3000   // Hz beside the middle, for AM
	deviation  = 47_600 // Hz up and down, for FM
	fmSilence  = 5000   // us. No device keeps still at one of its frequencies for longer
)

// Samples rebuilds what a radio receiver would have got: pairs of 16 bits,
// 250,000 a second, with silence around them. rtl_433 can read lengths as well,
// but takes them all for AM.
func (r Recording) Samples() []byte {
	var samples []byte
	random := rand.New(rand.NewPCG(1, 2)) // always the same
	phase, end, count := 0.0, 0, 0
	add := func(us int, level, frequency float64) {
		for end += us; count < end*(sampleRate/1000)/1000; count++ {
			phase += 2 * math.Pi * frequency / sampleRate
			for _, part := range []float64{math.Cos(phase), math.Sin(phase)} {
				sample := int16(level*part + noise*random.NormFloat64())
				samples = binary.LittleEndian.AppendUint16(samples, uint16(sample))
			}
		}
	}
	add(lead, 0, 0)
	for _, length := range r.Lengths {
		switch {
		case length > 0 && r.FM:
			add(length, loud, deviation)
		case length > 0:
			add(length, loud, tone)
		case r.FM && -length <= fmSilence:
			add(-length, loud, -deviation)
		default:
			add(-length, 0, 0)
		}
	}
	add(tail, 0, 0)
	return samples
}
