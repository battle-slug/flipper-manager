package console_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode"

	"flippermanager/internal/console"
	"flippermanager/internal/usb"
)

// fakePort is an in-memory Conn. The test plays the Flipper at the other end.
type fakePort struct {
	input  chan string   // what Read returns, one piece at a time
	gone   chan struct{} // closed when the cable is pulled or the port is closed
	pull   func()        // closes gone
	stream *usb.Stream   // reads from this port
	dtr    []bool        // every value SetDTR was called with
	typed  string        // what the Mac has written

	onDTR   func(ready bool) error // what happens when DTR changes, if anything
	onWrite func()                 // what happens when the Mac has written, if anything
	full    bool                   // whether the port takes no more input
	slow    time.Duration          // how long the port needs to take input
}

// connect returns a port and a stream on it that is closed after the test.
func connect(t *testing.T) (*fakePort, *usb.Stream) {
	port := &fakePort{input: make(chan string), gone: make(chan struct{})}
	port.pull = sync.OnceFunc(func() { close(port.gone) })
	port.stream = usb.NewStream(port)
	t.Cleanup(func() { port.stream.Close() })
	return port, port.stream
}

// send plays input from the Flipper and returns once the stream has kept it.
func (f *fakePort) send(piece string) {
	f.input <- piece
	f.input <- "" // the stream only reads again when it has kept the piece
}

// sendInPieces plays input that arrives a few bytes at a time.
func (f *fakePort) sendInPieces(input string, size byte) {
	for piece := range slices.Chunk([]byte(input), int(size)+1) {
		f.send(string(piece))
		synctest.Wait()
	}
}

// left returns the input that nobody has read yet. There must be some.
func (f *fakePort) left(t *testing.T) string {
	t.Helper()
	all, err := f.stream.Next(t.Context(), func(unread []byte) (int, bool, error) { return len(unread), true, nil })
	if err != nil {
		t.Fatal(err)
	}
	return string(all)
}

func (f *fakePort) Read(p []byte) (int, error) {
	select {
	case piece := <-f.input:
		return copy(p, piece), nil
	case <-f.gone:
		return 0, usb.ErrGone
	}
}

func (f *fakePort) Write(p []byte) (int, error) {
	if f.full {
		<-f.gone
		return 0, usb.ErrGone
	}
	time.Sleep(f.slow)
	f.typed += string(p)
	if f.onWrite != nil {
		f.onWrite()
	}
	return len(p), nil
}

func (f *fakePort) SetDTR(ready bool) error {
	f.dtr = append(f.dtr, ready)
	if f.onDTR != nil {
		return f.onDTR(ready)
	}
	return nil
}

func (f *fakePort) Close() error {
	f.pull()
	return nil
}

// outcome is what a console call returned.
type outcome[T any] struct {
	value T
	err   error
}

// start runs a console call in the background, while the test plays the Flipper.
func start[T any](call func() (T, error)) <-chan outcome[T] {
	done := make(chan outcome[T], 1)
	go func() {
		value, err := call()
		done <- outcome[T]{value, err}
	}()
	return done
}

// mustWait fails the test if the call has already returned.
func mustWait[T any](t *testing.T, call <-chan outcome[T]) {
	t.Helper()
	synctest.Wait()
	select {
	case got := <-call:
		t.Fatalf("the call returned %v, %v, want it to wait", got.value, got.err)
	default:
	}
}

// mustReturn fails the test if the call is still waiting.
func mustReturn[T any](t *testing.T, call <-chan outcome[T]) (T, error) {
	t.Helper()
	synctest.Wait()
	select {
	case got := <-call:
		return got.value, got.err
	default:
		t.Fatal("the call is still waiting")
		panic("not reached")
	}
}

// recorded returns what a real Flipper with firmware 1.5.1 sent.
func recorded(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/flipper-1.5.1/" + name + ".bin")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// open runs console.Open in the background.
func open(ctx context.Context, s *usb.Stream) <-chan outcome[*console.Console] {
	return start(func() (*console.Console, error) { return console.Open(ctx, s) })
}

func TestOpenDropsDTRAndRaisesItAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		open(t.Context(), s)
		synctest.Wait()
		if !slices.Equal(port.dtr, []bool{false, true}) {
			t.Errorf("the port saw DTR %v, want it dropped, then raised", port.dtr)
		}
	})
}

func TestOpenWaitsForThePrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		banner := recorded(t, "banner")

		opening := open(t.Context(), s)
		mustWait(t, opening)
		port.send(strings.TrimSuffix(banner, ">: "))
		mustWait(t, opening)
		port.send(">: ")
		if c, err := mustReturn(t, opening); c == nil || err != nil {
			t.Errorf("Open = %v, %v, want a console", c, err)
		}
	})
}

