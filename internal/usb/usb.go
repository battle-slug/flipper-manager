// Package usb finds a Flipper Zero on USB and reads and writes its serial port.
//
// The Flipper has one serial port. It starts as a text console and can switch
// to a binary control session. Dropping and raising DTR always brings back a
// fresh console, whatever was running on the port before.
package usb

import (
	"context"
	"errors"
)

// Errors reported by Host.Open and Stream.
var (
	// ErrBusy means another program has the port open.
	ErrBusy = errors.New("usb: port is in use by another program")
	// ErrGone means the port was unplugged or closed.
	ErrGone = errors.New("usb: port is gone")
	// ErrStalled means the Flipper stopped accepting data.
	ErrStalled = errors.New("usb: Flipper stopped accepting data")
)

// Conn is an open serial port.
//
// Read blocks until data arrives, the port is closed, or the Flipper is
// unplugged. Write may accept only part of p. Close unblocks both. Once the port
// is closed or unplugged, Read, Write and SetDTR return ErrGone.
type Conn interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Close() error
	// SetDTR sets the "terminal ready" signal. The Flipper ends whatever is
	// running on the port when it drops, and starts a console when it rises.
	SetDTR(ready bool) error
}

// Port is a connected Flipper.
type Port struct {
	Path string // such as /dev/cu.usbmodemflip_Testname1
	Name string // the Flipper's own name
}

// Holder is a program that has the port open.
type Holder struct {
	PID  int
	Name string
}

// Host is the part of the Mac the rest of the program depends on. The real one
// is in internal/machost. Tests use internal/fakeflipper.
type Host interface {
	// Find lists connected Flippers. It does not open any port.
	Find(ctx context.Context) ([]Port, error)
	// Holders lists other programs that have the port open. It does not open
	// the port.
	Holders(ctx context.Context, p Port) ([]Holder, error)
	// QFlipperRunning reports whether qFlipper is open. The port must stay
	// closed while it is, because qFlipper may be updating the firmware.
	QFlipperRunning(ctx context.Context) (bool, error)
	// Open opens the port exclusively. It returns ErrBusy if another program
	// has claimed it and ErrGone if it no longer exists.
	Open(p Port) (Conn, error)
}
