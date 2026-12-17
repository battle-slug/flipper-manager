package device_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"weak"

	"flippermanager/internal/device"
	"flippermanager/internal/flipperpb"
)

// keyLog is a KeySender that writes down every event and when it came.
type keyLog struct {
	start time.Time
	sent  []string
	delay time.Duration // how long each event takes to send
	err   error         // what sending an event returns
}

func newKeyLog() *keyLog { return &keyLog{start: time.Now()} }

func (l *keyLog) SendKey(key flipperpb.InputKey, event flipperpb.InputType) error {
	l.sent = append(l.sent, fmt.Sprintf("%v %v %v", time.Since(l.start), key, event))
	time.Sleep(l.delay)
	return l.err
}

// check waits until nothing more is being sent, then compares the log.
func (l *keyLog) check(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	if !slices.Equal(l.sent, want) {
		t.Errorf("sent:\n\t%s\nwant:\n\t%s", strings.Join(l.sent, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// wholePresses matches what the Flipper's own buttons send, after the release
// that starts every connection. The letters stand for Press, Short, Long,
// repeat and Release.
var wholePresses = regexp.MustCompile(`^R((PS|PLr*)R)*$`)

// byKey returns the events of each key as letters for wholePresses.
func (l *keyLog) byKey() map[string]string {
	letters := map[string]string{"PRESS": "P", "SHORT": "S", "LONG": "L", "REPEAT": "r", "RELEASE": "R"}
	events := make(map[string]string)
	for _, line := range l.sent {
		fields := strings.Fields(line)
		events[fields[1]] += letters[fields[2]]
	}
	return events
}

// startKeys returns running Keys and a log without the releases Start sends.
func startKeys() (*device.Keys, *keyLog) {
	keys, flipper := device.NewKeys(), newKeyLog()
	keys.Start(flipper)
	synctest.Wait()
	flipper.sent = nil
	return keys, flipper
}

func TestKeysStartReleasesAllSixKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		flipper := newKeyLog()
		device.NewKeys().Start(flipper)
		flipper.check(t,
			"0s UP RELEASE",
			"0s DOWN RELEASE",
			"0s RIGHT RELEASE",
			"0s LEFT RELEASE",
			"0s OK RELEASE",
			"0s BACK RELEASE",
		)
	})
}

func TestKeysDownPressesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		flipper.check(t, "0s OK PRESS")
	})
}

func TestKeysUpBeforeLongPressSendsShort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(299 * time.Millisecond)
		keys.Up(1, flipperpb.InputKey_OK)
		flipper.check(t,
			"0s OK PRESS",
			"299ms OK SHORT",
			"299ms OK RELEASE",
		)
	})
}

func TestKeysCallersDoNotWaitForASlowFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = time.Second
		keys.Down(1, flipperpb.InputKey_OK)
		keys.Up(1, flipperpb.InputKey_OK)
		keys.Down(1, flipperpb.InputKey_LEFT)
		keys.Up(1, flipperpb.InputKey_LEFT)
		keys.Down(1, flipperpb.InputKey_UP)
		keys.ReleaseOwner(1)
		if waited := time.Since(flipper.start); waited != 0 {
			t.Errorf("the calls took %v, want no wait", waited)
		}
		time.Sleep(10 * time.Second)
		flipper.check(t,
			"0s OK PRESS",
			"1s OK SHORT",
			"2s OK RELEASE",
			"3s LEFT PRESS",
			"4s LEFT SHORT",
			"5s LEFT RELEASE",
			"6s UP PRESS",
			"7s UP SHORT",
			"8s UP RELEASE",
		)
	})
}

func TestKeysHeldKeyBecomesLongPress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(301 * time.Millisecond)
		flipper.check(t,
			"0s OK PRESS",
			"300ms OK LONG",
		)
	})
}

