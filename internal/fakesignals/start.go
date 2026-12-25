package fakesignals

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Signal is what the app hears from one made-up device at one time.
type Signal struct {
	Band     string // MHz, as in the app's table
	FM       bool
	Strength int   // dBm
	Lengths  []int // us, negative for off. None: the app stopped for nothing
}

func signal(band string, fm bool, strength int, send func(*Sender)) Signal {
	s := NewSender(fm)
	send(s)
	return Signal{band, fm, strength, s.Lengths}
}

// Thermometer sends as the Nexus-TH does, 12 times the same. The coding is described
// at https://triq.org/rtl_433.
func Thermometer(celsius float64, humidity int) Signal {
	value := uint64(0xA58000F00) | uint64(int(celsius*10)&0xFFF)<<12 | uint64(humidity)
	return signal("433.92", false, -59, func(s *Sender) { s.InPauses(value, 12) })
}

// Disturb puts splinters of noise into a signal in AM, as a weak one has them: short
// pulses in its pauses, and short gaps in its pulses.
func Disturb(signal Signal) Signal {
	var lengths []int
	for i, length := range signal.Lengths {
		switch {
		case i%6 == 1:
			lengths = append(lengths, length/3, 40, length-length/3+40)
		case i%10 == 2:
			lengths = append(lengths, length/2, -40, length-length/2-40)
		default:
			lengths = append(lengths, length)
		}
	}
	signal.Lengths = lengths
	return signal
}

// Remote is a remote control that nobody knows.
func Remote() Signal {
	return signal("433.92", false, -48, func(s *Sender) { s.InPulses(350, 24, 5) })
}

// Garage is the remote control of a garage, with a code that changes. rtl_433 doesn't
// know it, because its wake-up is shorter than that of others.
func Garage(changes uint32) Signal {
	return signal("433.92", false, -46, func(s *Sender) {
		s.Press(KeeLoq{Step: 400, WakeUp: 10, Changes: changes, Number: 0x1234567, Button: 2}, 20)
	})
}

// Door is the sensor of an alarm system.
func Door() Signal {
	return signal("345.00", false, -71, func(s *Sender) { s.InChanges(250, 0xFFFE012345852741) })
}

// Tyre is a tyre that tells its pressure.
func Tyre() Signal {
	return signal("315.00", true, -80, func(s *Sender) { s.InChanges(100, 0xFFFE6A93C5D21B46) })
}

// Station is a weather station.
func Station() Signal {
	return signal("915.00", true, -76, func(s *Sender) { s.InLevels(200, 40) })
}

// Hiss is no device at all.
func Hiss() Signal {
	return signal("433.92", false, -84, func(s *Sender) { s.Hiss(200) })
}

// Nothing is a stop of the app after which nothing followed.
func Nothing(band string) Signal { return Signal{Band: band, Strength: -88} }

const folder = "/ext/apps_data/signal_scanner/"

// Start is one start of the app, with the folder that it fills.
type Start struct {
	began time.Time
	saved int
	files map[string]string // by their names in the folder
}

// NewStart begins a folder at this time of the Flipper's clock.
func NewStart(began time.Time) *Start {
	return &Start{began: began, files: map[string]string{
		"stops.csv":   "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file\n",
		"minutes.csv": "time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915\n",
	}}
}

// Began returns when it began, by the Flipper's clock.
func (s *Start) Began() time.Time { return s.began }

// Name is the folder's name.
func (s *Start) Name() string { return s.began.Format("2006-01-02_150405") }

// Hear adds a signal, this long after the start.
func (s *Start) Hear(after time.Duration, signal Signal) {
	mode, preset, strong, file, total := "AM", "FuriHalSubGhzPresetOok650Async", 0, "", 12_000
	if signal.FM {
		mode, preset = "FM", "FuriHalSubGhzPreset2FSKDev476Async"
	}
	if len(signal.Lengths) > 0 {
		total = 0
		for _, length := range signal.Lengths {
			total += max(length, -length)
		}
		s.saved++
		strong, file = 24+total/4000, fmt.Sprintf("%05d.sub", s.saved)
		var text strings.Builder
		// The first line is in two pieces, as docs/development.md says.
		fmt.Fprintf(&text, "Filetype: %s\nVersion: 1\nFrequency: %s0000\nPreset: %s\nProtocol: RAW\n",
			"Flipper SubGhz RAW File", strings.Replace(signal.Band, ".", "", 1), preset)
		for part := range slices.Chunk(signal.Lengths, 512) {
			fmt.Fprintf(&text, "RAW_Data: %s\n", strings.Trim(fmt.Sprint(part), "[]"))
		}
		s.files[file] = text.String()
	}
	s.files["stops.csv"] += fmt.Sprintf("%s,%d,%s,%s,%d,%d,%d,%d,%d,%s\n", s.began.Add(after).Format(time.TimeOnly), after.Milliseconds(),
		signal.Band, mode, signal.Strength, -100, total/1000, strong, len(signal.Lengths), file)
}

// Minute adds the line that the app writes every minute.
func (s *Start) Minute(after time.Duration) {
	s.files["minutes.csv"] += fmt.Sprintf("%s,%d,%d,%d,861,%d,0,61000,51200,-101,-99,-99,-99,-101,-101\n",
		s.began.Add(after).Format(time.TimeOnly), after.Milliseconds(), after.Milliseconds()/12, after.Milliseconds()/100, s.saved)
}

// Files returns the folder's files by their paths on the SD card.
func (s *Start) Files() map[string]string {
	files := map[string]string{}
	for name, text := range s.files {
		files[folder+s.Name()+"/"+name] = text
	}
	return files
}

// Now is when the evening is read, by the Flipper's clock.
var Now = time.Date(2026, 12, 25, 10, 52, 30, 0, time.UTC)

// Evening is what is on the SD card after two starts of the app. It is still
// listening in the second.
func Evening() map[string]string {
	night := NewStart(time.Date(2026, 12, 24, 22, 0, 0, 0, time.UTC))
	night.Hear(time.Hour, Tyre())
	night.Hear(2*time.Hour, Station())
	night.Minute(8 * time.Hour)

	today := NewStart(time.Date(2026, 12, 25, 10, 42, 7, 0, time.UTC))
	for _, heard := range []struct {
		after  int // s
		signal Signal
	}{
		{30, Thermometer(-3.5, 80)}, {73, Nothing("315.00")}, {115, Remote()}, {186, Door()}, {283, Nothing("868.35")},
		{315, Station()}, {420, Hiss()}, {503, Tyre()}, {570, Thermometer(21.5, 45)},
	} {
		today.Hear(time.Duration(heard.after)*time.Second, heard.signal)
	}
	today.files["00006.sub"] = today.files["00006.sub"][:60] // the battery was empty
	today.Minute(10 * time.Minute)

	files := night.Files()
	maps.Copy(files, today.Files())
	return files
}
