package fakeflipper

import (
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
)

func setClock(id uint32, clock *flipperpb.DateTime) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_SystemSetDatetimeRequest{
		SystemSetDatetimeRequest: &flipperpb.SetDateTimeRequest{Datetime: clock},
	}}
}

func readClock(id uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_SystemGetDatetimeRequest{
		SystemGetDatetimeRequest: &flipperpb.GetDateTimeRequest{},
	}}
}

func clockShows(id uint32, clock *flipperpb.DateTime) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_SystemGetDatetimeResponse{
		SystemGetDatetimeResponse: &flipperpb.GetDateTimeResponse{Datetime: clock},
	}}
}

// The second begins when the clock is set, and the clock goes on from there.
func TestClockGoesOnFromWhereItWasSet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := openSession(t, New())
		time.Sleep(300 * time.Millisecond)
		m.request(setClock(5, &flipperpb.DateTime{Hour: 23, Minute: 59, Second: 59, Day: 28, Month: 2, Year: 2027, Weekday: 7}))
		m.expect(answered(5, flipperpb.CommandStatus_OK))
		time.Sleep(999 * time.Millisecond)
		m.request(readClock(6))
		m.expect(clockShows(6, &flipperpb.DateTime{Hour: 23, Minute: 59, Second: 59, Day: 28, Month: 2, Year: 2027, Weekday: 7}))
		time.Sleep(time.Millisecond)
		m.request(readClock(7))
		m.expect(clockShows(7, &flipperpb.DateTime{Day: 1, Month: 3, Year: 2027, Weekday: 1}))
	})
}

func TestClockIsHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.HoldClock(2 * time.Second)
		m := openSession(t, f)
		noon := &flipperpb.DateTime{Hour: 12, Day: 4, Month: 7, Year: 2026, Weekday: 6}
		m.request(setClock(5, noon))
		m.expect(answered(5, flipperpb.CommandStatus_OK))
		time.Sleep(2999 * time.Millisecond)
		m.request(readClock(6))
		m.expect(clockShows(6, noon))
		time.Sleep(time.Millisecond)
		m.request(readClock(7))
		m.expect(clockShows(7, &flipperpb.DateTime{Hour: 12, Second: 1, Day: 4, Month: 7, Year: 2026, Weekday: 6}))
	})
}

// The firmware refuses a time that its clock can't show.
func TestClockRefusesATimeItCannotShow(t *testing.T) {
	for name, clock := range map[string]*flipperpb.DateTime{
		"none":              nil,
		"before 2000":       {Hour: 23, Day: 31, Month: 12, Year: 1999, Weekday: 5},
		"after 2099":        {Day: 1, Month: 1, Year: 2100, Weekday: 5},
		"no such day":       {Day: 32, Month: 1, Year: 2026, Weekday: 7},
		"no day":            {Month: 1, Year: 2026, Weekday: 7},
		"no such month":     {Day: 1, Month: 13, Year: 2026, Weekday: 7},
		"no month":          {Day: 1, Year: 2026, Weekday: 7},
		"no such hour":      {Hour: 24, Day: 1, Month: 3, Year: 2026, Weekday: 7},
		"no such minute":    {Minute: 60, Day: 1, Month: 3, Year: 2026, Weekday: 7},
		"no such second":    {Second: 60, Day: 1, Month: 3, Year: 2026, Weekday: 7},
		"no day of a week":  {Day: 1, Month: 3, Year: 2026},
		"no such day of it": {Day: 1, Month: 3, Year: 2026, Weekday: 8},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := openSession(t, New())
				m.request(setClock(5, clock))
				m.expect(answered(5, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS))
			})
		})
	}
}

// Set My Watch is no app of the firmware's: it is there only once it is put there.
func TestSetWatchApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := openSession(t, f)
		m.request(start(5, setMyWatch.Path))
		m.expect(answered(5, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS))
		f.SetWatchApp(true)
		m.request(start(6, setMyWatch.Path))
		m.expect(answered(6, flipperpb.CommandStatus_OK))
		if got := f.OpenAppName(); got != "Set My Watch" {
			t.Errorf("the open app is %q, want Set My Watch", got)
		}
		f.ExitApp()
		f.SetWatchApp(false)
		m.request(start(7, setMyWatch.Path))
		m.expect(answered(7, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS))
	})
}

func TestTheOwnerSetsTheClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := New()
		to := time.Date(2026, 12, 25, 10, 52, 30, 0, time.UTC)
		fake.SetClock(to)
		time.Sleep(1900 * time.Millisecond)
		if got, want := fake.Clock(), to.Add(time.Second); !got.Equal(want) {
			t.Errorf("the clock shows %v, want %v", got, want)
		}
	})
}