func TestOpenFailsWhenThePortGoesAwayDuringTheReset(t *testing.T) {
	for name, step := range map[string]bool{"dropping DTR": false, "raising DTR": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, s := connect(t)
				port.onDTR = func(ready bool) error {
					if ready == step {
						return usb.ErrGone
					}
					return nil
				}
				if c, err := mustReturn(t, open(t.Context(), s)); c != nil || err != usb.ErrGone {
					t.Errorf("Open = %v, %v, want ErrGone", c, err)
				}
			})
		})
	}
}

func TestOpenIgnoresInputFromBeforeTheReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		banner := recorded(t, "banner")
		port.send(banner[:500])
		port.onDTR = func(ready bool) error {
			if !ready {
				port.send(banner[500:]) // was still on its way when DTR dropped
			}
			return nil
		}

		opening := open(t.Context(), s)
		mustWait(t, opening)
		port.send(banner)
		if c, err := mustReturn(t, opening); c == nil || err != nil {
			t.Errorf("Open = %v, %v, want a console", c, err)
		}
	})
}

func TestLeftoversThatEndLikeAPromptAreNotAccepted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		opening := open(t.Context(), s)
		mustWait(t, opening)                                      // DTR is up again
		port.send("\x08\x00\xb2\x01\x87\x08\xff\x1b[\x00\r\n>: ") // binary data of the previous session
		mustWait(t, opening)
		port.send(strings.TrimSuffix(recorded(t, "banner"), ">: "))
		mustWait(t, opening)
		port.send(">: ")
		if c, err := mustReturn(t, opening); c == nil || err != nil {
			t.Errorf("Open = %v, %v, want a console", c, err)
		}
	})
}

func TestOpenGivesUpAfterFiveSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := connect(t)
		opening := open(t.Context(), s)
		time.Sleep(5*time.Second - time.Millisecond)
		mustWait(t, opening)
		time.Sleep(time.Millisecond)
		if c, err := mustReturn(t, opening); c != nil || err != console.ErrNoPrompt {
			t.Errorf("Open = %v, %v, want ErrNoPrompt", c, err)
		}
	})
}

func TestOpenEndsWhenItsContextIsCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := connect(t)
		ctx, cancel := context.WithCancel(t.Context())
		opening := open(ctx, s)
		mustWait(t, opening)
		cancel()
		if c, err := mustReturn(t, opening); c != nil || err != context.Canceled {
			t.Errorf("Open = %v, %v, want context.Canceled", c, err)
		}
	})
}

func TestDeadlineOfTheCallerIsNotAMissingPrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := connect(t)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		opening := open(ctx, s)
		time.Sleep(time.Second)
		if c, err := mustReturn(t, opening); c != nil || err != context.DeadlineExceeded {
			t.Errorf("Open = %v, %v, want context.DeadlineExceeded", c, err)
		}
	})
}

func TestUnpluggingEndsOpenAtOnce(t *testing.T) {
	banner := recorded(t, "banner")
	for name, received := range map[string]string{
		"before the banner":      "",
		"in the middle of it":    banner[:400],
		"just before the prompt": strings.TrimSuffix(banner, ">: "),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, s := connect(t)
				opening := open(t.Context(), s)
				mustWait(t, opening)
				port.send(received)
				port.pull()
				if c, err := mustReturn(t, opening); c != nil || err != usb.ErrGone {
					t.Errorf("Open = %v, %v, want ErrGone", c, err)
				}
			})
		})
	}
}

func TestBannerCanBeSplitAnywhere(t *testing.T) {
	banner := recorded(t, "banner")
	for cut := range len(banner) {
		synctest.Test(t, func(t *testing.T) {
			port, s := connect(t)
			opening := open(t.Context(), s)
			mustWait(t, opening)
			port.send(banner[:cut])
			mustWait(t, opening)
			port.send(banner[cut:])
			if c, err := mustReturn(t, opening); c == nil || err != nil {
				t.Errorf("split after %d bytes: Open = %v, %v, want a console", cut, c, err)
			}
		})
	}
}

// ready returns a port with an open console on it.
func ready(t *testing.T) (*fakePort, *console.Console) {
	t.Helper()
	port, s := connect(t)
	opening := open(t.Context(), s)
	mustWait(t, opening)
	port.send(recorded(t, "banner"))
	c, err := mustReturn(t, opening)
	if err != nil {
		t.Fatal(err)
	}
	return port, c
}

func TestDeviceInfoTypesTheCommand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		synctest.Wait()
		if port.typed != "device_info\r" {
			t.Errorf("the Flipper got %q, want %q", port.typed, "device_info\r")
		}
	})
}

func TestDeviceInfoReadsNameAndFirmware(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		mustWait(t, asking)
		port.send(recorded(t, "device_info"))
		got, err := mustReturn(t, asking)
		if want := (console.Info{Name: "Testname", Firmware: "1.5.1"}); got != want || err != nil {
			t.Errorf("DeviceInfo = %+v, %v, want %+v", got, err, want)
		}
	})
}

