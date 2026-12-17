package fakeflipper

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestOpeningThePortBringsTheBannerAfter200ms(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		m := connect(t, New())
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if took := time.Since(start); took != 200*time.Millisecond {
			t.Errorf("the prompt took %v, want 200ms", took)
		}
	})
}

func TestConsoleAnswersAsRecorded(t *testing.T) {
	for command, file := range map[string]string{
		"nosuchcommand": "unknown_command.bin",
		"device_info":   "device_info.bin",
		"loader info":   "loader_info_none.bin",
	} {
		synctest.Test(t, func(t *testing.T) {
			m := connect(t, New())
			m.text()
			if got, want := m.command(command), recorded(t, file); got != want {
				t.Errorf("%s: got %q, want %q", command, got, want)
			}
		})
	}
}

func TestLoaderInfoNamesTheOpenApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("Sub-GHz")
		if got := f.OpenAppName(); got != "Sub-GHz" {
			t.Errorf("OpenAppName() = %q, want Sub-GHz", got)
		}
		m := connect(t, f)
		m.text()
		want := "loader info\r\nApplication \"Sub-GHz\" is running\r\n\r\n>: "
		if got := m.command("loader info"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestLoaderCloseReturnsBeforeTheAppHasClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", CloseTakes: 3 * time.Second}})
		f.OpenApp("NFC")
		m := connect(t, f)
		m.text()
		want := "loader close\r\nApplication \"NFC\" was closed\r\n\r\n>: "
		if got := m.command("loader close"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		time.Sleep(3*time.Second - time.Nanosecond)
		if got := f.OpenAppName(); got != "NFC" {
			t.Errorf("just before CloseTakes: OpenAppName() = %q, want NFC", got)
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if got := f.OpenAppName(); got != "" {
			t.Errorf("after CloseTakes: OpenAppName() = %q, want none", got)
		}
	})
}

func TestLoaderCloseWithoutAnApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		want := "loader close\r\nNo application is running\r\n\r\n>: "
		if got := m.command("loader close"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestLoaderCloseLeavesAManualAppOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/Games/snake_game.fap", Name: "Snake Game", Manual: true}})
		f.OpenApp("Snake Game")
		m := connect(t, f)
		m.text()
		want := "loader close\r\nApplication \"Snake Game\" has to be closed manually\r\n\r\n>: "
		if got := m.command("loader close"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		time.Sleep(time.Minute)
		if got := f.OpenAppName(); got != "Snake Game" {
			t.Errorf("OpenAppName() = %q, want Snake Game", got)
		}
	})
}

func TestLoaderExplainsItselfForOtherSubcommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		usage := "Usage:\r\n" +
			"loader <cmd> <args>\r\n" +
			"Cmd list:\r\n" +
			"\tlist\t - List available applications\r\n" +
			"\topen <Application Name:string>\t - Open application by name\r\n" +
			"\tinfo\t - Show loader state\r\n" +
			"\tclose\t - Close the current application\r\n" +
			"\tsignal <signal:number> [arg:hex]\t - Send a signal with an optional argument\r\n"
		for _, command := range []string{"loader", "loader stop", "loader closed"} {
			want := command + "\r\n" + usage + "\r\n>: "
			if got := m.command(command); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	})
}

// loader close came with firmware 0.104.0.
func TestLoaderInfoAndCloseAreUnknownToOldFirmware(t *testing.T) {
	oldUsage := "Usage:\r\n" +
		"loader <cmd> <args>\r\n" +
		"Cmd list:\r\n" +
		"\tlist\t - List available applications\r\n" +
		"\topen <Application Name:string>\t - Open application by name\r\n"
	none := "No application is running\r\n"
	for _, c := range []struct{ firmware, command, want string }{
		{"0.64.3", "loader info", oldUsage},
		{"0.103.1", "loader info", oldUsage},
		{"0.103.1", "loader close", oldUsage},
		{"0.104.0", "loader info", none},
		{"1.0.1", "loader close", none},
		{"custom-build", "loader info", none},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			f.SetFirmware(c.firmware)
			m := connect(t, f)
			m.text()
			if got, want := m.command(c.command), c.command+"\r\n"+c.want+"\r\n>: "; got != want {
				t.Errorf("%s on %s: got %q, want %q", c.command, c.firmware, got, want)
			}
		})
	}
}

func TestConfiguredFirmwareIsShownEverywhere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetFirmware("1.4.3")
		m := connect(t, f)
		if got, want := m.text(), "Firmware version: 1.4.3 1.4.3 (9e810dc3 built on 15-10-2026)\r\n\r\n>: "; !strings.HasSuffix(got, want) {
			t.Errorf("banner ends with %q, want %q", got[len(got)-80:], want)
		}
		got := m.command("device_info")
		for _, want := range []string{
			"\r\nhardware_name                 : Testname\r\n",
			"\r\nfirmware_branch               : 1.4.3\r\n",
			"\r\nfirmware_version              : 1.4.3\r\n",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("device_info has no line %q: %q", want, got)
			}
		}
	})
}

func TestConsoleLineIsTrimmedAndAnEmptyOneOnlyBringsANewPrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		if got, want := m.command(""), "\r\n>: "; got != want {
			t.Errorf("empty line: got %q, want %q", got, want)
		}
		if got, want := m.command("   "), "   \r\n>: "; got != want {
			t.Errorf("only spaces: got %q, want %q", got, want)
		}
		want := " loader info \r\nNo application is running\r\n\r\n>: "
		if got := m.command(" loader info "); got != want {
			t.Errorf("spaces around: got %q, want %q", got, want)
		}
	})
}

