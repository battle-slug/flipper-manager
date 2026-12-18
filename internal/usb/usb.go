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
	// LentCard finds the SD card that a Flipper lends to the Mac. It returns nil
	// if the Mac shows none, and an error if the Mac's answer can't be understood
	// or shows more than one.
	LentCard(ctx context.Context) (*Card, error)
	// OpenCard shows the files of a card from LentCard in Finder.
	OpenCard(ctx context.Context, card Card) error
	// EjectCard ejects a card from LentCard, as Finder does. It fails if a
	// program on the Mac uses a file on the card. It touches no other disk.
	EjectCard(ctx context.Context, card Card) error
}

// Card is the Flipper's SD card as the Mac shows it while the SD Card Reader
// lends it.
type Card struct {
	Disk       string // the whole disk, such as disk4
	Volume     string // the name that Finder shows. Empty while the Mac hasn't mounted it
	MountPoint string // where Finder shows its files. Empty while Open in Finder can't
}