func TestDeviceInfoWithoutAFirmwareVersionIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		mustWait(t, asking)
		port.send(strings.Replace(recorded(t, "device_info"), "firmware_version ", "firmware_renamed ", 1))
		got, err := mustReturn(t, asking)
		if got != (console.Info{}) || err == nil || !strings.HasPrefix(err.Error(), "console: ") {
			t.Errorf("DeviceInfo = %+v, %v, want a console error", got, err)
		}
	})
}

func TestDeviceInfoErrorHoldsNoHardwareIDs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		mustWait(t, asking)
		port.send(strings.Replace(recorded(t, "device_info"), "firmware_version ", "firmware_renamed ", 1))
		_, err := mustReturn(t, asking)
		if err == nil {
			t.Fatal("DeviceInfo = nil error, want one")
		}
		// The recorded hardware_uid, hardware_timestamp and radio_ble_mac.
		for _, id := range []string{"0000000000000000", "1700000000", "000000000000"} {
			if strings.Contains(err.Error(), id) {
				t.Errorf("the error holds %s: %v", id, err)
			}
		}
	})
}

// The firmware leaves the key out when the Flipper has no name.
func TestFlipperWithoutANameIsAccepted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		mustWait(t, asking)
		port.send(strings.Replace(recorded(t, "device_info"), "hardware_name                 : Testname\r\n", "", 1))
		got, err := mustReturn(t, asking)
		if want := (console.Info{Name: "", Firmware: "1.5.1"}); got != want || err != nil {
			t.Errorf("DeviceInfo = %+v, %v, want %+v", got, err, want)
		}
	})
}

func TestVersionOfACustomBuildIsReportedAsItIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		mustWait(t, asking)
		port.send("device_info\r\nfirmware_version              : my build: 12\r\n\r\n>: ")
		if got, err := mustReturn(t, asking); got.Firmware != "my build: 12" || err != nil {
			t.Errorf("DeviceInfo = %+v, %v, want firmware %q", got, err, "my build: 12")
		}
	})
}

// commands are the calls that type something, for behaviour they have in common.
var commands = []struct {
	typed  string
	answer string
	limit  time.Duration // for the answer
	run    func(context.Context, *console.Console) error
}{
	{
		"device_info\r", "device_info\r\nfirmware_version              : 1.5.1\r\n\r\n>: ", 5 * time.Second,
		func(ctx context.Context, c *console.Console) error { _, err := c.DeviceInfo(ctx); return err },
	},
	{
		"loader info\r", "loader info\r\nNo application is running\r\n\r\n>: ", 5 * time.Second,
		func(ctx context.Context, c *console.Console) error { _, _, err := c.OpenApp(ctx); return err },
	},
	{
		"loader close\r", "loader close\r\nNo application is running\r\n\r\n>: ", 5 * time.Second,
		func(ctx context.Context, c *console.Console) error { _, err := c.CloseApp(ctx); return err },
	},
	{
		"start_rpc_session\r", "start_rpc_session\r\n", 5 * time.Second,
		func(ctx context.Context, c *console.Console) error { return c.StartSession(ctx) },
	},
	{
		"loader open \"/ext/apps/NFC/nfc.fap\"\r", "loader open \"/ext/apps/NFC/nfc.fap\"\r\n\r\n>: ", 15 * time.Second,
		func(ctx context.Context, c *console.Console) error { return c.StartApp(ctx, "/ext/apps/NFC/nfc.fap") },
	},
	{
		"free\r", "free\r\nFree heap size: 1\r\nMaximum heap block: 1\r\n\r\n>: ", 5 * time.Second,
		func(ctx context.Context, c *console.Console) error { _, err := c.FreeMemory(ctx); return err },
	},
}

// running runs a command in the background.
func running(call func() error) <-chan outcome[struct{}] {
	return start(func() (struct{}, error) { return struct{}{}, call() })
}

func TestCancelledCommandReturnsTheContextError(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, c := ready(t)
				ctx, cancel := context.WithCancel(t.Context())
				asking := running(func() error { return command.run(ctx, c) })
				mustWait(t, asking)
				cancel()
				if _, err := mustReturn(t, asking); err != context.Canceled {
					t.Errorf("error = %v, want context.Canceled", err)
				}
			})
		})
	}
}

func TestCommandGivesUpInTime(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, c := ready(t)
				asking := running(func() error { return command.run(t.Context(), c) })
				time.Sleep(command.limit - time.Millisecond)
				mustWait(t, asking)
				time.Sleep(time.Millisecond)
				if _, err := mustReturn(t, asking); err != console.ErrNoPrompt {
					t.Errorf("error = %v, want ErrNoPrompt", err)
				}
			})
		})
	}
}

