// Package machost is the real Mac: it finds the Flipper, sees which programs
// hold its port, and opens it.
package machost

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"

	"flippermanager/internal/usb"
)

// New returns the real Mac.
func New() usb.Host {
	return &host{listPorts: enumerator.GetDetailedPortsList, run: run, openPort: serial.Open}
}

// host asks the Mac through the functions below, so that tests can answer.
type host struct {
	listPorts func(probe ...func(vid, pid string) bool) ([]*enumerator.PortDetails, error)
	// run runs a program. Its exit code is not part of err.
	run      func(ctx context.Context, program string, args ...string) (stdout, stderr string, exit int, err error)
	openPort func(path string, mode *serial.Mode) (serial.Port, error)
}

func (h *host) Find(ctx context.Context) ([]usb.Port, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	list, err := h.listPorts()
	if err != nil {
		return nil, fmt.Errorf("machost: list serial ports: %w", err)
	}
	var ports []usb.Port
	for _, port := range list {
		name, ok := strings.CutPrefix(port.SerialNumber, "flip_")
		if !ok || !strings.EqualFold(port.VID, "0483") || !strings.EqualFold(port.PID, "5740") {
			continue // other devices use these IDs too, so all three must match
		}
		if port.Name != "" { // just plugged in, the path comes a moment later
			ports = append(ports, usb.Port{Path: port.Name, Name: name})
		}
	}
	slices.SortFunc(ports, func(a, b usb.Port) int { return cmp.Compare(a.Path, b.Path) })
	return ports, nil
}

func (h *host) Holders(ctx context.Context, p usb.Port) ([]usb.Holder, error) {
	twin := strings.Replace(p.Path, "/dev/cu.", "/dev/tty.", 1)
	found, err := h.ask(ctx, "/usr/sbin/lsof", "-w", "-F", "p", "--", p.Path, twin)
	if err != nil {
		return nil, err
	}
	var pids []string
	for line := range strings.Lines(found) {
		if pid, ok := strings.CutPrefix(strings.TrimSpace(line), "p"); ok {
			number, err := parsePID(pid)
			if err != nil {
				return nil, err
			}
			if number != os.Getpid() {
				pids = append(pids, pid)
			}
		}
	}
	if len(pids) == 0 {
		return nil, nil
	}
	programs, err := h.ask(ctx, "/bin/ps", "-o", "pid=,comm=", "-p", strings.Join(pids, ","))
	if err != nil {
		return nil, err
	}
	var holders []usb.Holder
	for line := range strings.Lines(programs) {
		first, program, _ := strings.Cut(strings.TrimSpace(line), " ")
		pid, err := parsePID(first)
		if err != nil {
			return nil, err
		}
		holders = append(holders, usb.Holder{PID: pid, Name: programName(program)})
	}
	return holders, nil
}

// ask runs one of the Mac's own programs and returns what it found. If it finds
// nothing, or not everything, it exits with 1 and says nothing more.
func (h *host) ask(ctx context.Context, program string, args ...string) (string, error) {
	found, complaint, exit, err := h.run(ctx, program, args...)
	if err != nil {
		return "", fmt.Errorf("machost: run %s: %w", path.Base(program), err)
	}
	if exit != 0 && (exit != 1 || complaint != "") {
		// The complaint can name the Flipper or the user, so it stays here.
		return "", fmt.Errorf("machost: %s failed with exit code %d", path.Base(program), exit)
	}
	return found, nil
}

func parsePID(text string) (int, error) {
	pid, err := strconv.ParseUint(text, 10, 31)
	if err != nil {
		return 0, errors.New("machost: the Mac named a process without a proper ID")
	}
	return int(pid), nil
}

// programName turns the path of a program into the name people know it by. An
// app can contain further apps as helpers, so the outermost one counts. The
// path itself can contain the login name and must not be shown.
func programName(program string) string {
	name := path.Base(program)
	for part := range strings.SplitSeq(program, "/") {
		if app, ok := strings.CutSuffix(part, ".app"); ok && app != "" {
			name = app
			break
		}
	}
	if name == "." || name == "/" { // what Base makes of nothing
		return "Another program"
	}
	if letters := []rune(name); len(letters) > 100 {
		return string(letters[:100])
	}
	return name
}

func (h *host) QFlipperRunning(ctx context.Context) (bool, error) {
	found, err := h.ask(ctx, "/usr/bin/pgrep", "-x", "-i", "qFlipper(-cli)?")
	return found != "", err
}
