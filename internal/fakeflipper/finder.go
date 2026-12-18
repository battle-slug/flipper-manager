package fakeflipper

import (
	"context"
	"errors"
	"slices"
	"time"

	"flippermanager/internal/usb"
)

// This is the Mac's side of the SD card that the SD Card Reader lends: Finder and
// diskutil.

// macMounts is how long the Mac takes to show a card that the SD Card Reader
// offers it.
const macMounts = time.Second

// shownCard returns the lent card as the Mac shows it, nil while it doesn't.
func (f *Flipper) shownCard() *usb.Card {
	if f.app == nil || !f.app.lending || f.unplugged || f.cardHidden || time.Since(f.offered) < macMounts {
		return nil
	}
	if f.cardUnreadable {
		return &usb.Card{Disk: "disk4"}
	}
	return &usb.Card{Disk: "disk4", Volume: f.cardName, MountPoint: "/Volumes/" + f.cardName}
}

func (h host) LentCard(ctx context.Context) (*usb.Card, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	return h.f.shownCard(), nil
}

func (h host) OpenCard(ctx context.Context, card usb.Card) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := errors.New("fakeflipper: open failed, because the card isn't there")
	h.f.update(func() {
		if shown := h.f.shownCard(); shown != nil && *shown == card {
			h.f.opened = append(h.f.opened, card.MountPoint)
			err = nil
		}
	})
	return err
}

func (h host) EjectCard(ctx context.Context, card usb.Card) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	h.f.update(func() {
		switch shown := h.f.shownCard(); {
		case shown == nil || shown.Disk != card.Disk:
			err = errors.New("fakeflipper: diskutil eject failed, because the disk isn't there")
		case h.f.cardInUse:
			err = errors.New("fakeflipper: diskutil eject failed, because a program uses a file on the card")
		default:
			h.f.eject()
		}
	})
	return err
}

// HideCard keeps the lent card from the Mac, as while macOS asks whether to allow
// the accessory.
func (f *Flipper) HideCard(hidden bool) { f.update(func() { f.cardHidden = hidden }) }

// SetCardUnreadable makes the Mac unable to read the lent card, so that it
// doesn't mount it.
func (f *Flipper) SetCardUnreadable(unreadable bool) {
	f.update(func() { f.cardUnreadable = unreadable })
}

// NameCard sets the name that Finder shows for the lent card.
func (f *Flipper) NameCard(name string) { f.update(func() { f.cardName = name }) }

// UseCard makes a program on the Mac use a file on the lent card, so that the Mac
// doesn't eject it.
func (f *Flipper) UseCard(inUse bool) { f.update(func() { f.cardInUse = inUse }) }

// Opened returns the folders that Finder was asked to show.
func (f *Flipper) Opened() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.opened)
}