func TestConsoleIgnoresLineFeedsAndCtrlCDropsTheLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		want := "loader info\r\nNo application is running\r\n\r\n>: "
		if got := m.command("\nloader\n info"); got != want {
			t.Errorf("with line feeds: got %q, want %q", got, want)
		}
		m.write("loader cl\x03")
		if got, want := m.text(), "loader cl^C\r\n>: "; got != want {
			t.Errorf("Ctrl-C: got %q, want %q", got, want)
		}
		if got := m.command("loader info"); got != want {
			t.Errorf("after Ctrl-C: got %q, want %q", got, want)
		}
	})
}

func TestConsoleIgnoresBytesOutsideASCII(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		want := "loader info\r\nNo application is running\r\n\r\n>: "
		if got := m.command("\xffloader\x80 info\xc3\xa9"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestDroppingAndRaisingDTRBringsAFreshConsole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("NFC")
		m := connect(t, f)
		m.text()
		m.write("half a comm")
		m.arrived()
		m.take(len("half a comm"))
		m.toggleDTR()
		raised := time.Now()
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want the banner", got)
		}
		if took := time.Since(raised); took != 200*time.Millisecond {
			t.Errorf("the prompt took %v, want 200ms", took)
		}
		want := "loader info\r\nApplication \"NFC\" is running\r\n\r\n>: "
		if got := m.command("loader info"); got != want {
			t.Errorf("got %q, want %q: the old line is forgotten and the app still open", got, want)
		}
	})
}

func TestRaisingDTRTwiceDoesNotRestartTheConsole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		if err := m.conn.SetDTR(true); err != nil {
			t.Fatal(err)
		}
		m.quiet(time.Second)
	})
}

func TestInputTheOldConsoleDidNotReadIsLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.write("loader info\r")
		m.toggleDTR()
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want only the banner", got)
		}
		m.quiet(time.Second)
	})
}

func TestCommandThatHasArrivedIsCarriedOutAfterTheDTRDrop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.OpenApp("NFC")
		m := connect(t, f)
		m.text()
		f.SetSilent(true) // so that the command still waits when DTR drops
		m.write("loader close\r")
		m.toggleDTR()
		f.SetSilent(false)
		if got, want := m.text(), recorded(t, "banner.bin"); got != want {
			t.Errorf("got %q, want only the banner, because the answer is lost", got)
		}
		if got := f.OpenAppName(); got != "" {
			t.Errorf("OpenAppName() = %q, want none, because the command had arrived", got)
		}
	})
}

func TestResetDuringTheGreetingIsSlow(t *testing.T) {
	const ms = time.Millisecond
	for _, c := range []struct {
		age, takes time.Duration // of the old console, and of the new one until its prompt
		open       string        // the app that is open in the end
	}{
		{100 * ms, 200 * ms, "NFC"}, // the old one ends at once and reads nothing
		{150 * ms, 4000 * ms, ""},   // measured on the real Flipper
		{250 * ms, 200 * ms, ""},    // it has carried out the command already
	} {
		synctest.Test(t, func(t *testing.T) {
			f := New()
			f.OpenApp("NFC")
			m := connect(t, f)
			m.write("loader close\r")
			time.Sleep(c.age)
			old, _ := m.arrived()
			m.take(len(old))
			m.toggleDTR()
			raised := time.Now()
			if got, want := m.text(), recorded(t, "banner.bin"); got != want {
				t.Errorf("%v old: got %q, want only the banner", c.age, got)
			}
			if took := time.Since(raised); took != c.takes {
				t.Errorf("%v old: the next prompt took %v, want %v", c.age, took, c.takes)
			}
			if got := f.OpenAppName(); got != c.open {
				t.Errorf("%v old: OpenAppName() = %q, want %q", c.age, got, c.open)
			}
		})
	}
}

func TestWordsAfterACommandAreIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		m.startSession("start_rpc_session now")
		m.request(ping(1, "a"))
		m.expect(pong(1, "a"))
	})
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		want := "loader info now\r\nNo application is running\r\n\r\n>: "
		if got := m.command("loader info now"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestEndlessConsoleLineIsCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		line := strings.Repeat("x", 10_000)
		want := line + "\r\n\x1b[31mcould not find command `" + line[:256] + "`, try `help`\x1b[0m\r\n>: "
		if got := m.command(line); got != want {
			t.Errorf("got %d bytes that end with %q, want %d that end with %q", len(got), got[len(got)-60:], len(want), want[len(want)-60:])
		}
	})
}

func TestLoaderCommandsWaitWhileAnAppLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", StartTakes: 4 * time.Second}})
		m := openSession(t, f)
		m.tap(ok)
		m.tap(ok)
		began := time.Now()
		m.toggleDTR()
		m.text()
		m.command("device_info")
		if took := time.Since(began); took != 200*time.Millisecond {
			t.Errorf("a new console and device_info took %v, want 200ms, because they don't need the loader", took)
		}
		want := "loader info\r\nApplication \"Sub-GHz\" is running\r\n\r\n>: "
		if got := m.command("loader info"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if took := time.Since(began); took != 4*time.Second {
			t.Errorf("loader info was answered after %v, want 4s, when the app is open", took)
		}
	})
}

func TestAppThatClosesLateLeavesANewerOneOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetApps([]App{{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", CloseTakes: 3 * time.Second}})
		f.OpenApp("NFC")
		m := connect(t, f)
		m.text()
		m.command("loader close")
		f.OpenApp("Passport") // someone was faster on the Flipper
		time.Sleep(time.Minute)
		if got := f.OpenAppName(); got != "Passport" {
			t.Errorf("OpenAppName() = %q, want Passport", got)
		}
	})
}
