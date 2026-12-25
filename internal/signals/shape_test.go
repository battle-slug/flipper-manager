package signals_test

import (
	"slices"
	"testing"

	"flippermanager/internal/fakesignals"
	"flippermanager/internal/signals"
)

// garage is a made-up remote control. The wake-up of real ones has 10 to 16 pulses.
var garage = fakesignals.KeeLoq{Step: 400, WakeUp: 10, Changes: 0x9A3C51E6, Number: 0x1234567, Button: 2}

func TestShape(t *testing.T) {
	for name, test := range map[string]struct {
		frequency int
		fm        bool
		send      func(*fakesignals.Sender)
		packets   int
		same      int
		coding    signals.Coding
		bits      int
		step      int // us, about
	}{
		"a thermometer":              {433920000, false, func(s *fakesignals.Sender) { s.InPauses(0xA580D7F2D, 6) }, 6, 6, signals.InPauses, 36, 500},
		"the end of a thermometer's": {433920000, false, func(s *fakesignals.Sender) { s.InPauses(0xA580D7F2D, 3); s.Lengths = s.Lengths[32:] }, 3, 2, signals.InPauses, 36, 500},
		"a remote control":           {433920000, false, func(s *fakesignals.Sender) { s.InPulses(350, 24, 5) }, 5, 5, signals.InPulses, 25, 350},
		"a garage door opener":       {390000000, false, func(s *fakesignals.Sender) { s.InPulses(500, 10, 4) }, 4, 4, signals.InPulses, 11, 500},
		"a car key":                  {315000000, false, func(s *fakesignals.Sender) { s.InPulses(400, 66, 2) }, 2, 2, signals.InPulses, 67, 400},
		// Pulse and pause are 3 steps together, but not in the wake-up before them.
		"a garage remote with a changing code": {433920000, false, func(s *fakesignals.Sender) { s.Press(garage, 9) }, 9, 9, signals.InPulses, 76, 400},
		"a door contact":                       {345000000, false, func(s *fakesignals.Sender) { s.InChanges(250, 0xFFFE6A93C5D21B47) }, 1, 1, signals.InChanges, 64, 250},
		"a tyre":                               {315000000, true, func(s *fakesignals.Sender) { s.InChanges(100, 0xFFFE6A93C5D21B47) }, 1, 1, signals.InChanges, 64, 100},
		"a weather station":                    {915000000, true, func(s *fakesignals.Sender) { s.InLevels(200, 40) }, 1, 1, signals.InLevels, 0, 200},
		"a fast weather station":               {868350000, true, func(s *fakesignals.Sender) { s.InLevels(58, 40) }, 1, 1, signals.InLevels, 0, 58},
		"a fast meter":                         {868350000, true, func(s *fakesignals.Sender) { s.InLevels(31, 40) }, 1, 1, signals.InLevels, 0, 31},
		"two messages, the second longer":      {433920000, false, func(s *fakesignals.Sender) { s.InPulses(350, 12, 1); s.InPulses(350, 24, 1) }, 2, 1, signals.InPulses, 25, 350},
		"a message three times without a pause": {433920000, false, func(s *fakesignals.Sender) {
			s.InChanges(500, 0xFFFF6A93C5D21B47, 0xFFFF6A93C5D21B47, 0xFFFF6A93C5D21B47)
		}, 1, 1, signals.InChanges, 192, 500},
		"an alarm sensor":   {433920000, false, func(s *fakesignals.Sender) { s.InLevels(250, 30) }, 1, 1, signals.InLevels, 0, 250},
		"nothing but noise": {433920000, false, func(s *fakesignals.Sender) { s.Hiss(200) }, 1, 1, signals.NoCoding, 0, 0},
		"noise in FM":       {868350000, true, func(s *fakesignals.Sender) { s.Hiss(200) }, 1, 1, signals.NoCoding, 0, 0},
		"too little to say": {433920000, false, func(s *fakesignals.Sender) { s.Add(500, 1000, 500, 2000, 500, 1000) }, 1, 1, signals.NoCoding, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := fakesignals.NewSender(test.fm)
			test.send(s)
			got, packets := signals.Recording{Frequency: test.frequency, FM: test.fm, Lengths: s.Lengths}.Shape()
			if len(packets) != test.packets || got.Packets != test.packets || got.Same != test.same {
				t.Errorf("%d packets, %d the same, want %d and %d: %v", got.Packets, got.Same, test.packets, test.same, packets)
			}
			if got.Coding != test.coding {
				t.Errorf("coded %q, want %q", got.Coding, test.coding)
			}
			// Half a bit can be lost in the pause after a packet.
			if test.coding != signals.InLevels && (got.Bits < test.bits-1 || got.Bits > test.bits) {
				t.Errorf("%d bits, want %d", got.Bits, test.bits)
			}
			if got.Step < test.step*9/10 || got.Step > test.step*11/10 {
				t.Errorf("a step of %d us, want about %d", got.Step, test.step)
			}
		})
	}
}

// The packets are parts of the lengths, in their order and without gaps.
func TestPacketsCoverTheRecording(t *testing.T) {
	s := fakesignals.NewSender(false)
	s.InPauses(0xA580D7F2D, 4)
	_, packets := signals.Recording{Frequency: 433920000, Lengths: s.Lengths}.Shape()
	at := 0
	for _, packet := range packets {
		if packet[0] != at || packet[1] <= at {
			t.Errorf("a packet from %d to %d after %d", packet[0], packet[1], at)
		}
		at = packet[1]
	}
	if at != len(s.Lengths) {
		t.Errorf("the packets end at %d of %d", at, len(s.Lengths))
	}
}

// A recording can hold anything. Nothing may crash.
func FuzzShape(f *testing.F) {
	f.Add([]byte{5, 10, 5, 20, 5, 10}, false)
	f.Fuzz(func(t *testing.T, raw []byte, fm bool) {
		var lengths []int
		for i, b := range raw {
			length := (int(b) + 1) * 40
			if i%2 == 1 {
				length = -length
			}
			lengths = append(lengths, length)
		}
		_, packets := signals.Recording{Frequency: 433920000, FM: fm, Lengths: lengths}.Shape()
		if len(lengths) > 0 && !slices.ContainsFunc(packets, func(p [2]int) bool { return p[1] == len(lengths) }) {
			t.Errorf("%v: no packet has the end: %v", lengths, packets)
		}
	})
}
