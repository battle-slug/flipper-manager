package signals

import (
	"cmp"
	"math"
	"slices"
)

// Shape is what the lengths of a recording say by themselves about its sender,
// without knowing the device.
type Shape struct {
	Packets int    `json:"packets"` // parts with long pauses between them, at least 1
	Same    int    `json:"same"`    // how many of them say the same, at least 1
	Step    int    `json:"step"`    // us, the shortest length of the pattern, 0 without one
	Coding  Coding `json:"coding"`
	Bits    int    `json:"bits"` // in one packet, about. 0 without a pattern
}

// Coding is how a sender turns bits into lengths.
type Coding string

const (
	NoCoding  Coding = "none"
	InPauses  Coding = "pauses"  // pulses are alike, and a long pause stands for another bit than a short one
	InPulses  Coding = "pulses"  // a long pulse stands for another bit than a short one
	InChanges Coding = "changes" // every bit is a change in its middle, as in Manchester code
	InLevels  Coding = "levels"  // every bit is on or off for one step
)

// fewestPulses is how many a packet needs before its pattern means anything.
const fewestPulses = 8

// finest is the shortest step in us that can be a sender's in AM. There the receiver
// looks only every 33 us, so noise has this step too. In FM it looks every 6.5 us, and
// what it takes for a length is always several of these.
const finest = 40

// Shape looks for packets, repetitions and a pattern. It also returns the packets
// as parts of the lengths, from and to. All but the last end with a long pause.
func (r Recording) Shape() (Shape, [][2]int) {
	packets, same, packet := split(r.Lengths)
	code, step, bits := coding(body(r.Lengths, packet))
	if !r.FM && step < finest {
		code, step, bits = NoCoding, 0, 0
	}
	return Shape{len(packets), same, step, code, bits}, packets
}

// split finds the pauses between packets. Nothing tells them from the pauses in a
// packet but the result: the right ones give the longest packets that are sent
// more than once. These make up at least half of the recording. Less is only a
// piece of a packet, such as the even pulses at its beginning.
//
// It returns the packets, how many of them say the same, and one of these. Without
// a repetition, that one is the longest.
func split(lengths []int) (packets [][2]int, same int, one [2]int) {
	var pauses []int
	for _, length := range lengths {
		if length < 0 {
			pauses = append(pauses, -length)
		}
	}
	slices.Sort(pauses)
	packets, same = cut(lengths, math.MaxInt), 1
	best := 0
	for i := 1; i < len(pauses); i++ {
		below, above := pauses[i-1], pauses[i]
		if above*10 < below*14 {
			continue
		}
		parts := cut(lengths, below)
		for i, part := range parts {
			size := part[1] - part[0]
			if size < 2*fewestPulses {
				continue
			}
			count := 1
			for _, other := range parts[i+1:] {
				if alike(body(lengths, part), body(lengths, other)) {
					count++
				}
			}
			if count > 1 && count*size*2 >= len(lengths) && count*size > best {
				best, packets, same, one = count*size, parts, count, part
			}
		}
		if best == 0 && above >= 3000 && above >= 3*below {
			packets = parts
		}
	}
	if best == 0 {
		one = slices.MaxFunc(packets, func(a, b [2]int) int { return cmp.Compare(a[1]-a[0], b[1]-b[0]) })
	}
	return packets, same, one
}

// cut ends a packet after every pause that is longer than this.
func cut(lengths []int, pause int) [][2]int {
	parts := [][2]int{{0, len(lengths)}}
	for i, length := range lengths {
		if last := &parts[len(parts)-1]; -length > pause && i+1 < len(lengths) {
			last[1] = i + 1
			parts = append(parts, [2]int{i + 1, len(lengths)})
		}
	}
	return parts
}

// body returns the lengths of a packet without the pause after it.
func body(lengths []int, packet [2]int) []int {
	part := lengths[packet[0]:packet[1]]
	if len(part) > 0 && part[len(part)-1] < 0 {
		return part[:len(part)-1]
	}
	return part
}

