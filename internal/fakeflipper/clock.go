package fakeflipper

import (
	"time"

	"flippermanager/internal/flipperpb"
)

// clock is the Flipper's clock. It begins a second when it is set.
type clock struct {
	from  time.Time     // what it was set to, as if that were UTC
	setAt time.Time     // when
	held  time.Duration // how long it then stands still
}

// HoldClock makes the Flipper's clock stand still for this long after it is set.
// The real one runs at once.
func (f *Flipper) HoldClock(d time.Duration) { f.update(func() { f.clock.held = d }) }

// SetClock sets the Flipper's clock, as its owner does in the settings. The time
// counts as if it were UTC.
func (f *Flipper) SetClock(to time.Time) {
	f.update(func() { f.clock.from, f.clock.setAt = to, time.Now() })
}

// Clock returns what the Flipper's clock shows.
func (f *Flipper) Clock() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clock.now()
}

// set sets the clock, unless it can't show the time. The firmware checks no more.
func (c *clock) set(to *flipperpb.DateTime) []*flipperpb.Main {
	if to.GetYear() < 2000 || to.GetYear() > 2099 || to.GetMonth() < 1 || to.GetMonth() > 12 || to.GetDay() < 1 || to.GetDay() > 31 ||
		to.GetHour() > 23 || to.GetMinute() > 59 || to.GetSecond() > 59 || to.GetWeekday() < 1 || to.GetWeekday() > 7 {
		return status(flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS)
	}
	c.from = time.Date(int(to.Year), time.Month(to.Month), int(to.Day), int(to.Hour), int(to.Minute), int(to.Second), 0, time.UTC)
	c.setAt = time.Now()
	return status(flipperpb.CommandStatus_OK)
}

func (c *clock) now() time.Time {
	return c.from.Add(max(0, time.Since(c.setAt)-c.held).Truncate(time.Second))
}

// read returns the date and time that the clock shows.
func (c *clock) read() []*flipperpb.Main {
	now := c.now()
	return []*flipperpb.Main{{Content: &flipperpb.Main_SystemGetDatetimeResponse{SystemGetDatetimeResponse: &flipperpb.GetDateTimeResponse{Datetime: &flipperpb.DateTime{
		Hour: uint32(now.Hour()), Minute: uint32(now.Minute()), Second: uint32(now.Second()),
		Day: uint32(now.Day()), Month: uint32(now.Month()), Year: uint32(now.Year()), Weekday: uint32(now.Weekday()+6)%7 + 1,
	}}}}}
}
