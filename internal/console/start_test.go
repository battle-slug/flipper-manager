package console_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode"

	"flippermanager/internal/console"
)

const nfcPath = "/ext/apps/NFC/nfc.fap"

// startApp runs StartApp in the background.
func startApp(ctx context.Context, c *console.Console, path string) <-chan outcome[struct{}] {
	return running(func() error { return c.StartApp(ctx, path) })
}

// An app that loads answers nothing, and a large one takes seconds. The console
// answers nothing else meanwhile.
func TestStartAppTypesThePathInQuotesAndWaitsForTheApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		starting := startApp(t.Context(), c, nfcPath)
		mustWait(t, starting)
		if want := `loader open "` + nfcPath + "\"\r"; port.typed != want {
			t.Errorf("the Flipper got %q, want %q", port.typed, want)
		}
		time.Sleep(15*time.Second - time.Millisecond)
		mustWait(t, starting)
		port.send(`loader open "` + nfcPath + "\"\r\n\r\n>: ")
		if _, err := mustReturn(t, starting); err != nil {
			t.Errorf("StartApp = %v, want no error", err)
		}
	})
}

// reasons are the loader's reasons that StartApp tells apart.
var reasons = []error{console.ErrNoMemory, console.ErrCantStart, console.ErrAppOpen, console.ErrNotFound}

// The real Flipper says Preload failed, /ext/apps/NFC/nfc.fap: Not enough memory,
// where a session only says that the app can't start.
func TestStartAppSaysWhyTheAppDidNotStart(t *testing.T) {
	for answer, want := range map[string]error{
		"Preload failed, " + nfcPath + ": Not enough memory":                                          console.ErrNoMemory,
		"Load failed, " + nfcPath + ": Not enough memory":                                             console.ErrNoMemory,
		"Preload failed, " + nfcPath + ": Invalid file":                                               console.ErrCantStart,
		"Preload failed, " + nfcPath + ": Update Application to use with this Firmware (ApiTooOld)":   console.ErrCantStart,
		"Load failed, " + nfcPath + ": Update Firmware to use with this Application (MissingImports)": console.ErrCantStart,
		"Plugin " + nfcPath + " is not runnable":                                                      console.ErrCantStart,
		`Loader is locked, please close the "Sub-GHz" first`:                                          console.ErrAppOpen,
		"Loader is locked":                        console.ErrAppOpen,
		`Application "` + nfcPath + `" not found`: console.ErrNotFound,
		// Only the beginning of the line counts, and a file name can say anything.
		`Application "/ext/apps/Tools/Loader is locked.fap" not found`: console.ErrNotFound,
	} {
		t.Run(answer, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				starting := startApp(t.Context(), c, nfcPath)
				mustWait(t, starting)
				port.send(`loader open "` + nfcPath + "\"\r\n" + answer + "\r\n\r\n>: ")
				_, err := mustReturn(t, starting)
				if err == nil || err.Error() != answer {
					t.Fatalf("error = %v, want the loader's words as its text", err)
				}
				for _, reason := range reasons {
					if errors.Is(err, reason) != (reason == want) {
						t.Errorf("errors.Is(err, %v) = %t, want it only for %v", reason, errors.Is(err, reason), want)
					}
				}
				if errors.Is(err, console.ErrUnexpected) {
					t.Errorf("errors.Is(err, ErrUnexpected) = true, want only the loader's reason")
				}
			})
		})
	}
}

// Words that only look like a reason, more than one answer and other firmware
// are not guessed at.
func TestStartAppRefusesAnUnexpectedAnswer(t *testing.T) {
	unknown := strings.ReplaceAll(recorded(t, "unknown_command"), "nosuchcommand", "loader")
	for name, test := range map[string]struct{ answer, want string }{
		"something else":           {"loader open \"" + nfcPath + "\"\r\nSomething else\r\n\r\n>: ", "Something else"},
		"two answers":              {"loader open \"" + nfcPath + "\"\r\nLoader is locked\r\nSomething else\r\n\r\n>: ", "Something else"},
		"not found and more":       {"loader open \"" + nfcPath + "\"\r\nApplication \"NFC\" not found\r\nNote\r\n\r\n>: ", "Note"},
		"the answer to info":       {"loader open \"" + nfcPath + "\"\r\nApplication \"NFC\" is running\r\n\r\n>: ", "is running"},
		"no name that is missing":  {"loader open \"" + nfcPath + "\"\r\nApplication not found\r\n\r\n>: ", "not found"},
		"unknown command":          {strings.Replace(unknown, "loader", "loader open \""+nfcPath+"\"", 1), "could not find command `loader`"},
		"old firmware":             {"loader open \"" + nfcPath + "\"\r\n" + oldUsage + "\r\n>: ", "loader <cmd> <args>"},
		"longer than any reason":   {"loader open \"" + nfcPath + "\"\r\nPreload failed, " + strings.Repeat("x", 400) + "\r\n\r\n>: ", "Preload failed, xxx"},
		"memory in another answer": {"loader open \"" + nfcPath + "\"\r\nPlugin x: Not enough memory is fine\r\n\r\n>: ", "Not enough memory is fine"},
		"memory without a file":    {"loader open \"" + nfcPath + "\"\r\nNot enough memory\r\n\r\n>: ", "Not enough memory"},
		"not runnable, no plugin":  {"loader open \"" + nfcPath + "\"\r\nApplication " + nfcPath + " is not runnable\r\n\r\n>: ", "is not runnable"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				starting := startApp(t.Context(), c, nfcPath)
				mustWait(t, starting)
				port.send(test.answer)
				_, err := mustReturn(t, starting)
				if err == nil || !strings.HasPrefix(err.Error(), "console: unexpected answer to loader open: ") || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("error = %v, want one about an unexpected answer with %q in it", err, test.want)
				}
				if !errors.Is(err, console.ErrUnexpected) {
					t.Errorf("errors.Is(err, ErrUnexpected) = false for %v", err)
				}
				for _, reason := range reasons {
					if errors.Is(err, reason) {
						t.Errorf("errors.Is(err, %v) = true, want none of the loader's reasons", reason)
					}
				}
				if strings.ContainsFunc(err.Error(), unicode.IsControl) || len(err.Error()) > 500 {
					t.Errorf("error = %q, want it short and without control characters", err)
				}
			})
		})
	}
}

