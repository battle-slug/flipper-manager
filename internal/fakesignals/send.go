// Package fakesignals makes up what the Signal Scanner app records, for tests and
// for work on the page: devices that send like real ones, the folders that the app
// writes, and a stand-in for rtl_433.
package fakesignals

import "math/rand/v2"

// Sender makes up a signal, with the errors that a receiver adds. These are the
// same each time.
type Sender struct {
	Lengths []int // us, negative for off

	chance *rand.Rand
	fm     bool
	error  int // us, by which a length is too long or too short
}

// NewSender has the errors of the Flipper's receiver, which are smaller in FM.
func NewSender(fm bool) *Sender {
	s := &Sender{chance: rand.New(rand.NewPCG(3, 4)), fm: fm, error: 40}
	if fm {
		s.error = 7
	}
	return s
}

// Add appends lengths in us, on and off in turns.
func (s *Sender) Add(lengths ...int) {
	for _, length := range lengths {
		length += s.chance.IntN(2*s.error+1) - s.error
		if len(s.Lengths)%2 == 1 {
			length = -length
		}
		s.Lengths = append(s.Lengths, length)
	}
}

// bits calls one for each bit, the highest first.
func bits(value uint64, count int, one func(bool)) {
	for i := count - 1; i >= 0; i-- {
		one(value>>i&1 == 1)
	}
}

// InPauses sends 36 bits as short and long pauses, as many thermometers do, and the
// whole several times.
func (s *Sender) InPauses(value uint64, times int) {
	for range times {
		bits(value, 36, func(one bool) {
			if one {
				s.Add(500, 2000)
			} else {
				s.Add(500, 1000)
			}
		})
		s.Add(500, 4000)
	}
}

// InPulses sends up to 64 bits as short and long pulses, as remote controls do, and
// the whole several times.
func (s *Sender) InPulses(step, count, times int) {
	for range times {
		bits(0x5A5C31F0A5B7C9, count, func(one bool) {
			if one {
				s.Add(3*step, step)
			} else {
				s.Add(step, 3*step)
			}
		})
		s.Add(step, 31*step)
	}
}

// KeeLoq is what a remote control with a KeeLoq chip says, the form of which is
// public. No remote control has this one's numbers.
type KeeLoq struct {
	Step    int    // us
	WakeUp  int    // even pulses at the beginning
	Changes uint32 // the encrypted part, another one with every press
	Number  uint32 // of the remote control, 28 bits
	Button  int    // 4 bits
	State   int    // 1: the battery is low, 2: the button is still pressed
}

// Press sends it as often as this, for as long as the button is pressed.
func (s *Sender) Press(k KeeLoq, times int) {
	for range times {
		for range k.WakeUp - 1 {
			s.Add(k.Step, k.Step)
		}
		s.Add(k.Step, 10*k.Step)
		word := uint64(k.Button)<<60 | uint64(k.Number)<<32 | uint64(k.Changes)
		for bit := range 66 { // the lowest one first
			one, pause := word>>bit&1 == 1, 0
			if bit >= 64 {
				one = k.State>>(bit-64)&1 == 1
			}
			if bit == 65 {
				pause = 36 * k.Step
			}
			if one {
				s.Add(k.Step, 2*k.Step+pause)
			} else {
				s.Add(2*k.Step, k.Step+pause)
			}
		}
	}
}

// InChanges sends 64 bits for each value, in levels of one or two steps, as
// Manchester code does.
func (s *Sender) InChanges(step int, values ...uint64) {
	var levels []bool
	for _, value := range values {
		bits(value, 64, func(one bool) { levels = append(levels, one, !one) })
	}
	run, last := 0, true
	for _, level := range levels {
		if level != last {
			s.Add(run * step)
			run, last = 0, level
		}
		run++
	}
	s.Add(run * step)
	if len(s.Lengths)%2 == 1 {
		s.Add(20_000)
	} else {
		s.Lengths[len(s.Lengths)-1] = -20_000
	}
}

// InLevels sends runs of up to four equal bits, as weather stations do.
func (s *Sender) InLevels(step, count int) {
	for range count {
		s.Add(step*(1+s.chance.IntN(4)), step*(1+s.chance.IntN(4)))
	}
	s.Add(step, 36_000)
}

// Hiss is what a receiver makes of no signal at all. It looks only every 33 us in AM,
// and every 6.5 us in FM, so all lengths are a multiple of that.
func (s *Sender) Hiss(count int) {
	step, fewest, more := 33.0, 1, 6.0
	if s.fm {
		step, fewest, more = 6.5, 3, 11
	}
	for i := range count {
		length := int(step * float64(fewest+int(more*s.chance.ExpFloat64())))
		if i%2 == 1 {
			length = -length
		}
		s.Lengths = append(s.Lengths, length)
	}
}
