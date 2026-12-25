package signals_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"flippermanager/internal/signals"
)

// sender makes up signals, with the errors that a receiver adds.
type sender struct {
	*rand.Rand
	error   int // us, by which a length is too long or too short
	lengths []int
}

// newSender has the errors of the Flipper's receiver, which are smaller in FM.
func newSender(fm bool) *sender {
	s := &sender{Rand: rand.New(rand.NewPCG(3, 4)), error: 40}
	if fm {
		s.error = 7
	}
	return s
}

// add appends lengths in us, on and off in turns.
func (s *sender) add(lengths ...int) {
	for _, length := range lengths {
		length += s.IntN(2*s.error+1) - s.error
		if len(s.lengths)%2 == 1 {
			length = -length
		}
		s.lengths = append(s.lengths, length)
	}
}

// bits calls one for each bit, the highest first.
func bits(value uint64, count int, one func(bool)) {
	for i := count - 1; i >= 0; i-- {
		one(value>>i&1 == 1)
	}
}

// thermometer codes bits in its pauses and sends each packet several times.
func thermometer(s *sender, times int) {
	for range times {
		bits(0xA580D7F2D, 36, func(one bool) {
			if one {
				s.add(500, 2000)
			} else {
				s.add(500, 1000)
			}
		})
		s.add(500, 4000)
	}
}

// remote codes bits in its pulses.
func remote(s *sender, step, count, times int) {
	for range times {
		bits(0x5A5C31F0A5B7C9, count, func(one bool) {
			if one {
				s.add(3*step, step)
			} else {
				s.add(step, 3*step)
			}
		})
		s.add(step, 31*step)
	}
}

// halves sends 64 bits for each value, in levels of one or two steps, as
// Manchester code does.
func halves(s *sender, step int, values ...uint64) {
	var levels []bool
	for _, value := range values {
		bits(value, 64, func(one bool) { levels = append(levels, one, !one) })
	}
	run, last := 0, true
	for _, level := range levels {
		if level != last {
			s.add(run * step)
			run, last = 0, level
		}
		run++
	}
	s.add(run * step)
	if len(s.lengths)%2 == 1 {
		s.add(20_000)
	} else {
		s.lengths[len(s.lengths)-1] = -20_000
	}
}

// levels sends runs of up to four equal bits.
func levels(s *sender, step, count int) {
	for range count {
		s.add(step*(1+s.IntN(4)), step*(1+s.IntN(4)))
	}
	s.add(step, 36_000)
}

func hiss(s *sender, count int) {
	for i := range count {
		length := 30 + int(200*s.ExpFloat64())
		if i%2 == 1 {
			length = -length
		}
		s.lengths = append(s.lengths, length)
	}
}

func TestShape(t *testing.T) {
	for name, test := range map[string]struct {
		frequency int
		fm        bool
		send      func(*sender)
		packets   int
		same      int
		coding    signals.Coding
		bits      int
		step      int // us, about
	}{
		"a thermometer":                         {433920000, false, func(s *sender) { thermometer(s, 6) }, 6, 6, signals.InPauses, 36, 500},
		"the end of a thermometer's":            {433920000, false, func(s *sender) { thermometer(s, 3); s.lengths = s.lengths[32:] }, 3, 2, signals.InPauses, 36, 500},
		"a remote control":                      {433920000, false, func(s *sender) { remote(s, 350, 24, 5) }, 5, 5, signals.InPulses, 25, 350},
		"a garage door opener":                  {390000000, false, func(s *sender) { remote(s, 500, 10, 4) }, 4, 4, signals.InPulses, 11, 500},
		"a car key":                             {315000000, false, func(s *sender) { remote(s, 400, 66, 2) }, 2, 2, signals.InPulses, 67, 400},
		"a door contact":                        {345000000, false, func(s *sender) { halves(s, 250, 0xFFFE6A93C5D21B47) }, 1, 1, signals.InChanges, 64, 250},
		"a tyre":                                {315000000, true, func(s *sender) { halves(s, 100, 0xFFFE6A93C5D21B47) }, 1, 1, signals.InChanges, 64, 100},
		"a weather station":                     {915000000, true, func(s *sender) { levels(s, 200, 40) }, 1, 1, signals.InLevels, 0, 200},
		"two messages, the second longer":       {433920000, false, func(s *sender) { remote(s, 350, 12, 1); remote(s, 350, 24, 1) }, 2, 1, signals.InPulses, 25, 350},
		"a message three times without a pause": {433920000, false, func(s *sender) { halves(s, 500, 0xFFFF6A93C5D21B47, 0xFFFF6A93C5D21B47, 0xFFFF6A93C5D21B47) }, 1, 1, signals.InChanges, 192, 500},
		"an alarm sensor":                       {433920000, false, func(s *sender) { levels(s, 250, 30) }, 1, 1, signals.InLevels, 0, 250},
		"nothing but noise":                     {433920000, false, func(s *sender) { hiss(s, 200) }, 1, 1, signals.NoCoding, 0, 0},
		"too little to say":                     {433920000, false, func(s *sender) { s.add(500, 1000, 500, 2000, 500, 1000) }, 1, 1, signals.NoCoding, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSender(test.fm)
			test.send(s)
			got, packets := signals.Recording{Frequency: test.frequency, FM: test.fm, Lengths: s.lengths}.Shape()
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
	s := newSender(false)
	thermometer(s, 4)
	_, packets := signals.Recording{Frequency: 433920000, Lengths: s.lengths}.Shape()
	at := 0
	for _, packet := range packets {
		if packet[0] != at || packet[1] <= at {
			t.Errorf("a packet from %d to %d after %d", packet[0], packet[1], at)
		}
		at = packet[1]
	}
	if at != len(s.lengths) {
		t.Errorf("the packets end at %d of %d", at, len(s.lengths))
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