func TestKeysUpAfterLongPressSendsNoShort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(301 * time.Millisecond)
		keys.Up(1, flipperpb.InputKey_OK)
		flipper.check(t,
			"0s OK PRESS",
			"300ms OK LONG",
			"301ms OK RELEASE",
		)
	})
}

func TestKeysHeldKeyRepeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(800 * time.Millisecond)
		keys.Up(1, flipperpb.InputKey_OK)
		time.Sleep(time.Second)
		flipper.check(t,
			"0s OK PRESS",
			"300ms OK LONG",
			"450ms OK REPEAT",
			"600ms OK REPEAT",
			"750ms OK REPEAT",
			"800ms OK RELEASE",
		)
	})
}

// A timer can fire at the moment the key is let go. Either may come first, but
// nothing may follow the release.
func TestKeysReleaseAtTheMomentATimerFires(t *testing.T) {
	for _, test := range []struct {
		held time.Duration
		want [2]string
	}{
		{300 * time.Millisecond, [2]string{
			"0s OK PRESS, 300ms OK SHORT, 300ms OK RELEASE",
			"0s OK PRESS, 300ms OK LONG, 300ms OK RELEASE",
		}},
		{450 * time.Millisecond, [2]string{
			"0s OK PRESS, 300ms OK LONG, 450ms OK RELEASE",
			"0s OK PRESS, 300ms OK LONG, 450ms OK REPEAT, 450ms OK RELEASE",
		}},
	} {
		seen := make(map[string]int)
		for range 1000 {
			synctest.Test(t, func(t *testing.T) {
				keys, flipper := startKeys()
				keys.Down(1, flipperpb.InputKey_OK)
				time.Sleep(test.held)
				keys.Up(1, flipperpb.InputKey_OK)
				time.Sleep(time.Second)
				synctest.Wait()
				seen[strings.Join(flipper.sent, ", ")]++
			})
		}
		for _, want := range test.want {
			if seen[want] == 0 {
				t.Errorf("held for %v: never sent %s", test.held, want)
			}
			delete(seen, want)
		}
		for sent, times := range seen {
			t.Errorf("held for %v: sent %s (%d times)", test.held, sent, times)
		}
	}
}

// A timer that went on after the release would stay until the program ends, one for
// every press.
func TestKeysLeaveNoTimerBehindAfterARelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		used := func() weak.Pointer[device.Keys] {
			keys, _ := startKeys()
			keys.Down(1, flipperpb.InputKey_OK)
			keys.Up(1, flipperpb.InputKey_OK)
			return weak.Make(keys)
		}()
		time.Sleep(time.Second)
		synctest.Wait()
		runtime.GC()
		if used.Value() != nil {
			t.Error("something still uses the keys a second after the only press")
		}
	})
}

func TestKeysDownOnAHeldKeyIsIgnored(t *testing.T) {
	for _, tab := range []device.Owner{1, 2} {
		t.Run(fmt.Sprintf("tab %d", tab), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				keys, flipper := startKeys()
				keys.Down(1, flipperpb.InputKey_OK)
				time.Sleep(200 * time.Millisecond)
				keys.Down(tab, flipperpb.InputKey_OK)
				time.Sleep(101 * time.Millisecond)
				keys.Up(1, flipperpb.InputKey_OK)
				flipper.check(t,
					"0s OK PRESS",
					"300ms OK LONG",
					"301ms OK RELEASE",
				)
			})
		})
	}
}

func TestKeysUpOnAKeyNobodyHoldsIsIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Up(1, flipperpb.InputKey_OK)
		flipper.check(t)
	})
}

func TestKeysUpFromAnotherTabIsIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(100 * time.Millisecond)
		keys.Up(2, flipperpb.InputKey_OK)
		time.Sleep(100 * time.Millisecond)
		keys.Up(1, flipperpb.InputKey_OK)
		flipper.check(t,
			"0s OK PRESS",
			"200ms OK SHORT",
			"200ms OK RELEASE",
		)
	})
}

