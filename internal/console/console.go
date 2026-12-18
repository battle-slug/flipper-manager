// Package console talks to the Flipper's text console. It does what the binary
// session cannot: it names the open app, closes it, and says why an app doesn't
// start.
package console

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"flippermanager/internal/usb"
)

var (
	// ErrNoPrompt means the Flipper did not answer in time.
	ErrNoPrompt = errors.New("console: the Flipper shows no prompt")
	// ErrUnexpected means the Flipper gave an answer that the console doesn't know,
	// such as one of other firmware. The port is fine.
	ErrUnexpected = errors.New("console: unexpected answer")
)

const (
	// greeting is part of the banner that every new console starts with.
	greeting = "Welcome to Flipper Zero"
	// prompt is what the console shows when it is ready for a command.
	prompt = "\r\n>: "
	// answerTime is how long the Flipper may take for an answer.
	answerTime = 5 * time.Second
	// startTime is how long it may take to load an app. It answers nothing else
	// meanwhile.
	startTime = 15 * time.Second
)

// terminalCode matches the codes that colour text or move the cursor.
var terminalCode = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// Console is a text console that is ready for a command. Only one goroutine at a
// time may use it.
//
// Its methods wait at most 5 seconds, StartApp 15, and then return ErrNoPrompt.
// They return the error of the stream when the port goes away.
type Console struct {
	stream *usb.Stream
}

// Open ends whatever is running on the port, such as a session, and waits for a
// fresh console. The app that is open on the Flipper stays open.
func Open(ctx context.Context, s *usb.Stream) (*Console, error) {
	reset := func() error {
		if err := s.SetDTR(false); err != nil {
			return err
		}
		s.Discard() // what the old console or session has sent
		return s.SetDTR(true)
	}
	err := ask(ctx, s, answerTime, reset, func(unread []byte) int {
		// Data of an old session can still come first, and can end like a prompt.
		if !bytes.HasSuffix(unread, []byte(prompt)) || !bytes.Contains(unread, []byte(greeting)) {
			return 0
		}
		return len(unread)
	})
	if err != nil {
		return nil, err
	}
	return &Console{s}, nil
}

// ask does something that the Flipper answers and waits for the answer. Both
// together may take as long as limit. find gets the unread input and returns how
// many bytes to remove once the answer is complete, and 0 before that.
func ask(ctx context.Context, s *usb.Stream, limit time.Duration, act func() error, find func(unread []byte) int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := act(); err != nil {
		return err
	}
	_, err := s.Next(limited, func(unread []byte) (int, bool, error) {
		n := find(unread)
		return n, n > 0, nil
	})
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return ErrNoPrompt
	}
	return err
}

// send types a command and waits for the answer like ask.
func (c *Console) send(ctx context.Context, limit time.Duration, command string, find func(unread []byte) int) error {
	return ask(ctx, c.stream, limit, func() error {
		c.stream.Discard() // may hold a late answer to an earlier command
		return c.stream.Write([]byte(command + "\r"))
	}, find)
}

// run types a command and returns what it prints.
func (c *Console) run(ctx context.Context, limit time.Duration, command string) (string, error) {
	echo := []byte(command + "\r\n")
	var printed string
	err := c.send(ctx, limit, command, func(unread []byte) int {
		answer, ended := bytes.CutSuffix(unread, []byte(prompt))
		start := bytes.LastIndex(answer, echo) // a late answer to the same command can come first
		if !ended || start < 0 {
			return 0
		}
		printed = string(answer[start+len(echo):])
		return len(unread)
	})
	return strings.TrimSpace(terminalCode.ReplaceAllString(printed, "")), err
}

// Info describes the Flipper.
type Info struct {
	Name, Firmware string
}

// DeviceInfo asks for the Flipper's name, which is empty if it has none, and its
// firmware version.
func (c *Console) DeviceInfo(ctx context.Context) (Info, error) {
	answer, err := c.run(ctx, answerTime, "device_info")
	if err != nil {
		return Info{}, err
	}
	var info Info
	for line := range strings.Lines(answer) {
		key, value, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(key) {
		case "hardware_name":
			info.Name = strings.TrimSpace(value)
		case "firmware_version":
			info.Firmware = strings.TrimSpace(value)
		}
	}
	if info.Firmware == "" {
		// The answer holds hardware IDs, so it must not become part of the error.
		return Info{}, errors.New("console: device_info shows no firmware_version")
	}
	return info, nil
}

// noApp is what the loader commands print when no app is open.
const noApp = "No application is running"

// appName finds NAME in an answer such as `Application "NAME" is running`. The
// name can hold quotes itself. A line break would mean more than one answer.
func appName(answer, state string) (name string, ok bool) {
	rest, started := strings.CutPrefix(answer, `Application "`)
	name, ended := strings.CutSuffix(rest, `" `+state)
	return name, started && ended && !strings.ContainsAny(name, "\r\n")
}

func unexpected(command, answer string) error {
	return fmt.Errorf("%w to %s: %.200q", ErrUnexpected, command, answer)
}

// OpenApp reports whether an app is open on the Flipper, and its name.
func (c *Console) OpenApp(ctx context.Context) (name string, open bool, err error) {
	answer, err := c.run(ctx, answerTime, "loader info")
	if err != nil {
		return "", false, err
	}
	if answer == noApp {
		return "", false, nil
	}
	name, open = appName(answer, "is running")
	if !open {
		return "", false, unexpected("loader info", answer)
	}
	return name, true, nil
}

// CloseResult says what came of the request to close the open app. It is 0
// together with an error.
type CloseResult int