// alike reports whether two packets have the same lengths, but for the errors of a
// receiver.
func alike(a, b []int) bool {
	return slices.EqualFunc(a, b, func(a, b int) bool {
		return max(a-b, b-a) <= max(100, a/4, -a/4)
	})
}

// class is a group of lengths that are about the same.
type class struct{ low, high, sum, count int }

func (c class) mean() int { return c.sum / c.count }

// classes returns the one or two classes that most of the lengths belong to, the
// shorter one first, or nil if they are spread over more.
func classes(lengths []int) []class {
	lengths = slices.Sorted(slices.Values(lengths))
	var all []class
	for i, length := range lengths {
		if i == 0 || length-lengths[i-1] > 60 && length*10 > lengths[i-1]*13 {
			all = append(all, class{low: length})
		}
		last := &all[len(all)-1]
		last.high, last.sum, last.count = length, last.sum+length, last.count+1
	}
	slices.SortStableFunc(all, func(a, b class) int { return b.count - a.count })
	all = all[:min(2, len(all))]
	if len(all) == 2 && all[1].count == 1 {
		all = all[:1]
	}
	count := 0
	for _, c := range all {
		count += c.count
		if c.high > 2*c.low && c.high-c.low > 200 {
			return nil
		}
	}
	if count*5 < len(lengths)*4 {
		return nil
	}
	slices.SortFunc(all, func(a, b class) int { return a.low - b.low })
	return all
}

// steady reports whether at least four fifths of the lengths are about the same. The
// rest can be a wake-up, which has a beat of its own.
func steady(lengths []int) bool {
	return slices.ContainsFunc(classes(lengths), func(c class) bool { return c.count*5 >= len(lengths)*4 })
}

// coding finds the pattern of a packet, its step in us, and the number of its bits.
func coding(packet []int) (code Coding, step, bits int) {
	var on, off, sums []int
	total := 0
	for i, length := range packet {
		if length > 0 {
			on = append(on, length)
			if i+1 < len(packet) {
				sums = append(sums, length-packet[i+1])
			}
		} else {
			off = append(off, -length)
		}
		total += max(length, -length)
	}
	if len(on) < fewestPulses {
		return NoCoding, 0, 0
	}
	pulses, pauses := classes(on), classes(off)
	double := func(c []class) bool { return c[1].mean()*10 > c[0].mean()*15 && c[1].mean()*10 < c[0].mean()*26 }
	switch {
	case len(pulses) == 1 && len(pauses) == 2:
		return InPauses, pulses[0].mean(), pauses[0].count + pauses[1].count
	case len(pulses) == 2 && (len(pauses) == 1 || len(pauses) == 2 && steady(sums)):
		return InPulses, pulses[0].mean(), len(on)
	case len(pulses) == 2 && len(pauses) == 2 && double(pulses) && double(pauses):
		step := (pulses[0].mean() + pauses[0].mean()) / 2
		return InChanges, step, (total + step) / (2 * step)
	}
	if step := grid(packet); step > 0 {
		return InLevels, step, (total + step/2) / step
	}
	return NoCoding, 0, 0
}

// grid returns the step in us of which nearly all lengths are a multiple, or 0.
func grid(packet []int) int {
	var lengths []int
	for _, length := range packet {
		lengths = append(lengths, max(length, -length))
	}
	slices.Sort(lengths)
	shortest := lengths[:max(1, len(lengths)/10)]
	step := 0
	for _, length := range shortest {
		step += length
	}
	step = max(1, step/len(shortest))
	// The shortest ones are a little too short. All of one step give a better one.
	sum, count := 0, 0
	for _, length := range lengths {
		if length*2 < step*3 {
			sum, count = sum+length, count+1
		}
	}
	step = sum / max(1, count)
	fit := 0
	for _, length := range lengths {
		if times := (length + step/2) / max(1, step); max(length-times*step, times*step-length)*4 <= step {
			fit++
		}
	}
	if fit*100 < len(lengths)*85 {
		return 0
	}
	return step
}
