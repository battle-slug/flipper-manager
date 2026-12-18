package fakeflipper

import (
	"time"

	"flippermanager/internal/flipperpb"
)

// input handles a key event the way gui.c does it.
func (l *line) input(key flipperpb.InputKey, kind flipperpb.InputType) {
	l.f.keyEvents = append(l.f.keyEvents, KeyEvent{key, kind, time.Now()})
	s := l.session
	switch kind {
	case flipperpb.InputType_PRESS:
		s.held[key] = false
		if s.held == [6]bool{} { // the first key decides where all of them go
			s.pressedIn = l.f.front()
		}
		s.held[key] = true
	case flipperpb.InputType_RELEASE:
		s.held[key] = false
	default:
		if !s.held[key] {
			return
		}
	}
	if s.pressedIn == l.f.front() {
		l.f.react(key, kind)
	}
}

// react lets what is in front do what the key means there.
func (f *Flipper) react(key flipperpb.InputKey, kind flipperpb.InputType) {
	click := kind == flipperpb.InputType_SHORT
	move := click || kind == flipperpb.InputType_REPEAT
	leave := click && key == flipperpb.InputKey_BACK
	switch f.front() {
	case lockScreen:
		f.unlock(key, click)
	case homeScreen:
		// On the real one the arrows do something too. Left and Right start apps that
		// the user has chosen. If one cannot start, questions about apps wait until
		// someone presses a button on the Flipper itself.
		if click && key == flipperpb.InputKey_OK {
			f.menuOpen, f.menuMoved, f.iconMoved = true, false, false
		}
	case menuScreen:
		switch {
		case kind == flipperpb.InputType_PRESS:
			// The real icon moves all the time. This one moves with the keys, so
			// that nothing happens while a test only waits.
			f.iconMoved = !f.iconMoved
		case leave:
			f.menuOpen = false
		case move && (key == flipperpb.InputKey_UP || key == flipperpb.InputKey_DOWN):
			f.menuMoved = !f.menuMoved
		case click && key == flipperpb.InputKey_OK && f.menuMoved:
			f.load("/ext/apps/RFID/lfrfid.fap", "")
		case click && key == flipperpb.InputKey_OK:
			f.load("/ext/apps/Sub-GHz/subghz.fap", "") // the real one also shows why it cannot
		}
	default:
		switch {
		case leave:
			f.app = nil
		case click && key == flipperpb.InputKey_OK && f.app.Lends:
			f.lend(f.app)
		case move:
			f.app.move(key)
		}
	}
}

// unlock counts the clicks on Back that unlock the buttons. Any other key and
// any pause of more than 600 ms between two events start the count again.
func (f *Flipper) unlock(key flipperpb.InputKey, click bool) {
	if key != flipperpb.InputKey_BACK || time.Since(f.lastKey) > 600*time.Millisecond {
		f.backs = 0
	}
	f.lastKey = time.Now()
	if key == flipperpb.InputKey_BACK && click {
		f.backs++
		f.locked = f.backs < 3
	}
}
