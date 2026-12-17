// Package console talks to the Flipper's text console. It does what the binary
// session cannot: it names the open app and closes it.
package console

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"flippermanager/internal/usb"
)

// ErrNoPrompt means the Flipper did not answer within 5 seconds.
var ErrNoPrompt = errors.New("console: the Flipper shows no prompt")

const (
	// greeting is part of the banner that every new console starts with.
	greeting = "Welcome to Flipper Zero"
	// prompt is what the console shows when it is ready for a command.
	prompt = "\r\n>: "
)

// terminalCode matches the codes that colour text or move the cursor.
var terminalCode = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// Console is a text console that is ready for a command. Only one goroutine at a
// time may use it.
//
// Its methods wait at most 5 seconds and then return ErrNoPrompt. They return the
// error of the stream when the port goes away.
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
	err := ask(ctx, s, reset, func(unread []byte) int {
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
// together may take 5 seconds. find gets the unread input and returns how many
// bytes to remove once the answer is complete, and 0 before that.
func ask(ctx context.Context, s *usb.Stream, act func() error, find func(unread []byte) int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	limited, cancel := context.WithTimeout(ctx, 5*time.Second)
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
func (c *Console) send(ctx context.Context, command string, find func(unread []byte) int) error {
	return ask(ctx, c.stream, func() error {
		c.stream.Discard() // may hold a late answer to an earlier command
		return c.stream.Write([]byte(command + "\r"))
	}, find)
}

// run types a command and returns what it prints.
func (c *Console) run(ctx context.Context, command string) (string, error) {
	echo := []byte(command + "\r\n")
	var printed string
	err := c.send(ctx, command, func(unread []byte) int {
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
	answer, err := c.run(ctx, "device_info")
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
	return fmt.Errorf("console: unexpected answer to %s: %.200q", command, answer)
}

// OpenApp reports whether an app is open on the Flipper, and its name.
func (c *Console) OpenApp(ctx context.Context) (name string, open bool, err error) {
	answer, err := c.run(ctx, "loader info")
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
	answer, err := c.run(ctx, "loader close")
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

// StartSession switches the port from the console to a binary session. Whatever
// the Flipper sends after the echo of the command stays unread for the session.
// After an error the Flipper may have switched all the same, so Open a new
// console.
func (c *Console) StartSession(ctx context.Context) error {
	const command = "start_rpc_session"
	echo := []byte(command + "\r\n")
	return c.send(ctx, command, func(unread []byte) int {
		start := bytes.Index(unread, echo)
		if start < 0 {
			return 0
		}
		return start + len(echo)
	})
}
