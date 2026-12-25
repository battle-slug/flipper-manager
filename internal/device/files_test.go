package device_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/session"
)

const (
	folder = "/ext/apps_data/signal_scanner"
	table  = folder + "/2026-12-25_120339/stops.csv"
)

// withTable is ready, with a table on the card.
func withTable(t *testing.T) (*bench, *viewer) {
	t.Helper()
	b, tab := ready(t)
	b.flipper.SetFile(table, "time,ms\n")
	return b, tab
}

// reading reads the table in the background.
func (b *bench) reading(ctx context.Context) <-chan error {
	done := make(chan error, 1)
	go func() {
		data, err := b.service.Read(ctx, table, 1000)
		if err == nil && string(data) != "time,ms\n" {
			err = errors.New("wrong content: " + string(data))
		}
		done <- err
	}()
	synctest.Wait()
	return done
}

// mustBe checks how a reading has ended, or with nil that it hasn't yet.
func mustBe(t *testing.T, done <-chan error, want func(error) bool) {
	t.Helper()
	synctest.Wait()
	select {
	case err := <-done:
		if want == nil || !want(err) {
			t.Errorf("the reading ended with %v", err)
		}
	default:
		if want != nil {
			t.Error("the reading is still waiting")
		}
	}
}

func is(want error) func(error) bool { return func(err error) bool { return errors.Is(err, want) } }

func TestFilesAreRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, _ := withTable(t)
		ctx := t.Context()
		if got, err := b.service.List(ctx, folder); len(got) != 1 || got[0] != (session.Entry{Name: "2026-12-25_120339", Dir: true}) || err != nil {
			t.Errorf("List = %v, %v", got, err)
		}
		if got, err := b.service.Size(ctx, table); got != 8 || err != nil {
			t.Errorf("Size = %d, %v, want 8", got, err)
		}
		mustBe(t, b.reading(ctx), is(nil))
		if _, err := b.service.Read(ctx, table, 7); err != session.ErrTooLong {
			t.Errorf("Read = %v, want ErrTooLong", err)
		}
		if got, err := b.service.Clock(ctx); got.Year() != 2026 || err != nil {
			t.Errorf("Clock = %v, %v", got, err)
		}
	})
}

func TestAppOpenIsKnownWithoutAsking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, _ := ready(t)
		if b.service.AppOpen() {
			t.Error("an app is open")
		}
		b.flipper.OpenApp("NFC")
		b.wait(2 * time.Second)
		if !b.service.AppOpen() {
			t.Error("no app is open")
		}
	})
}

func TestNothingIsReadWithoutAConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		mustBe(t, b.reading(t.Context()), is(device.ErrNotReady))
		b.open()
		b.flipper.Unplug()
		b.wait(3 * time.Second)
		mustBe(t, b.reading(t.Context()), is(device.ErrNotReady))
	})
}

// While an app loads, the Flipper has no time for files.
func TestAReadingWaitsForALaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withTable(t)
		b.flipper.SetLoadTime(4 * time.Second)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		done := b.reading(t.Context())
		impatient, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		other := b.reading(impatient)
		b.wait(time.Second)
		mustBe(t, other, is(context.DeadlineExceeded))
		mustBe(t, done, nil)
		b.wait(4 * time.Second)
		mustBe(t, done, is(nil))
	})
}

func TestTheConnectionEndsBeforeAReadingsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withTable(t)
		b.flipper.SetLoadTime(4 * time.Second)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		done := b.reading(t.Context())
		b.flipper.Unplug()
		b.wait(time.Second)
		mustBe(t, done, is(device.ErrNotReady))
	})
}

func TestTheCableIsPulledWhileReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withTable(t)
		b.flipper.HoldFile(table)
		done := b.reading(t.Context())
		mustBe(t, done, nil)
		b.flipper.Unplug()
		mustBe(t, done, func(err error) bool { return err != nil })
		b.flipper.HoldFile("")
		b.flipper.Plug()
		b.wait(5 * time.Second)
		tab.mustBeReady()
		mustBe(t, b.reading(t.Context()), is(nil))
	})
}

// An app that keeps a file open makes the Flipper hang for whoever wants to read
// it. The manager gets over that once the app has closed the file.
func TestAFileThatStaysOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withTable(t)
		b.flipper.HoldFile(table)
		done := b.reading(t.Context())
		b.wait(5 * time.Second)
		mustBe(t, done, is(session.ErrNoAnswer))
		b.wait(20 * time.Second)
		tab.mustHaveProblem("not_answering")
		b.flipper.HoldFile("")
		b.wait(20 * time.Second)
		tab.mustBeReady()
	})
}

func TestAReadingEndsWithItsPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, _ := withTable(t)
		b.flipper.HoldFile(table)
		ctx, cancel := context.WithCancel(t.Context())
		done := b.reading(ctx)
		mustBe(t, done, nil)
		cancel()
		mustBe(t, done, is(context.Canceled))
	})
}

func TestStoppingWhileReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, _ := withTable(t)
		b.flipper.HoldFile(table)
		done := b.reading(t.Context())
		stopped := time.Now()
		b.stop()
		if took := time.Since(stopped); took > 3*time.Second {
			t.Errorf("stopping took %v", took)
		}
		mustBe(t, done, func(err error) bool { return err != nil })
		mustBe(t, b.reading(t.Context()), is(device.ErrNotReady))
	})
}

// Whatever a page reads, the checks of the Flipper go on, and so do launches.
func TestReadingsLeaveTimeForTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, tab := withTable(t)
		go func() {
			for err := error(nil); err == nil; time.Sleep(time.Millisecond) {
				_, err = b.service.Read(t.Context(), table, 1000)
			}
		}()
		b.flipper.OpenApp("NFC")
		b.wait(2100 * time.Millisecond)
		tab.mustHaveApp(true, "")
		b.flipper.ExitApp()
		b.wait(2100 * time.Millisecond)
		tab.Launch(nfcPath)
		b.wait(time.Second)
		b.mustHaveStarted(nfcPath)
		b.stop()
		b.wait(time.Second) // for the loop above
	})
}
