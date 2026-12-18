package console_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"unicode"

	"flippermanager/internal/console"
)

// freeAnswer is how firmware 1.5.1 answers free, here with made-up numbers.
const freeAnswer = "free\r\n" +
	"Free heap size: 30720\r\n" +
	"Total heap size: 190464\r\n" +
	"Minimum heap size: 20480\r\n" +
	"Maximum heap block: 26624\r\n" +
	"Pool free: 4096\r\n" +
	"Maximum pool block: 3072\r\n" +
	"\r\n>: "

func freeMemory(ctx context.Context, c *console.Console) <-chan outcome[console.Memory] {
	return start(func() (console.Memory, error) { return c.FreeMemory(ctx) })
}

// Of the six lines, the manager needs two: all free memory, and the largest block
// that one allocation can get.
func TestFreeMemoryReadsFreeHeapAndTheLargestBlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		port, c := ready(t)
		asking := freeMemory(t.Context(), c)
		mustWait(t, asking)
		if port.typed != "free\r" {
			t.Errorf("the Flipper got %q, want %q", port.typed, "free\r")
		}
		port.send(freeAnswer)
		got, err := mustReturn(t, asking)
		if want := (console.Memory{Free: 30720, Largest: 26624}); got != want || err != nil {
			t.Errorf("FreeMemory = %+v, %v, want %+v", got, err, want)
		}
	})
}

// Other firmware may print more or fewer lines, or in another order.
func TestFreeMemoryFindsItsLinesAmongOthers(t *testing.T) {
	for name, test := range map[string]struct {
		answer string
		want   console.Memory
	}{
		"only the two lines":     {"Free heap size: 1\r\nMaximum heap block: 2\r\n", console.Memory{Free: 1, Largest: 2}},
		"the other order":        {"Maximum heap block: 2\r\nFree heap size: 1\r\n", console.Memory{Free: 1, Largest: 2}},
		"a line in between":      {"Free heap size: 1\r\n[I][Loader] Started\r\nMaximum heap block: 2\r\n", console.Memory{Free: 1, Largest: 2}},
		"colour codes":           {"\x1b[32mFree heap size: 1\x1b[0m\r\nMaximum heap block: \x1b[1m2\x1b[0m\r\n", console.Memory{Free: 1, Largest: 2}},
		"nothing free":           {"Free heap size: 0\r\nMaximum heap block: 0\r\n", console.Memory{}},
		"the most that %zu says": {"Free heap size: 4294967295\r\nMaximum heap block: 4294967295\r\n", console.Memory{Free: 4294967295, Largest: 4294967295}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				asking := freeMemory(t.Context(), c)
				mustWait(t, asking)
				port.send("free\r\n" + test.answer + "\r\n>: ")
				if got, err := mustReturn(t, asking); got != test.want || err != nil {
					t.Errorf("FreeMemory = %+v, %v, want %+v", got, err, test.want)
				}
			})
		})
	}
}

