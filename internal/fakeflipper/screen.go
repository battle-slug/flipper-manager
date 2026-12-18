package fakeflipper

import (
	"bytes"
	_ "embed"
	"time"

	"flippermanager/internal/flipperpb"
)

var (
	//go:embed frames/desktop.bin
	homePicture []byte
	//go:embed frames/menu.bin
	menuPicture []byte
	// menuIconPicture differs from menuPicture only in the icon, which moves.
	//go:embed frames/menu_icon.bin
	menuIconPicture []byte
)

// oneLineUp moves the labels of the menu up by one line, and the top one to the
// bottom. There is no recording of the menu with another entry.
func oneLineUp(menu []byte) []byte {
	moved := bytes.Clone(menu)
	for _, line := range [][2]int{{0, 3}, {3, 6}, {6, 0}} { // to and from, in rows of 8 pixels
		for row := range 2 {
			to, from := (line[0]+row)*128, (line[1]+row)*128
			copy(moved[to+22:to+120], menu[from+22:])
		}
	}
	return moved
}

// screen is what can be in front when it is not an app.
type screen int

const (
	homeScreen screen = iota
	menuScreen
	lockScreen
)

// front returns what is in front and gets the keys: a screen or the open app.
func (f *Flipper) front() any {
	switch {
	case f.locked:
		return lockScreen
	case f.app != nil && f.app.ready:
		return f.app
	case f.menuOpen:
		return menuScreen
	}
	return homeScreen
}

// picture returns what the display shows: 128x64 pixels, one bit each.
func (f *Flipper) picture() []byte {
	switch f.front() {
	case homeScreen, lockScreen:
		return homePicture
	case menuScreen:
		picture := menuPicture
		if f.iconMoved {
			picture = menuIconPicture
		}
		if f.menuMoved {
			picture = oneLineUp(picture)
		}
		return picture
	}
	return f.app.picture()
}

// openApp is an app that runs. It shows a block that the arrow keys move.
type openApp struct {
	App
	args    string // what it was started with
	ready   bool   // it has its screen, and the USB port if it takes that
	lending bool   // it has the SD card and the USB port
	x, y    int    // where the block is, in steps of 8 pixels
}

func newOpenApp(app App) *openApp { return &openApp{App: app, x: 7, y: 3} }

// setUp gives an app its screen, and the USB port if it takes that.
func (f *Flipper) setUp(app *openApp) {
	app.ready = true
	app.TakesUSB = app.TakesUSB || app.TakesFreeUSB && !f.inSession()
	if app.Lends && app.args == "lend" {
		f.lend(app)
	}
}

// lend lets the SD Card Reader take the card and the USB port, unless it refuses.
// Then it says why on its screen.
func (f *Flipper) lend(app *openApp) {
	if !f.refuseLend {
		f.unmounted, app.lending, f.offered = true, true, time.Now()
	}
}

func (a *openApp) picture() []byte {
	picture := make([]byte, 1024) // each byte is 8 pixels high, the lowest bit is the top one
	for x := range 128 {
		picture[x] = 0x01
		picture[7*128+x] = 0x80
	}
	for i := range 8 {
		picture[i*128] = 0xff
		picture[i*128+127] = 0xff
		picture[a.y*128+a.x*8+i] = 0xff
	}
	return picture
}

func (a *openApp) move(key flipperpb.InputKey) {
	switch key {
	case flipperpb.InputKey_UP:
		a.y = max(a.y-1, 1)
	case flipperpb.InputKey_DOWN:
		a.y = min(a.y+1, 6)
	case flipperpb.InputKey_LEFT:
		a.x = max(a.x-1, 1)
	case flipperpb.InputKey_RIGHT:
		a.x = min(a.x+1, 14)
	}
}