func TestKeysReleaseOwnerLeavesOtherTabsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		keys.Down(1, flipperpb.InputKey_UP)
		time.Sleep(100 * time.Millisecond)
		keys.Down(2, flipperpb.InputKey_LEFT)
		time.Sleep(100 * time.Millisecond)
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(150 * time.Millisecond)
		keys.ReleaseOwner(1)
		time.Sleep(100 * time.Millisecond)
		keys.Up(2, flipperpb.InputKey_LEFT)
		time.Sleep(time.Second)
		flipper.check(t,
			"0s UP PRESS",
			"100ms LEFT PRESS",
			"200ms OK PRESS",
			"300ms UP LONG",
			"350ms UP RELEASE",
			"350ms OK SHORT",
			"350ms OK RELEASE",
			"400ms LEFT LONG",
			"450ms LEFT RELEASE",
		)
	})
}

func TestKeysReleaseOwnerReleasesAllSixKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		for key := range flipperpb.InputKey(6) {
			keys.Down(1, key)
		}
		keys.ReleaseOwner(1)
		synctest.Wait()
		events := flipper.byKey()
		for _, key := range []string{"UP", "DOWN", "RIGHT", "LEFT", "OK", "BACK"} {
			if events[key] != "PSR" {
				t.Errorf("%s got %q, want PSR", key, events[key])
			}
		}
	})
}

func TestKeysDownBeforeStartIsIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := device.NewKeys(), newKeyLog()
		keys.Down(1, flipperpb.InputKey_OK)
		synctest.Wait()
		keys.Start(flipper)
		time.Sleep(time.Second)
		flipper.check(t,
			"0s UP RELEASE",
			"0s DOWN RELEASE",
			"0s RIGHT RELEASE",
			"0s LEFT RELEASE",
			"0s OK RELEASE",
			"0s BACK RELEASE",
		)
	})
}

func TestKeysPauseReturnsAfterHeldKeysWereReleased(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = 10 * time.Millisecond
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(350 * time.Millisecond)
		keys.Down(2, flipperpb.InputKey_UP)
		time.Sleep(50 * time.Millisecond)
		keys.Pause()
		if paused := time.Since(flipper.start); paused != 430*time.Millisecond {
			t.Errorf("Pause returned at %v, want 430ms, when the last event had been sent", paused)
		}
		time.Sleep(time.Second)
		flipper.check(t,
			"0s OK PRESS",
			"300ms OK LONG",
			"350ms UP PRESS",
			"400ms UP SHORT",
			"410ms UP RELEASE",
			"420ms OK RELEASE",
		)
	})
}

// Otherwise the next connection's releases would go to the old one.
func TestKeysPauseWaitsForTheLastEventToBeSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = time.Second
		keys.Down(1, flipperpb.InputKey_OK)
		keys.Up(1, flipperpb.InputKey_OK)
		time.Sleep(2500 * time.Millisecond) // RELEASE is being sent, and nothing is left to send
		keys.Pause()
		if paused := time.Since(flipper.start); paused != 3*time.Second {
			t.Errorf("Pause returned at %v, want 3s, when the last event had been sent", paused)
		}
	})
}

func TestKeysPauseReturnsToEveryCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = 10 * time.Millisecond
		keys.Down(1, flipperpb.InputKey_OK)
		returned := make(chan time.Duration, 2)
		for range 2 {
			go func() {
				keys.Pause()
				returned <- time.Since(flipper.start)
			}()
		}
		for range 2 {
			select {
			case at := <-returned:
				if at != 30*time.Millisecond {
					t.Errorf("Pause returned at %v, want 30ms, when the last event had been sent", at)
				}
			case <-time.After(time.Second):
				t.Error("Pause did not return")
			}
		}
	})
}

