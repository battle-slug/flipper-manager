package fakesignals

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"flippermanager/internal/signals"
)

// Decoder stands in for rtl_433. It knows the made-up thermometer and the door.
type Decoder struct {
	missing, broken atomic.Bool
}

// Set says how it is: "off" if nobody has installed it, "broken", or "on".
func (d *Decoder) Set(how string) {
	d.missing.Store(how == "off")
	d.broken.Store(how == "broken")
}

// Find is a signals.Finder.
func (d *Decoder) Find(context.Context) (signals.Decoder, error) {
	if d.broken.Load() {
		return nil, errors.New("rtl_433: exit status 1: a library is missing")
	}
	if d.missing.Load() {
		return nil, nil
	}
	return d, nil
}

// Version is the one that a page shows.
func (d *Decoder) Version() string { return "25.12" }

// Devices names a recording in the words of the real program.
func (d *Decoder) Devices(_ context.Context, r signals.Recording) ([]signals.Device, error) {
	switch {
	case r.Frequency == 345_000_000:
		return []signals.Device{{
			Model: "Honeywell-Security", Decoder: "Honeywell Door/Window Sensor, 2Gig DW10/DW11, RE208 repeater", Times: 1,
			Values: []signals.Value{value("id", 0x12345), value("state", `"open"`), value("battery_ok", 1)},
		}}, nil
	case r.Frequency == 433_920_000 && len(r.Lengths)%74 == 0 && slices.Max(r.Lengths) < 600:
		var bits uint64
		for i := 1; i < 72; i += 2 {
			bits <<= 1
			if -r.Lengths[i] > 1500 {
				bits |= 1
			}
		}
		tenths := int(int16(bits>>12<<4)) >> 4
		return []signals.Device{{
			Model: "Nexus-TH", Decoder: "Nexus, FreeTec NC-7345, NX-3980, Solight TE82S, TFA 30.3209 temperature/humidity sensor", Times: len(r.Lengths) / 74,
			Values: []signals.Value{
				value("id", bits>>28), value("channel", bits>>24&3+1), value("battery_ok", bits>>27&1),
				value("temperature_C", fmt.Sprintf("%.3f", float64(tenths)/10)), value("humidity", bits&0xFF),
			},
		}}, nil
	}
	return nil, nil
}

func value(name string, is any) signals.Value {
	return signals.Value{Name: name, Value: slices.Clone([]byte(fmt.Sprint(is)))}
}