func TestStalledPortIsReportedAsSuch(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				port.full = true
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				asking := running(func() error { return command.run(ctx, c) })
				time.Sleep(3 * time.Second) // when the stream gives up
				if _, err := mustReturn(t, asking); err != usb.ErrStalled {
					t.Errorf("error = %v, want ErrStalled", err)
				}
			})
		})
	}
}

// Nobody waits for the answer any more, and loader close would still close the
// app.
func TestCommandWithAnEndedContextTypesNothing(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				if err := command.run(ctx, c); err != context.Canceled {
					t.Errorf("error = %v, want context.Canceled", err)
				}
				if port.typed != "" {
					t.Errorf("the Flipper got %q, want nothing", port.typed)
				}
			})
		})
	}
}

// The banner of the console before this one can arrive late.
func TestPromptBeforeTheEchoDoesNotEndTheAnswer(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				asking := running(func() error { return command.run(t.Context(), c) })
				mustWait(t, asking)
				port.send(recorded(t, "banner"))
				mustWait(t, asking)
				port.send(command.answer)
				if _, err := mustReturn(t, asking); err != nil {
					t.Errorf("error = %v, want nil", err)
				}
			})
		})
	}
}

func TestAnswerThatComesAtOnceIsNotLost(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				port.onWrite = func() { port.send(command.answer) }
				asking := running(func() error { return command.run(t.Context(), c) })
				if _, err := mustReturn(t, asking); err != nil {
					t.Errorf("error = %v, want nil", err)
				}
			})
		})
	}
}

func TestLateAnswerIsNotTakenForTheNextOne(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				first := running(func() error { return command.run(t.Context(), c) })
				time.Sleep(command.limit)
				if _, err := mustReturn(t, first); err != console.ErrNoPrompt {
					t.Fatalf("error = %v, want ErrNoPrompt", err)
				}
				port.send(command.answer)

				second := running(func() error { return command.run(t.Context(), c) })
				mustWait(t, second)
				port.send(command.answer)
				if _, err := mustReturn(t, second); err != nil {
					t.Errorf("error = %v, want nil", err)
				}
			})
		})
	}
}

// app is what OpenApp reports.
type app struct {
	name string
	open bool
}

func openApp(ctx context.Context, c *console.Console) <-chan outcome[app] {
	return start(func() (app, error) {
		name, open, err := c.OpenApp(ctx)
		return app{name, open}, err
	})
}

func TestOpenAppNamesTheRunningApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := openApp(t.Context(), c)
		mustWait(t, asking)
		if port.typed != "loader info\r" {
			t.Errorf("the Flipper got %q, want %q", port.typed, "loader info\r")
		}
		port.send("loader info\r\nApplication \"NFC\" is running\r\n\r\n>: ")
		if got, err := mustReturn(t, asking); got != (app{"NFC", true}) || err != nil {
			t.Errorf("OpenApp = %+v, %v, want NFC, open", got, err)
		}
	})
}

func TestOpenAppReportsThatNoAppIsRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := openApp(t.Context(), c)
		mustWait(t, asking)
		port.send(recorded(t, "loader_info_none"))
		if got, err := mustReturn(t, asking); got != (app{"", false}) || err != nil {
			t.Errorf("OpenApp = %+v, %v, want no app", got, err)
		}
	})
}

// After a busy moment the Flipper answers everything typed meanwhile at once.
func TestLateAnswerRightBeforeTheNextOneIsSkipped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		first := openApp(t.Context(), c)
		time.Sleep(5 * time.Second)
		if _, err := mustReturn(t, first); err != console.ErrNoPrompt {
			t.Fatalf("error = %v, want ErrNoPrompt", err)
		}

		second := openApp(t.Context(), c)
		mustWait(t, second)
		port.send("loader info\r\nApplication \"NFC\" is running\r\n\r\n>: " +
			"loader info\r\nApplication \"Sub-GHz\" is running\r\n\r\n>: ")
		if got, err := mustReturn(t, second); got != (app{"Sub-GHz", true}) || err != nil {
			t.Errorf("OpenApp = %+v, %v, want Sub-GHz, open", got, err)
		}
	})
}

func TestAppNameIsReportedExactly(t *testing.T) {
	for _, name := range []string{
		"125 kHz RFID",
		"Sub-GHz",
		`Say "hi"`,
		`"`,
		` two  spaces `,
		`Who" is running`,
		"No application is running",
		`Application "X`,
		">: ",
		"", // the Flipper does not say which app it is
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				asking := openApp(t.Context(), c)
				mustWait(t, asking)
				port.send("loader info\r\nApplication \"" + name + "\" is running\r\n\r\n>: ")
				if got, err := mustReturn(t, asking); got != (app{name, true}) || err != nil {
					t.Errorf("OpenApp = %+v, %v, want %q, open", got, err, name)
				}
			})
		})
	}
}