const (
	// CloseAsked means the app accepted the request. It may still be closing.
	CloseAsked CloseResult = iota + 1
	// CloseNoApp means no app was open.
	CloseNoApp
	// CloseManual means the app has to be closed on the Flipper itself.
	CloseManual
)

// CloseApp asks the open app to close.
func (c *Console) CloseApp(ctx context.Context) (CloseResult, error) {
	answer, err := c.run(ctx, answerTime, "loader close")
	if err != nil {
		return 0, err
	}
	if answer == noApp {
		return CloseNoApp, nil
	}
	if _, ok := appName(answer, "has to be closed manually"); ok {
		return CloseManual, nil
	}
	if _, ok := appName(answer, "was closed"); ok {
		return CloseAsked, nil
	}
	return 0, unexpected("loader close", answer)
}

// Memory is the Flipper's free working memory, in bytes.
type Memory struct {
	Free    int // in all
	Largest int // in its largest free block, the most that one allocation can get
}

// FreeMemory asks how much working memory is free. Firmware 1.5.1 answers with
// six lines, and two of them say this.
func (c *Console) FreeMemory(ctx context.Context) (Memory, error) {
	answer, err := c.run(ctx, answerTime, "free")
	if err != nil {
		return Memory{}, err
	}
	free, freeSaid := number(answer, "Free heap size: ")
	largest, largestSaid := number(answer, "Maximum heap block: ")
	if !freeSaid || !largestSaid {
		return Memory{}, unexpected("free", answer)
	}
	return Memory{Free: free, Largest: largest}, nil
}

// number returns the number on the one line of an answer that begins with label.
// The firmware prints it with %zu, which takes up to 32 bits on the Flipper.
func number(answer, label string) (n int, ok bool) {
	lines := 0
	for line := range strings.Lines(answer) {
		digits, found := strings.CutPrefix(strings.TrimRight(line, "\r\n"), label)
		if !found {
			continue
		}
		lines++
		value, err := strconv.ParseUint(digits, 10, 32) // no sign, space or unit
		if err != nil {
			return 0, false
		}
		n = int(value)
	}
	return n, lines == 1
}

// The loader's reasons for not starting an app.
var (
	// ErrNoMemory means the Flipper has too little free memory to load the app.
	ErrNoMemory = errors.New("console: not enough free memory for the app")
	// ErrCantStart means that the app can't start for another reason, such as a
	// file that doesn't match the firmware.
	ErrCantStart = errors.New("console: the app cannot start")
	// ErrAppOpen means another app is open.
	ErrAppOpen = errors.New("console: another app is open")
	// ErrNotFound means there is no such app.
	ErrNotFound = errors.New("console: no such app")
)

// refusal is a reason of the loader in its own words, which are its text.
type refusal struct {
	reason error
	words  string
}

func (r refusal) Error() string { return r.words }
func (r refusal) Unwrap() error { return r.reason }

// StartApp opens the app in this file, as the Flipper's menu does, and waits until
// it has loaded. Unlike a session, the console says why an app doesn't start. The
// error is then one of the loader's reasons above, with the loader's own line as
// its text. A path that CanType refuses is not typed at all.
func (c *Console) StartApp(ctx context.Context, path string) error {
	const command = "loader open"
	if !CanType(path) {
		return fmt.Errorf("console: %s can't take the path %.200q", command, path)
	}
	answer, err := c.run(ctx, startTime, command+` "`+path+`"`)
	if err != nil || answer == "" {
		return err
	}
	if reason := loaderReason(answer); reason != nil {
		return refusal{reason, answer}
	}
	return unexpected(command, answer)
}

// maxPath keeps the command far below the longest line that the console takes.
const maxPath = 200

// CanType reports whether StartApp can type this path. The console takes plain
// ASCII only, and a name in quotes up to the next quote. A line break would end
// the command, and a tab completes one.
func CanType(path string) bool {
	return path != "" && len(path) <= maxPath && !strings.ContainsFunc(path, func(r rune) bool {
		return r < ' ' || r > '~' || r == '"'
	})
}

// maxReason is more than any line in which the loader says why it didn't start an
// app that StartApp can type.
const maxReason = 400

// loaderReason returns the reason that the loader gives in its answer, or nil if
// the answer is not one line that gives one.
func loaderReason(answer string) error {
	switch {
	case len(answer) > maxReason, strings.ContainsAny(answer, "\r\n"):
		return nil
	case strings.HasSuffix(answer, ": Not enough memory"):
		return ErrNoMemory
	case strings.HasPrefix(answer, "Preload failed, "), strings.HasPrefix(answer, "Load failed, "),
		strings.HasPrefix(answer, "Plugin ") && strings.HasSuffix(answer, " is not runnable"):
		return ErrCantStart
	case strings.HasPrefix(answer, "Loader is locked"):
		return ErrAppOpen
	case strings.HasPrefix(answer, `Application "`) && strings.HasSuffix(answer, `" not found`):
		return ErrNotFound
	}
	return nil
}

// StartSession switches the port from the console to a binary session. Whatever
// the Flipper sends after the echo of the command stays unread for the session.
// After an error the Flipper may have switched all the same, so Open a new
// console.
func (c *Console) StartSession(ctx context.Context) error {
	const command = "start_rpc_session"
	echo := []byte(command + "\r\n")
	return c.send(ctx, answerTime, command, func(unread []byte) int {
		start := bytes.Index(unread, echo)
		if start < 0 {
			return 0
		}
		return start + len(echo)
	})
}