func TestKeysDownIsIgnoredOncePauseWasCalled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = 10 * time.Millisecond
		keys.Down(1, flipperpb.InputKey_OK)
		go keys.Pause()
		time.Sleep(5 * time.Millisecond)
		keys.Down(1, flipperpb.InputKey_LEFT) // Pause is still waiting
		time.Sleep(time.Second)
		keys.Down(1, flipperpb.InputKey_RIGHT) // Pause has returned
		time.Sleep(time.Second)
		flipper.check(t,
			"0s OK PRESS",
			"10ms OK SHORT",
			"20ms OK RELEASE",
		)
	})
}

func TestKeysStartReplacesTheSender(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, before := startKeys()
		before.delay = 10 * time.Millisecond
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(5 * time.Millisecond)
		after := newKeyLog()
		keys.Start(after)
		keys.Down(1, flipperpb.InputKey_LEFT)
		time.Sleep(100 * time.Millisecond)
		keys.Up(1, flipperpb.InputKey_LEFT)
		time.Sleep(time.Second)
		before.check(t,
			"0s OK PRESS",
			"10ms OK SHORT",
			"20ms OK RELEASE",
		)
		after.check(t, // 25 ms after the call, when the old sender was done
			"25ms UP RELEASE",
			"25ms DOWN RELEASE",
			"25ms RIGHT RELEASE",
			"25ms LEFT RELEASE",
			"25ms OK RELEASE",
			"25ms BACK RELEASE",
			"25ms LEFT PRESS",
			"125ms LEFT SHORT",
			"125ms LEFT RELEASE",
		)
	})
}

func TestKeysOverlappingStartsLeaveNoKeyStuck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, before := startKeys()
		before.delay = 10 * time.Millisecond
		keys.Down(1, flipperpb.InputKey_OK)
		after := []*keyLog{newKeyLog(), newKeyLog()}
		for _, log := range after {
			log.delay = 10 * time.Millisecond
			go keys.Start(log)
		}
		time.Sleep(45 * time.Millisecond) // one has started, the other still waits
		keys.Down(1, flipperpb.InputKey_LEFT)
		time.Sleep(time.Second)
		keys.Pause()
		for _, log := range after {
			if events := log.byKey()["LEFT"]; !wholePresses.MatchString(events) {
				t.Errorf("a connection got %s for LEFT", events)
			}
		}
	})
}

func TestKeysForgetEverythingWhenSendingFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, broken := startKeys()
		keys.Down(1, flipperpb.InputKey_OK)
		keys.Down(2, flipperpb.InputKey_LEFT)
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		broken.delay = 10 * time.Millisecond
		broken.err = errors.New("the connection is gone")
		keys.Up(1, flipperpb.InputKey_OK) // SHORT fails, RELEASE is waiting
		time.Sleep(time.Second)
		keys.Up(2, flipperpb.InputKey_LEFT)
		keys.Down(2, flipperpb.InputKey_RIGHT)
		time.Sleep(time.Second)
		broken.check(t,
			"0s OK PRESS",
			"0s LEFT PRESS",
			"100ms OK SHORT",
		)

		working := newKeyLog()
		keys.Start(working)
		synctest.Wait()
		working.sent = nil
		keys.Down(3, flipperpb.InputKey_LEFT)
		keys.Up(3, flipperpb.InputKey_LEFT)
		working.check(t,
			"0s LEFT PRESS",
			"0s LEFT SHORT",
			"0s LEFT RELEASE",
		)
	})
}

func TestKeysPauseReturnsWhenSendingFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = 3 * time.Second
		flipper.err = errors.New("the connection is gone")
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(time.Second)
		keys.Pause()
		if paused := time.Since(flipper.start); paused != 3*time.Second {
			t.Errorf("Pause returned at %v, want 3s, when sending had failed", paused)
		}
		flipper.check(t, "0s OK PRESS")
	})
}