// oldUsage is what firmware 0.64 prints for loader info, which it does not know.
const oldUsage = "Usage:\r\n" +
	"loader <cmd> <args>\r\n" +
	"Cmd list:\r\n" +
	"\tlist\t - List available applications\r\n" +
	"\topen <Application Name:string>\t - Open application by name\r\n"

func TestOpenAppRefusesAnUnexpectedAnswer(t *testing.T) {
	unknown := strings.ReplaceAll(recorded(t, "unknown_command"), "nosuchcommand", "loader")
	for name, test := range map[string]struct{ answer, want string }{
		"unknown command":    {strings.Replace(unknown, "loader", "loader info", 1), "could not find command `loader`"},
		"old firmware":       {"loader info\r\n" + oldUsage + "\r\n>: ", "loader <cmd> <args>"},
		"another answer":     {"loader info\r\nApplication \"NFC\" was closed\r\n\r\n>: ", "was closed"},
		"text before it":     {"loader info\r\nNote: Application \"NFC\" is running\r\n\r\n>: ", "Note: "},
		"two answers":        {"loader info\r\nApplication \"NFC\" is running\r\nApplication \"GPIO\" is running\r\n\r\n>: ", "GPIO"},
		"nothing in quotes":  {"loader info\r\nApplication \" is running\r\n\r\n>: ", "is running"},
		"nothing whatsoever": {"loader info\r\n\r\n>: ", "loader info"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				asking := openApp(t.Context(), c)
				mustWait(t, asking)
				port.send(test.answer)
				got, err := mustReturn(t, asking)
				if got != (app{}) || err == nil {
					t.Fatalf("OpenApp = %+v, %v, want an error", got, err)
				}
				if !strings.HasPrefix(err.Error(), "console: ") || !strings.Contains(err.Error(), test.want) {
					t.Errorf("error = %v, want a console error with %q in it", err, test.want)
				}
				if !errors.Is(err, console.ErrUnexpected) {
					t.Errorf("errors.Is(err, ErrUnexpected) = false for %v", err)
				}
				if strings.ContainsFunc(err.Error(), unicode.IsControl) {
					t.Errorf("error = %q, want no control characters in it", err)
				}
			})
		})
	}
}

func TestColourCodesAreNotPartOfTheAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := openApp(t.Context(), c)
		mustWait(t, asking)
		port.send("loader info\r\n\x1b[38;2;255;130;0mApplication \x1b[1m\"NFC\"\x1b[0m is running\x1b[0m\r\n\r\n>: ")
		if got, err := mustReturn(t, asking); got != (app{"NFC", true}) || err != nil {
			t.Errorf("OpenApp = %+v, %v, want NFC, open", got, err)
		}
	})
}

func TestErrorDoesNotRepeatALongAnswerInFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := openApp(t.Context(), c)
		mustWait(t, asking)
		port.send("loader info\r\n" + strings.Repeat("x", 3000) + "\r\n\r\n>: ")
		_, err := mustReturn(t, asking)
		if err == nil || !strings.Contains(err.Error(), "xxx") || len(err.Error()) > 500 {
			t.Errorf("error = %v, want one with only the start of the answer", err)
		}
	})
}

func closeApp(ctx context.Context, c *console.Console) <-chan outcome[console.CloseResult] {
	return start(func() (console.CloseResult, error) { return c.CloseApp(ctx) })
}

func TestCloseAppReportsThatTheAppIsClosing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		closing := closeApp(t.Context(), c)
		mustWait(t, closing)
		if port.typed != "loader close\r" {
			t.Errorf("the Flipper got %q, want %q", port.typed, "loader close\r")
		}
		port.send("loader close\r\nApplication \"NFC\" was closed\r\n\r\n>: ")
		if got, err := mustReturn(t, closing); got != console.CloseAsked || err != nil {
			t.Errorf("CloseApp = %v, %v, want CloseAsked", got, err)
		}
	})
}

func TestCloseAppReportsWhyNoAppIsClosing(t *testing.T) {
	for name, test := range map[string]struct {
		answer string
		want   console.CloseResult
	}{
		"no app is open":                      {"No application is running", console.CloseNoApp},
		"the app does not react":              {`Application "Snake Game" has to be closed manually`, console.CloseManual},
		"name that looks like another result": {`Application "X" was closed" has to be closed manually`, console.CloseManual},
		"name that looks like no app":         {`Application "No application is running" has to be closed manually`, console.CloseManual},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				closing := closeApp(t.Context(), c)
				mustWait(t, closing)
				port.send("loader close\r\n" + test.answer + "\r\n\r\n>: ")
				if got, err := mustReturn(t, closing); got != test.want || err != nil {
					t.Errorf("CloseApp = %v, %v, want %v", got, err, test.want)
				}
			})
		})
	}
}

