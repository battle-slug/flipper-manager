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

// read returns the date and time that the clock shows.
func (c *clock) read() []*flipperpb.Main {
	now := c.from.Add(max(0, time.Since(c.setAt)-c.held).Truncate(time.Second))
	return []*flipperpb.Main{{Content: &flipperpb.Main_SystemGetDatetimeResponse{SystemGetDatetimeResponse: &flipperpb.GetDateTimeResponse{Datetime: &flipperpb.DateTime{
		Hour: uint32(now.Hour()), Minute: uint32(now.Minute()), Second: uint32(now.Second()),
		Day: uint32(now.Day()), Month: uint32(now.Month()), Year: uint32(now.Year()), Weekday: uint32(now.Weekday()+6)%7 + 1,
	}}}}}
}