// All the repeats missed while the Flipper was busy would look like a stuck key.
func TestKeysRepeatsDoNotPileUpBehindASlowFlipper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = 2 * time.Second
		keys.Down(1, flipperpb.InputKey_DOWN)
		time.Sleep(5 * time.Second)
		keys.Up(1, flipperpb.InputKey_DOWN)
		time.Sleep(2 * time.Minute)
		flipper.check(t,
			"0s DOWN PRESS",
			"2s DOWN LONG",
			"4s DOWN REPEAT",
			"6s DOWN REPEAT",
			"8s DOWN RELEASE",
		)
	})
}

func TestKeysAnotherKeyDoesNotHoldBackRepeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		flipper.delay = 100 * time.Millisecond
		keys.Down(1, flipperpb.InputKey_OK)
		time.Sleep(580 * time.Millisecond)
		keys.Down(1, flipperpb.InputKey_UP)
		keys.Up(1, flipperpb.InputKey_UP) // two events still wait at 600 ms, when OK repeats
		time.Sleep(330 * time.Millisecond)
		keys.Up(1, flipperpb.InputKey_OK)
		time.Sleep(time.Second)
		flipper.check(t,
			"0s OK PRESS",
			"300ms OK LONG",
			"450ms OK REPEAT",
			"580ms UP PRESS",
			"680ms UP SHORT",
			"780ms UP RELEASE",
			"880ms OK REPEAT", // due at 600 ms
			"980ms OK REPEAT", // due at 900 ms, the one at 750 ms was skipped
			"1.08s OK RELEASE",
		)
	})
}

// The firmware uses the key as an array index and does not refuse negative ones.
func TestKeysTheFlipperDoesNotHaveAreNeverSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, flipper := startKeys()
		for _, key := range []flipperpb.InputKey{-1, 6} {
			keys.Down(1, key)
			keys.Up(1, key)
		}
		flipper.check(t)
	})
}

func TestKeysRandomUseNeverLeavesAKeyStuck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys := device.NewKeys()
		var tabs sync.WaitGroup
		for tab := device.Owner(1); tab <= 3; tab++ {
			tabs.Go(func() {
				random := rand.New(rand.NewPCG(1, uint64(tab)))
				for range 5000 {
					key := flipperpb.InputKey(random.IntN(6))
					switch random.IntN(10) {
					case 0:
						keys.ReleaseOwner(tab)
					case 1, 2, 3:
						keys.Up(tab, key)
					default:
						keys.Down(tab, key)
					}
					// Steps of 50 ms often meet the timers at the same moment.
					time.Sleep(time.Duration(random.IntN(8)) * 50 * time.Millisecond)
				}
			})
		}

		random := rand.New(rand.NewPCG(1, 0))
		type connection struct {
			log  *keyLog
			sent int // when Pause returned
		}
		var connections []connection
		for range 200 {
			log := newKeyLog()
			log.delay = time.Duration(random.IntN(4)) * 10 * time.Millisecond
			keys.Start(log)
			time.Sleep(time.Duration(random.IntN(80)) * 50 * time.Millisecond)
			keys.Pause()
			connections = append(connections, connection{log, len(log.sent)})
		}
		tabs.Wait()
		synctest.Wait()

		short, long := 0, 0
		for i, c := range connections {
			if len(c.log.sent) != c.sent {
				t.Errorf("connection %d got %d events after Pause had returned", i, len(c.log.sent)-c.sent)
			}
			events := c.log.byKey()
			for _, key := range []string{"UP", "DOWN", "RIGHT", "LEFT", "OK", "BACK"} {
				if !wholePresses.MatchString(events[key]) {
					t.Errorf("connection %d got %s for %s", i, events[key], key)
				}
				short += strings.Count(events[key], "S")
				long += strings.Count(events[key], "Lr")
			}
		}
		if short < 100 || long < 100 {
			t.Errorf("only %d short and %d repeating presses, too few to prove anything", short, long)
		}
	})
}