func TestCloseAppRefusesAnUnexpectedAnswer(t *testing.T) {
	for name, answer := range map[string]string{
		"unknown command":       "\x1b[31mcould not find command `loader`, try `help`\x1b[0m",
		"old firmware":          oldUsage,
		"answer to loader info": "Application \"NFC\" is running\r\n",
		"text before it":        "Note: Application \"NFC\" has to be closed manually\r\n",
		"no name":               "Application was closed\r\n",
		"two answers":           "Application \"NFC\" was closed\r\nApplication \"GPIO\" was closed\r\n",
		"nothing whatsoever":    "",
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				closing := closeApp(t.Context(), c)
				mustWait(t, closing)
				port.send("loader close\r\n" + answer + "\r\n>: ")
				got, err := mustReturn(t, closing)
				if got != 0 || err == nil || !strings.HasPrefix(err.Error(), "console: ") || !strings.Contains(err.Error(), "loader close") {
					t.Errorf("CloseApp = %v, %v, want an error about loader close", got, err)
				}
				if !errors.Is(err, console.ErrUnexpected) {
					t.Errorf("errors.Is(err, ErrUnexpected) = false for %v", err)
				}
			})
		})
	}
}

func TestStartSessionTakesTheEchoAndNothingMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		starting := running(func() error { return c.StartSession(t.Context()) })
		mustWait(t, starting)
		if port.typed != "start_rpc_session\r" {
			t.Errorf("the Flipper got %q, want %q", port.typed, "start_rpc_session\r")
		}
		port.send("start_rpc_session\r")
		mustWait(t, starting)
		port.send("\n\x04\x08\x01\r\n>: ")
		if _, err := mustReturn(t, starting); err != nil {
			t.Errorf("StartSession = %v, want nil", err)
		}
		if left := port.left(t); left != "\x04\x08\x01\r\n>: " {
			t.Errorf("left for the session: %q, want %q", left, "\x04\x08\x01\r\n>: ")
		}
	})
}

func TestSlowWriteCountsTowardsTheLimit(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				port.slow = 2 * time.Second
				asking := running(func() error { return command.run(t.Context(), c) })
				time.Sleep(command.limit)
				if _, err := mustReturn(t, asking); err != console.ErrNoPrompt {
					t.Errorf("error = %v, want ErrNoPrompt", err)
				}
			})
		})
	}
}

func TestBannerThatComesAtOnceIsNotLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		port.onDTR = func(ready bool) error {
			if ready {
				port.send(recorded(t, "banner"))
			}
			return nil
		}
		if c, err := mustReturn(t, open(t.Context(), s)); c == nil || err != nil {
			t.Errorf("Open = %v, %v, want a console", c, err)
		}
	})
}

// The session that is running must not end for a call nobody waits for.
func TestOpenWithAnEndedContextLeavesThePortAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if c, err := console.Open(ctx, s); c != nil || err != context.Canceled {
			t.Errorf("Open = %v, %v, want context.Canceled", c, err)
		}
		if len(port.dtr) != 0 {
			t.Errorf("the port saw DTR %v, want no change", port.dtr)
		}
	})
}

func TestUnpluggingEndsACommandAtOnce(t *testing.T) {
	for _, command := range commands {
		for name, received := range map[string]string{
			"before the echo":     "",
			"in the echo":         command.typed[:5],
			"just before the end": command.answer[:len(command.answer)-1],
		} {
			t.Run(command.typed+" "+name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					port, c := ready(t)
					asking := running(func() error { return command.run(t.Context(), c) })
					mustWait(t, asking)
					port.send(received)
					mustWait(t, asking)
					port.pull()
					if _, err := mustReturn(t, asking); err != usb.ErrGone {
						t.Errorf("error = %v, want ErrGone", err)
					}
				})
			})
		}
	}
}

func TestCommandOnAPortThatIsGoneFails(t *testing.T) {
	for _, command := range commands {
		t.Run(command.typed, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				port.pull()
				synctest.Wait()
				if err := command.run(t.Context(), c); err != usb.ErrGone {
					t.Errorf("error = %v, want ErrGone", err)
				}
			})
		})
	}
}

// everySplit plays an answer in two pieces, split after every possible byte.
func everySplit[T comparable](t *testing.T, answer string, want T, ask func(context.Context, *console.Console) (T, error)) {
	t.Helper()
	for cut := range len(answer) {
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)
			asking := start(func() (T, error) { return ask(t.Context(), c) })
			mustWait(t, asking)
			port.send(answer[:cut])
			mustWait(t, asking)
			port.send(answer[cut:])
			if got, err := mustReturn(t, asking); got != want || err != nil {
				t.Errorf("split after %d bytes: got %+v, %v, want %+v", cut, got, err, want)
			}
		})
	}
}