// An answer without both lines in the firmware's words says nothing that the
// manager can rely on.
func TestFreeMemoryRefusesAnAnswerItCannotRead(t *testing.T) {
	unknown := strings.ReplaceAll(recorded(t, "unknown_command"), "nosuchcommand", "free")
	both := func(free, largest string) string {
		return "free\r\nFree heap size: " + free + "\r\nMaximum heap block: " + largest + "\r\n\r\n>: "
	}
	for name, test := range map[string]struct{ answer, want string }{
		"unknown command":       {unknown, "could not find command `free`"},
		"no free heap":          {"free\r\nTotal heap size: 190464\r\nMaximum heap block: 26624\r\n\r\n>: ", "Total heap size"},
		"no largest block":      {"free\r\nFree heap size: 30720\r\nMaximum pool block: 3072\r\n\r\n>: ", "Maximum pool block"},
		"other words":           {"free\r\nFree heap: 30720\r\nLargest heap block: 26624\r\n\r\n>: ", "Free heap: 30720"},
		"a sign":                {both("-1", "26624"), "-1"},
		"a plus":                {both("30720", "+26624"), "+26624"},
		"a unit":                {both("30720 bytes", "26624"), "bytes"},
		"a space too many":      {both(" 30720", "26624"), "  30720"},
		"no number":             {both("", "26624"), "Free heap size: "},
		"more than %zu can say": {both("30720", "4294967296"), "4294967296"},
		"a fraction":            {both("30.7", "26624"), "30.7"},
		"two answers":           {"free\r\nFree heap size: 1\r\nMaximum heap block: 2\r\nFree heap size: 3\r\nMaximum heap block: 4\r\n\r\n>: ", "Free heap size: 3"},
		"inside another line":   {"free\r\nNote: Free heap size: 1\r\nNote: Maximum heap block: 2\r\n\r\n>: ", "Note: "},
		"nothing whatsoever":    {"free\r\n\r\n>: ", "free"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port, c := ready(t)
				asking := freeMemory(t.Context(), c)
				mustWait(t, asking)
				port.send(test.answer)
				got, err := mustReturn(t, asking)
				if got != (console.Memory{}) || !errors.Is(err, console.ErrUnexpected) {
					t.Fatalf("FreeMemory = %+v, %v, want an unexpected answer", got, err)
				}
				if !strings.HasPrefix(err.Error(), "console: unexpected answer to free: ") || !strings.Contains(err.Error(), test.want) {
					t.Errorf("error = %v, want one about free with %q in it", err, test.want)
				}
				if strings.ContainsFunc(err.Error(), unicode.IsControl) || len(err.Error()) > 500 {
					t.Errorf("error = %q, want it short and without control characters", err)
				}
			})
		})
	}
}

func TestFreeMemoryAnswerCanBeSplitAnywhere(t *testing.T) {
	everySplit(t, freeAnswer, console.Memory{Free: 30720, Largest: 26624},
		func(ctx context.Context, c *console.Console) (console.Memory, error) { return c.FreeMemory(ctx) })
}

// A number counts only if the firmware's line with it is really in the answer.
func FuzzFreeMemoryNeverGuesses(f *testing.F) {
	f.Add("Free heap size: 30720\r\nMaximum heap block: 26624\r\n", byte(4))
	f.Add("Maximum heap block: 7\r\nPool free: 1\r\nFree heap size: 8\r\n", byte(0))
	f.Add("Free heap size: 08\r\nMaximum heap block: 1e3\r\n", byte(30))
	f.Add("\r\n", byte(2))
	f.Fuzz(func(t *testing.T, text string, size byte) {
		if strings.Contains(text, "\x1b") || strings.Contains(text, "\r\n>: ") {
			t.Skip("the words can be split by terminal codes, or the answer ends early")
		}
		synctest.Test(t, func(t *testing.T) {
			port, c := ready(t)
			asking := freeMemory(t.Context(), c)
			mustWait(t, asking)
			port.sendInPieces("free\r\n"+text+"\r\n>: ", size)
			got, err := mustReturn(t, asking)
			if err != nil {
				if !errors.Is(err, console.ErrUnexpected) || len(err.Error()) > 2100 { // 200 characters, each with up to 10 in quotes
					t.Errorf("FreeMemory = %v for %q", err, text)
				}
				return
			}
			lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
			for label, value := range map[string]int{"Free heap size: ": got.Free, "Maximum heap block: ": got.Largest} {
				found := 0
				for _, line := range lines {
					if number, ok := strings.CutPrefix(strings.TrimSpace(line), label); ok {
						found++
						if n, err := strconv.ParseUint(number, 10, 32); err != nil || int(n) != value {
							t.Errorf("FreeMemory = %+v for %q, which says %q", got, text, line)
						}
					}
				}
				if found != 1 {
					t.Errorf("FreeMemory = %+v for %q, which has %d lines that begin with %q", got, text, found, label)
				}
			}
		})
	})
}
