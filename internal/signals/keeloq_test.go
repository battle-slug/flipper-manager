package signals_test

import (
	"fmt"
	"slices"
	"testing"

	"flippermanager/internal/fakesignals"
	"flippermanager/internal/signals"
)

// said is what a KeeLoq remote control says, in one line.
func said(devices []signals.Device) (lines []string) {
	for _, d := range devices {
		line := fmt.Sprintf("%s %d:", d.Model, d.Times)
		for _, v := range d.Values {
			line += fmt.Sprintf(" %s=%s", v.Name, v.Value)
		}
		lines = append(lines, line)
	}
	return lines
}

func TestKeeLoq(t *testing.T) {
	const first = ` id="1234567" battery_ok=1 button=1 repeat=0 encrypted="9A3C51E6"`
	again := garage
	again.Changes, again.Button = 0x0F1E2D3C, 9
	for name, test := range map[string]struct {
		send func(*fakesignals.Sender)
		want []string
	}{
		"a press": {func(s *fakesignals.Sender) { s.Press(garage, 9) }, []string{"KeeLoq remote 9:" + first}},
		"once":    {func(s *fakesignals.Sender) { s.Press(garage, 1) }, []string{"KeeLoq remote 1:" + first}},
		"without its beginning and its end": {func(s *fakesignals.Sender) {
			s.Press(garage, 4)
			s.Lengths = s.Lengths[60 : len(s.Lengths)-60]
		}, []string{"KeeLoq remote 2:" + first}},
		"in the middle of noise": {func(s *fakesignals.Sender) {
			s.Hiss(100)
			s.Press(garage, 2)
			s.Hiss(100)
		}, []string{"KeeLoq remote 2:" + first}},
		"a longer wake-up": {func(s *fakesignals.Sender) {
			k := garage
			k.WakeUp = 16
			s.Press(k, 3)
		}, []string{"KeeLoq remote 3:" + first}},
		"a quick one": {func(s *fakesignals.Sender) {
			k := garage
			k.Step = 200
			s.Press(k, 3)
		}, []string{"KeeLoq remote 3:" + first}},
		"two presses": {func(s *fakesignals.Sender) {
			s.Press(garage, 3)
			s.Press(again, 2)
		}, []string{"KeeLoq remote 3:" + first, `KeeLoq remote 2: id="1234567" battery_ok=1 button=12 repeat=0 encrypted="0F1E2D3C"`}},
		"a low battery": {func(s *fakesignals.Sender) {
			k := garage
			k.State = 1
			s.Press(k, 1)
		}, []string{`KeeLoq remote 1: id="1234567" battery_ok=0 button=1 repeat=0 encrypted="9A3C51E6"`}},
		"a button that is held": {func(s *fakesignals.Sender) {
			k := garage
			k.State = 2
			s.Press(k, 1)
		}, []string{`KeeLoq remote 1: id="1234567" battery_ok=1 button=1 repeat=1 encrypted="9A3C51E6"`}},
		"an even row is no message": {func(s *fakesignals.Sender) {
			k := garage
			k.Changes, k.Number, k.Button = 0xFFFFFFFF, 0xFFFFFFF, 15
			s.Press(k, 3)
		}, nil},
		"a row of zeros is no message": {func(s *fakesignals.Sender) {
			s.Press(fakesignals.KeeLoq{Step: 400, WakeUp: 10}, 3)
		}, nil},
		"no wake-up": {func(s *fakesignals.Sender) {
			k := garage
			k.WakeUp = 3
			s.Press(k, 3)
		}, nil},
		"a thermometer":            {func(s *fakesignals.Sender) { s.InPauses(0xA580D7F2D, 6) }, nil},
		"a remote with fixed code": {func(s *fakesignals.Sender) { s.InPulses(350, 24, 5) }, nil},
		"noise":                    {func(s *fakesignals.Sender) { s.Hiss(2000) }, nil},
		"nothing":                  {func(*fakesignals.Sender) {}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := fakesignals.NewSender(false)
			test.send(s)
			got := signals.Recording{Frequency: 433920000, Lengths: s.Lengths}.KeeLoq()
			if !slices.Equal(said(got), test.want) {
				t.Errorf("read %q, want %q", said(got), test.want)
			}
		})
	}
}

// Each of these is a press with one length that no KeeLoq remote control sends.
func TestAlmostKeeLoq(t *testing.T) {
	for name, change := range map[string]struct{ at, to int }{
		"a pause too short before the message":  {19, -1700},
		"a pause too long before the message":   {19, -9000},
		"a wake-up pulse too long":              {8, 1500},
		"a wake-up pause too long":              {9, -1500},
		"a pulse too long in the message":       {60, 2000},
		"a pause too long in the message":       {61, -2500},
		"a pulse and a pause too short in it":   {60, 100},
		"a message that goes on after 66 bits":  {151, -900},
		"a message with less than 66 bits":      {101, -9000},
		"steps that are too long for a KeeLoq":  {-1, 5},
		"steps that are too short for a KeeLoq": {-1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := fakesignals.NewSender(false)
			s.Press(garage, 1)
			if change.at >= 0 {
				s.Lengths[change.at] = change.to
			}
			for i := range s.Lengths {
				if change.at < 0 && change.to > 0 {
					s.Lengths[i] *= change.to
				} else if change.at < 0 {
					s.Lengths[i] /= 10
				}
			}
			if got := (signals.Recording{Frequency: 433920000, Lengths: s.Lengths}).KeeLoq(); len(got) > 0 {
				t.Errorf("read %q", said(got))
			}
		})
	}
}