func TestAnswerCanBeSplitAnywhere(t *testing.T) {
	everySplit(t, recorded(t, "device_info"), console.Info{Name: "Testname", Firmware: "1.5.1"},
		func(ctx context.Context, c *console.Console) (console.Info, error) { return c.DeviceInfo(ctx) })
	everySplit(t, recorded(t, "loader_info_none"), app{"", false},
		func(ctx context.Context, c *console.Console) (app, error) {
			name, open, err := c.OpenApp(ctx)
			return app{name, open}, err
		})
	everySplit(t, "loader close\r\nApplication \"125 kHz RFID\" was closed\r\n\r\n>: ", console.CloseAsked,
		func(ctx context.Context, c *console.Console) (console.CloseResult, error) { return c.CloseApp(ctx) })
	everySplit(t, "start_rpc_session\r\n", struct{}{},
		func(ctx context.Context, c *console.Console) (struct{}, error) {
			return struct{}{}, c.StartSession(ctx)
		})
	everySplit(t, "loader open \"/ext/apps/NFC/nfc.fap\"\r\nPreload failed, /ext/apps/NFC/nfc.fap: Not enough memory\r\n\r\n>: ", true,
		func(ctx context.Context, c *console.Console) (bool, error) {
			err := c.StartApp(ctx, "/ext/apps/NFC/nfc.fap")
			return errors.Is(err, console.ErrNoMemory) && err.Error() == "Preload failed, /ext/apps/NFC/nfc.fap: Not enough memory", nil
		})
}

// The line break belongs to the echo, so this is not a complete prompt yet.
func TestEchoAndPromptDoNotShareALineBreak(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := openApp(t.Context(), c)
		mustWait(t, asking)
		port.send("loader info\r\n>: ")
		mustWait(t, asking)
	})
}

// The manager has to read the version of old firmware to ask for an update.
func TestFirmware064TellsItsVersion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, s := connect(t)
		opening := open(t.Context(), s)
		mustWait(t, opening)
		port.send("\r\nWelcome to Flipper Zero Command Line Interface!\r\n" +
			"Read Manual https://docs.flipperzero.one\r\n\r\n" +
			"Firmware version: 0.64.4 0.64.4 (00000000 built on 01-08-2022)\r\n\r\n>: ")
		c, err := mustReturn(t, opening)
		if err != nil {
			t.Fatalf("Open = %v, want a console", err)
		}
		asking := start(func() (console.Info, error) { return c.DeviceInfo(t.Context()) })
		mustWait(t, asking)
		port.send("device_info\r\n" +
			"hardware_model                : Flipper Zero\r\n" +
			"hardware_uid                  : 0000000000000000\r\n" +
			"hardware_name                 : Testname\r\n" +
			"firmware_commit               : 00000000\r\n" +
			"firmware_version              : 0.64.4\r\n" +
			"radio_ble_mac                 : 000000000000\r\n\r\n>: ")
		got, err := mustReturn(t, asking)
		if want := (console.Info{Name: "Testname", Firmware: "0.64.4"}); got != want || err != nil {
			t.Errorf("DeviceInfo = %+v, %v, want %+v", got, err, want)
		}
	})
}

func TestTextBeforeTheSessionEchoIsRemoved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		starting := running(func() error { return c.StartSession(t.Context()) })
		mustWait(t, starting)
		port.send("No application is running\r\n\r\n>: start_rpc_session\r\n\x04\x08\x01")
		if _, err := mustReturn(t, starting); err != nil {
			t.Errorf("StartSession = %v, want nil", err)
		}
		if left := port.left(t); left != "\x04\x08\x01" {
			t.Errorf("left for the session: %q, want %q", left, "\x04\x08\x01")
		}
	})
}

func FuzzOpenFindsThePromptBehindAnything(f *testing.F) {
	f.Add([]byte("\x08\x00\xb2\x01\x87\x08\x1b[\r\n>: "), byte(2))
	f.Add([]byte("Welcome to Flipper Zero\r\n>: \x00"), byte(50))
	banner := recorded(f, "banner")
	f.Fuzz(func(t *testing.T, leftovers []byte, size byte) {
		synctest.Test(t, func(t *testing.T) {
			port, s := connect(t)
			opening := open(t.Context(), s)
			mustWait(t, opening)
			port.sendInPieces(string(leftovers), size)
			if !bytes.Contains(leftovers, []byte("Welcome to Flipper Zero")) {
				mustWait(t, opening)
			}
			port.sendInPieces(banner, size)
			if c, err := mustReturn(t, opening); c == nil || err != nil {
				t.Errorf("Open = %v, %v, want a console", c, err)
			}
		})
	})
}