// The console takes a name in quotes as it is, up to the next quote, and only
// plain ASCII. A line break would end the command, and a tab completes one.
func TestStartAppTypesNothingThatTheConsoleCannotTake(t *testing.T) {
	for _, path := range []string{
		`/ext/apps/Games/say "hi".fap`,
		"/ext/apps/Games/a\rloader close.fap",
		"/ext/apps/Games/a\nb.fap",
		"/ext/apps/Games/a\tb.fap",
		"/ext/apps/Games/a\x7fb.fap",
		"/ext/apps/Games/größe.fap",
		"/ext/apps/Games/\xff.fap",
		"",
		"/" + strings.Repeat("x", 200),
	} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				if console.CanType(path) {
					t.Errorf("CanType(%q) = true, want false", path)
				}
				err := c.StartApp(t.Context(), path)
				if err == nil || !strings.HasPrefix(err.Error(), "console: ") || strings.ContainsFunc(err.Error(), unicode.IsControl) {
					t.Errorf("StartApp(%q) = %v, want a console error without control characters", path, err)
				}
				for _, reason := range reasons {
					if errors.Is(err, reason) {
						t.Errorf("errors.Is(err, %v) = true, want none of the loader's reasons", reason)
					}
				}
				if port.typed != "" {
					t.Errorf("the Flipper got %q, want nothing", port.typed)
				}
			})
		})
	}
}

func TestPathsThatTheConsoleCanTake(t *testing.T) {
	for _, path := range []string{
		nfcPath,
		"/ext/apps/My Games/snake game (2).fap",
		`/ext/apps/Tools/a\b'c.fap`,
		"/" + strings.Repeat("x", 199),
		"x",
	} {
		if !console.CanType(path) {
			t.Errorf("CanType(%q) = false, want true", path)
		}
	}
}

// A reason counts only if the loader's words are really in the answer.
func FuzzStartAppNeverGuessesAReason(f *testing.F) {
	f.Add("Preload failed, /ext/apps/NFC/nfc.fap: Not enough memory\r\n", byte(4))
	f.Add("Load failed, /ext/apps/NFC/nfc.fap: Update Firmware to use with this Application (MissingImports)\r\n", byte(0))
	f.Add("Plugin /ext/apps/NFC/nfc.fap is not runnable\r\n", byte(9))
	f.Add("Loader is locked, please close the \"Sub-GHz\" first\r\n", byte(200))
	f.Add("Application \"/ext/apps/NFC/nfc.fap\" not found\r\n", byte(1))
	f.Add("\r\n", byte(2))
	f.Fuzz(func(t *testing.T, text string, size byte) {
		if strings.Contains(text, "\x1b") || strings.Contains(text, "\r\n>: ") {
			t.Skip("the words can be split by terminal codes, or the answer ends early")
		}
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)
			starting := startApp(t.Context(), c, nfcPath)
			mustWait(t, starting)
			port.sendInPieces("loader open \""+nfcPath+"\"\r\n"+text+"\r\n>: ", size)
			_, err := mustReturn(t, starting)
			words := map[error]string{
				console.ErrNoMemory:  "Not enough memory",
				console.ErrCantStart: "failed, ",
				console.ErrAppOpen:   "Loader is locked",
				console.ErrNotFound:  "\" not found",
			}
			switch {
			case err == nil && strings.TrimSpace(text) != "":
				t.Errorf("StartApp = nil for %q", text)
			case err == nil:
			case len(err.Error()) > 2100: // 200 characters, each with up to 10 in quotes
				t.Errorf("the error is %d bytes long", len(err.Error()))
			case strings.HasPrefix(err.Error(), "console: unexpected answer to loader open: "):
			case !strings.Contains(text, err.Error()) || strings.ContainsAny(err.Error(), "\r\n"):
				t.Errorf("StartApp = %q for %q, want one line of the answer", err, text)
			default:
				for reason, said := range words {
					if errors.Is(err, reason) && !strings.Contains(err.Error(), said) && !strings.HasSuffix(err.Error(), " is not runnable") {
						t.Errorf("StartApp = %v (%v) for %q", err, reason, text)
					}
				}
			}
		})
	})
}
