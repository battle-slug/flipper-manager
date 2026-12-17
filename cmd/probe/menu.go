package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/flipperpb"
)

// isMenu recognizes the main menu by the box around the selected entry. Its upper
// edge is in row 21 and the lower one, with a shadow, in rows 41 and 42.
func isMenu(picture []byte) bool {
	for column := 24; column < 120; column++ {
		// Each byte is 8 pixels high, and its lowest bit is the top one.
		if picture[2*128+column]&0x20 == 0 || picture[5*128+column]&0x06 != 0x06 {
			return false
		}
	}
	return true
}

// labels returns the part of a picture that shows the names of the entries. To
// the left of it are icons that move by themselves, and to the right a scroll bar.
func labels(picture []byte) (labels []byte) {
	for row := range 8 {
		labels = append(labels, picture[row*128+24:row*128+120]...)
	}
	return labels
}

// measureMenu measures how fast the main menu follows the buttons.
func (f *flipper) measureMenu(ctx context.Context, out io.Writer) error {
	open, err := f.session.AppOpen(ctx)
	if err != nil {
		return err
	}
	if open {
		return errors.New("probe: an app is open, close it to measure the buttons")
	}
	locked, err := f.session.Locked(ctx)
	if err != nil {
		return err
	}
	if locked {
		return errors.New("probe: the Flipper is locked, unlock it to measure the buttons")
	}

	keys := device.NewKeys()
	keys.Start(f.session)
	defer keys.Pause()
	click := func(key flipperpb.InputKey) {
		keys.Down(0, key)
		keys.Up(0, key)
	}
	// The main menu may be open already, and OK would start an app there. Back
	// does nothing on the home screen, and leads to it from every menu.
	for range 3 {
		click(flipperpb.InputKey_BACK)
		// Until the Flipper has closed a menu, the next click still goes there.
		if err := f.rest(ctx, 200*time.Millisecond); err != nil {
			return err
		}
	}
	click(flipperpb.InputKey_OK)
	defer click(flipperpb.InputKey_BACK)
	picture, err := f.see(ctx, isMenu, "the main menu did not open")
	if err != nil {
		return err
	}

	var times []time.Duration
	for i := range 60 {
		key := flipperpb.InputKey_DOWN
		if i%2 == 1 {
			key = flipperpb.InputKey_UP
		}
		began := time.Now()
		click(key)
		before := labels(picture)
		picture, err = f.see(ctx, func(now []byte) bool { return isMenu(now) && !bytes.Equal(labels(now), before) }, "the main menu did not follow a button")
		if err != nil {
			return err
		}
		times = append(times, time.Since(began))
	}
	slices.Sort(times)
	fmt.Fprintln(out, "Pressed 60 buttons in the main menu. Time until the picture followed:")
	fmt.Fprintf(out, "  median: %v\n  95th percentile: %v\n  slowest: %v\n", times[29], times[56], times[59])
	return nil
}