func FuzzDeviceInfoFindsTheVersionAndHidesIDs(f *testing.F) {
	f.Add("hardware_name                 : Testname\r\n", "firmware_target               : 7\r\n", byte(10))
	f.Add(":\n::\r\r\n", "\x1b[31m", byte(0))
	f.Fuzz(func(t *testing.T, before, after string, size byte) {
		if text := before + after; strings.Contains(text, "firmware_version") || strings.Contains(text, ">: ") {
			t.Skip("looks like the answer itself")
		}
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)
			deviceInfo := func() (console.Info, error) { return c.DeviceInfo(t.Context()) }

			asking := start(deviceInfo)
			mustWait(t, asking)
			port.sendInPieces("device_info\r\n"+before+"\r\nfirmware_version              : 1.5.1\r\n"+after+"\r\n\r\n>: ", size)
			if got, err := mustReturn(t, asking); got.Firmware != "1.5.1" || err != nil {
				t.Errorf("DeviceInfo = %+v, %v, want firmware 1.5.1", got, err)
			}

			asking = start(deviceInfo)
			mustWait(t, asking)
			port.sendInPieces("device_info\r\n"+before+"\r\nhardware_uid                  : 0000000000000000\r\n"+after+"\r\n\r\n>: ", size)
			if _, err := mustReturn(t, asking); err == nil || strings.Contains(err.Error(), "0000000000000000") {
				t.Errorf("without a version: error = %v, want one without the hardware ID", err)
			}
		})
	})
}

func FuzzAnyAppNameComesBackUnchanged(f *testing.F) {
	f.Add("125 kHz RFID", byte(0))
	f.Add(`a" was closed" is running`, byte(7))
	f.Fuzz(func(t *testing.T, name string, size byte) {
		if strings.ContainsAny(name, "\x1b\r\n") {
			t.Skip("terminal codes and line breaks are not part of a name")
		}
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)
			asking := openApp(t.Context(), c)
			mustWait(t, asking)
			port.sendInPieces("loader info\r\nApplication \""+name+"\" is running\r\n\r\n>: ", size)
			if got, err := mustReturn(t, asking); got != (app{name, true}) || err != nil {
				t.Errorf("OpenApp = %+v, %v, want %q, open", got, err, name)
			}
		})
	})
}

// An answer counts only if the firmware's words are really in it.
func FuzzLoaderAnswersAreNeverGuessed(f *testing.F) {
	f.Add("No application is running\r\n", byte(3))
	f.Add("Application \"NFC\" is running\r\n", byte(0))
	f.Add("Application \"NFC\" has to be closed manually\r\n", byte(9))
	f.Add("Application \"NFC\" was closed\r\n", byte(200))
	f.Add("\x1b[31mcould not find command `loader`, try `help`\x1b[0m", byte(1))
	f.Fuzz(func(t *testing.T, text string, size byte) {
		if strings.Contains(text, "\x1b") || strings.Contains(text, "\r\n>: ") {
			t.Skip("the words can be split by terminal codes, or the answer ends early")
		}
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)

			asking := openApp(t.Context(), c)
			mustWait(t, asking)
			port.sendInPieces("loader info\r\n"+text+"\r\n>: ", size)
			got, err := mustReturn(t, asking)
			words := "No application is running"
			if got.open {
				words = `Application "` + got.name + `" is running`
			}
			if err == nil && strings.TrimSpace(text) != words {
				t.Errorf("OpenApp = %+v for %q", got, text)
			}
			if err != nil && len(err.Error()) > 2100 { // 200 characters, each with up to 10 in quotes
				t.Errorf("the error is %d bytes long", len(err.Error()))
			}

			closing := closeApp(t.Context(), c)
			mustWait(t, closing)
			port.sendInPieces("loader close\r\n"+text+"\r\n>: ", size)
			result, err := mustReturn(t, closing)
			words = map[console.CloseResult]string{
				console.CloseNoApp:  "No application is running",
				console.CloseManual: `" has to be closed manually`,
				console.CloseAsked:  `" was closed`,
			}[result]
			if err == nil && (words == "" || !strings.HasSuffix(strings.TrimSpace(text), words)) {
				t.Errorf("CloseApp = %v for %q", result, text)
			}
		})
	})
}

func FuzzStartSessionLeavesTheSessionAlone(f *testing.F) {
	f.Add("\x04\x08\x01\x32\x00", byte(0))
	f.Add("start_rpc_session\r\n\r\n>: ", byte(18))
	f.Fuzz(func(t *testing.T, sent string, size byte) {
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)
			starting := running(func() error { return c.StartSession(t.Context()) })
			mustWait(t, starting)
			port.sendInPieces("start_rpc_session\r\n"+sent, size)
			if _, err := mustReturn(t, starting); err != nil {
				t.Fatalf("StartSession = %v, want nil", err)
			}
			if sent == "" {
				return // reading would wait for more
			}
			if left := port.left(t); left != sent {
				t.Errorf("left for the session: %q, want %q", left, sent)
			}
		})
	})
}
