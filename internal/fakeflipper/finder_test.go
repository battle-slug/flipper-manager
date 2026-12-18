package fakeflipper

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

// lendCard starts the SD Card Reader with "lend" and waits until it has the card.
func lendCard(t *testing.T, f *Flipper) {
	t.Helper()
	f.SetReader(true)
	m := openSession(t, f)
	m.request(startReader(3, "lend"))
	m.expect(answered(3, flipperpb.CommandStatus_OK))
	time.Sleep(setupDelay)
	synctest.Wait()
}

// shown returns the lent card as the Mac shows it.
func shown(t *testing.T, f *Flipper) *usb.Card {
	t.Helper()
	card, err := f.Host().LentCard(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return card
}

// finderCard is how the Mac shows the made-up Flipper's lent card.
var finderCard = usb.Card{Disk: "disk4", Volume: "Flipper_SD", MountPoint: "/Volumes/Flipper_SD"}

// The Mac shows the card a moment after the reader has taken it, until the eject.
func TestMacShowsTheLentCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		if card := shown(t, f); card != nil {
			t.Errorf("before the lend the Mac shows %+v", card)
		}
		lendCard(t, f)
		if card := shown(t, f); card != nil {
			t.Errorf("the Mac shows %+v at once, want it after the Mac has mounted it", card)
		}
		time.Sleep(macMounts)
		synctest.Wait()
		if card := shown(t, f); card == nil || *card != finderCard {
			t.Errorf("the Mac shows %+v, want %+v", card, finderCard)
		}
		f.Eject()
		if card := shown(t, f); card != nil {
			t.Errorf("after the eject the Mac shows %+v", card)
		}
	})
}

// The card leaves the Mac with the cable. When the cable is back, the reader
// offers it to the Mac again.
func TestCardLeavesTheMacWithTheCable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		lendCard(t, f)
		time.Sleep(macMounts)
		f.Unplug()
		if card := shown(t, f); card != nil {
			t.Errorf("unplugged, the Mac shows %+v", card)
		}
		time.Sleep(time.Minute)
		f.Plug()
		if card := shown(t, f); card != nil {
			t.Errorf("the Mac shows %+v at once after the cable is back, want it after it has mounted it", card)
		}
		time.Sleep(macMounts)
		if card := shown(t, f); card == nil || *card != finderCard {
			t.Errorf("the Mac shows %+v, want %+v", card, finderCard)
		}
	})
}

// While macOS asks whether to allow the accessory, it shows no card.
func TestMacCanKeepTheCardHidden(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.HideCard(true)
		lendCard(t, f)
		time.Sleep(time.Minute)
		if card := shown(t, f); card != nil {
			t.Errorf("the Mac shows %+v, want nothing while it is hidden", card)
		}
		f.HideCard(false)
		if card := shown(t, f); card == nil || *card != finderCard {
			t.Errorf("the Mac shows %+v, want %+v", card, finderCard)
		}
	})
}

// A card that the Mac can't read is a disk without a volume.
func TestMacCantReadTheCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetCardUnreadable(true)
		lendCard(t, f)
		time.Sleep(macMounts)
		if card := shown(t, f); card == nil || *card != (usb.Card{Disk: "disk4"}) {
			t.Errorf("the Mac shows %+v, want only the disk", card)
		}
	})
}

func TestCardHasTheNameItIsGiven(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.NameCard("Zebra 7")
		lendCard(t, f)
		time.Sleep(macMounts)
		want := usb.Card{Disk: "disk4", Volume: "Zebra 7", MountPoint: "/Volumes/Zebra 7"}
		if card := shown(t, f); card == nil || *card != want {
			t.Errorf("the Mac shows %+v, want %+v", card, want)
		}
	})
}

func TestFinderShowsTheLentCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		mac := f.Host()
		if err := mac.OpenCard(t.Context(), finderCard); err == nil {
			t.Error("Finder showed a card that isn't there")
		}
		lendCard(t, f)
		time.Sleep(macMounts)
		other := finderCard
		other.MountPoint = "/Volumes/Other"
		if err := mac.OpenCard(t.Context(), other); err == nil {
			t.Error("Finder showed another folder")
		}
		if err := mac.OpenCard(t.Context(), finderCard); err != nil {
			t.Errorf("OpenCard = %v, want no error", err)
		}
		if got, want := f.Opened(), []string{"/Volumes/Flipper_SD"}; !slices.Equal(got, want) {
			t.Errorf("Finder was asked to show %q, want %q", got, want)
		}
		cancelled, cancel := context.WithCancel(t.Context())
		cancel()
		if err := mac.OpenCard(cancelled, finderCard); err != context.Canceled {
			t.Errorf("OpenCard after cancel = %v, want context.Canceled", err)
		}
	})
}

// The Mac ejects the card unless a program uses a file on it. The reader gives
// the port back then, as after an eject in Finder.
func TestMacEjectsTheLentCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		mac := f.Host()
		lendCard(t, f)
		time.Sleep(macMounts)
		f.UseCard(true)
		if err := mac.EjectCard(t.Context(), finderCard); err == nil || seen(t, f) {
			t.Errorf("EjectCard = %v while a file is in use, want an error and the card still lent", err)
		}
		f.UseCard(false)
		other := finderCard
		other.Disk = "disk5"
		if err := mac.EjectCard(t.Context(), other); err == nil || seen(t, f) {
			t.Errorf("EjectCard of another disk = %v, want an error and the card still lent", err)
		}
		cancelled, cancel := context.WithCancel(t.Context())
		cancel()
		if err := mac.EjectCard(cancelled, finderCard); err != context.Canceled || seen(t, f) {
			t.Errorf("EjectCard after cancel = %v, want context.Canceled and the card still lent", err)
		}
		if err := mac.EjectCard(t.Context(), finderCard); err != nil || !seen(t, f) {
			t.Errorf("EjectCard = %v, want no error and the port back", err)
		}
		if card := shown(t, f); card != nil {
			t.Errorf("after the eject the Mac shows %+v", card)
		}
		if err := mac.EjectCard(t.Context(), finderCard); err == nil {
			t.Error("the Mac ejected the card twice")
		}
	})
}

func TestMacAnswersNothingWhenCancelled(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if card, err := New().Host().LentCard(cancelled); card != nil || err != context.Canceled {
		t.Errorf("LentCard after cancel = %+v, %v, want context.Canceled", card, err)
	}
}
