package session

import (
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
)

// clockReply is the Flipper's answer to a question about its clock.
func clockReply(id uint32, clock *flipperpb.DateTime) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_SystemGetDatetimeResponse{
		SystemGetDatetimeResponse: &flipperpb.GetDateTimeResponse{Datetime: clock},
	}}
}

// The Flipper gets the date and time as they are in the zone of the time it is
// set to. It counts the days of the week from Monday, 1, to Sunday, 7.
func TestSetClockSendsTheTimeInItsZone(t *testing.T) {
	for _, test := range []struct {
		name string
		to   time.Time
		want string // field 37 with the date and time
	}{
		{"Sunday", time.Date(2026, 3, 1, 23, 4, 5, 0, time.FixedZone("", 5*3600+45*60)),
			"\x16\x08\x02\xaa\x02\x11\x0a\x0f\x08\x17\x10\x04\x18\x05\x20\x01\x28\x03\x30\xea\x0f\x38\x07"},
		{"Monday", time.Date(2026, 3, 2, 23, 4, 5, 0, time.UTC),
			"\x16\x08\x02\xaa\x02\x11\x0a\x0f\x08\x17\x10\x04\x18\x05\x20\x02\x28\x03\x30\xea\x0f\x38\x01"},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (any, error) { return nil, s.SetClock(t.Context(), test.to) })
				f.mustGet(test.want)
				mustStillWait(t, answer)
				f.send(message(status(2, flipperpb.CommandStatus_OK)))
				if _, err := mustReturn(t, answer); err != nil {
					t.Errorf("SetClock = %v, want nil", err)
				}
			})
		})
	}
}

func TestSetClockIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) { return nil, s.SetClock(t.Context(), time.Now()) })
		synctest.Wait()
		f.send(message(status(2, flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS)))
		_, err := mustReturn(t, answer)
		if want := "session: set the clock: the Flipper answered ERROR_INVALID_PARAMETERS"; err == nil || err.Error() != want {
			t.Errorf("SetClock = %v, want %q", err, want)
		}
	})
}

// The Flipper knows no zones, so its time comes back as if it were UTC.
func TestClockReadsTheTimeAsUTC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) { return s.Clock(t.Context()) })
		f.mustGet("\x05\x08\x02\x9a\x02\x00") // field 35, empty
		f.send(message(clockReply(2, &flipperpb.DateTime{Hour: 23, Minute: 4, Second: 5, Day: 1, Month: 3, Year: 2026, Weekday: 7})))
		got, err := mustReturn(t, answer)
		if want := time.Date(2026, 3, 1, 23, 4, 5, 0, time.UTC); got != want || err != nil {
			t.Errorf("Clock = %v, %v, want %v", got, err, want)
		}
	})
}

func TestClockWithoutATimeIsAnError(t *testing.T) {
	for name, reply := range map[string]*flipperpb.Main{
		"no time": clockReply(2, nil),
		"refused": status(2, flipperpb.CommandStatus_ERROR_NOT_IMPLEMENTED),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (any, error) { return s.Clock(t.Context()) })
				synctest.Wait()
				f.send(message(reply))
				if got, err := mustReturn(t, answer); err == nil || !got.(time.Time).IsZero() {
					t.Errorf("Clock = %v, %v, want an error", got, err)
				}
			})
		})
	}
}
