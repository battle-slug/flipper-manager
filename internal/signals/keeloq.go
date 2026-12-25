package signals

import (
	"encoding/json"
	"fmt"
	"math"
)

// KeeLoq is the code of the chips in very many remote controls for garages and
// gates, and in car keys. rtl_433 knows it only after a wake-up of exactly 12
// pulses, and some remotes send 10. Its form is public, in the data sheets of
// Microchip's HCS200, HCS300 and HCS301:
//
//   - a wake-up of even pulses, one step on and one step off,
//   - a pause of about 10 steps,
//   - 66 bits of 3 steps, the lowest one first. A 1 is on for one step, and a 0 for
//     two. These are 32 encrypted bits, 28 for the number of the remote control, 4
//     for its buttons, one for a low battery, and one for a repetition,
//   - a long pause. Then all of it comes again while the button is pressed.
const (
	keeLoqWakeUp = 6 // pulses that have to be there. The first ones may be missing
	keeLoqBits   = 66
	keeLoqName   = "KeeLoq remote"
	keeLoqAbout  = "remote controls with a KeeLoq chip, such as Microchip HCS200, HCS300 and HCS301"
)

// KeeLoq returns the remote controls with such a chip in a recording, and what they
// say.
func (r Recording) KeeLoq() []Device {
	var devices []Device
	for i := range r.Lengths {
		if device, ok := keeLoq(r.Lengths[i:]); ok {
			devices = hear(devices, device)
		}
	}
	return devices
}

// keeLoq reads the message at the beginning of these lengths, if there is one.
func keeLoq(lengths []int) (device Device, ok bool) {
	const start, size = 2 * keeLoqWakeUp, 2*keeLoqBits - 1 // the last pause is long
	if len(lengths) < start+size || lengths[0] < 0 {
		return Device{}, false
	}
	message := lengths[start : start+size]
	total := 0
	for _, length := range message[:size-1] {
		total += max(length, -length)
	}
	step := total / (3 * (keeLoqBits - 1))
	if step < 80 || step > 900 { // us
		return Device{}, false
	}
	between := func(length int, least, most float64) bool {
		steps := math.Abs(float64(length)) / float64(step)
		return least <= steps && steps <= most
	}
	for _, length := range lengths[:start-1] {
		if !between(length, 0.6, 1.4) {
			return Device{}, false
		}
	}
	if !between(lengths[start-1], 6, 14) || len(lengths) > start+size && between(lengths[start+size], 0, 6) {
		return Device{}, false
	}
	var word [keeLoqBits]uint64
	for i := range word {
		on := message[2*i]
		switch {
		case between(on, 0.6, 1.4):
			word[i] = 1
		case !between(on, 1.6, 2.4):
			return Device{}, false
		}
		if i < keeLoqBits-1 && !between(on-message[2*i+1], 2.6, 3.4) {
			return Device{}, false
		}
	}
	number := func(from, count int) (n uint64) {
		for i := range count {
			n |= word[from+i] << i
		}
		return n
	}
	if all := number(0, 64); all == 0 || all == math.MaxUint64 {
		return Device{}, false // an even row
	}
	value := func(name, format string, is uint64) Value {
		return Value{name, json.RawMessage(fmt.Sprintf(format, is))}
	}
	return Device{Model: keeLoqName, Decoder: keeLoqAbout, Own: true, Times: 1, Values: []Value{
		value("id", `"%07X"`, number(32, 28)),
		value("battery_ok", "%d", 1-word[64]),
		value("button", "%d", number(61, 3)|word[60]<<3), // the chip calls them S3, S0, S1 and S2
		value("repeat", "%d", word[65]),
		value("encrypted", `"%08X"`, number(0, 32)),
	}}, true
}
