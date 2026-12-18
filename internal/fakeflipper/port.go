package fakeflipper

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

const (
	// consoleDelay is how long the Flipper takes to start a console. If DTR drops
	// within the first noticeDelay of that, the console ends at once. Later it
	// sends its greeting to nobody, and that takes greetingDelay.
	consoleDelay  = 200 * time.Millisecond
	noticeDelay   = 130 * time.Millisecond
	greetingDelay = 3800 * time.Millisecond
	// packet is how many bytes USB moves at once.
	packet = 64
	// bufferSize is how many bytes wait in the port, in each direction.
	bufferSize = 1024
	// maxChanges is how many changes of DTR the Flipper can take while it is busy:
	// one that it deals with and 8 that wait.
	maxChanges = 9
)

// Host returns the Mac's view of the USB ports.
func (f *Flipper) Host() usb.Host { return host{f} }

type host struct{ f *Flipper }

func (h host) Find(ctx context.Context) ([]usb.Port, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	if h.f.gone() {
		return nil, nil
	}
	return []usb.Port{port}, nil
}

func (h host) Holders(ctx context.Context, p usb.Port) ([]usb.Holder, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	if h.f.gone() || p.Path != port.Path {
		return nil, errors.New("fakeflipper: lsof failed, because the port is not there")
	}
	return slices.Clone(h.f.holders), nil
}

func (h host) QFlipperRunning(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	return h.f.qFlipper, nil
}

func (h host) Open(p usb.Port) (usb.Conn, error) {
	h.f.call()
	c := &conn{f: h.f}
	var err error
	h.f.update(func() {
		switch {
		case h.f.gone() || p.Path != port.Path:
			err = usb.ErrGone
		case h.f.conn != nil && h.f.conn.err == nil || len(h.f.holders) > 0:
			err = usb.ErrBusy
		default:
			h.f.opens++
			h.f.conn = c
			h.f.answerPort()
		}
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// conn is the Mac's end of the port.
type conn struct {
	f         *Flipper
	toMac     []byte // sent by the Flipper, not read yet
	toFlipper []byte // written by the Mac, not looked at yet
	err       error  // usb.ErrGone once the port is closed or unplugged
}

func (c *conn) Read(p []byte) (n int, err error) {
	c.f.call()
	c.f.wait(func() bool {
		if err = c.err; err != nil {
			return true
		}
		n = copy(p[:min(len(p), packet)], c.toMac)
		c.toMac = c.toMac[n:]
		return n > 0
	})
	return n, err
}

func (c *conn) Write(p []byte) (n int, err error) {
	c.f.call()
	c.f.wait(func() bool {
		if err = c.err; err != nil || c.f.deaf {
			return err != nil
		}
		n = min(len(p), packet, bufferSize-len(c.toFlipper))
		c.toFlipper = append(c.toFlipper, p[:n]...)
		return n > 0
	})
	return n, err
}

func (c *conn) Close() error {
	c.f.update(func() {
		c.err = usb.ErrGone
		if c.f.conn == c {
			c.f.hangUp()
			c.f.conn = nil
		}
	})
	return nil
}

func (c *conn) SetDTR(ready bool) (err error) {
	c.f.call()
	c.f.update(func() {
		err = c.err
		switch {
		case err != nil:
		case !ready:
			c.f.hangUp()
		case c.f.line == nil:
			c.f.answerPort()
		}
	})
	return err
}

// line is what runs on the port: a console, and in it a session if the Mac wants
// one. It begins when DTR rises. When DTR drops, it still does what has arrived,
// and the next line waits for that.
type line struct {
	f    *Flipper
	c    *conn  // nil after DTR has dropped
	rest []byte // the input that was left then

	ready   time.Time // when the console is up, zero before its turn has come
	greeted bool
	out     []byte   // on its way to the Mac
	later   []byte   // goes out after out, but not while an app loads
	typed   []byte   // the beginning of a command
	session *session // nil while the console runs
}

// answerPort starts a console on the open port. While the PIN lock is on, the
// Flipper does not notice what happens there.
func (f *Flipper) answerPort() {
	if f.pinLocked {
		return
	}
	f.countChange()
	f.line = &line{f: f, c: f.conn}
}

// countChange counts a change of DTR. One too many makes the real Flipper restart.
// This one only disappears.
func (f *Flipper) countChange() {
	f.changes++
	if f.changes > maxChanges {
		f.crashed, f.unplugged = true, true
	}
}

// hangUp cuts the line off from the Mac. The open app stays.
func (f *Flipper) hangUp() {
	l := f.line
	if l == nil {
		return
	}
	f.countChange()
	f.line = nil
	l.rest, l.c.toFlipper = l.c.toFlipper, nil
	l.c = nil
	if !l.greeted {
		if l.ready.IsZero() || time.Until(l.ready) > consoleDelay-noticeDelay {
			return // without reading its input
		}
		l.greetIn(greetingDelay)
	}
	f.old = l
}

// greetIn lets time pass until the console is up.
func (l *line) greetIn(d time.Duration) {
	l.ready = time.Now().Add(d)
	l.f.after(d, func() {})
}

// step does the next thing that the line has to do. It reports false if there is
// none, or if the line has to wait first.
func (l *line) step() bool {
	input, s := &l.rest, l.session
	if l.c != nil {
		input = &l.c.toFlipper
	}
	switch {
	case l.ready.IsZero():
		l.greetIn(consoleDelay)
	case time.Now().Before(l.ready):
		return false
	case !l.greeted:
		l.greeted, l.out = true, []byte(l.f.withFirmware(banner))
	case len(l.out) > 0:
		return l.send()
	case len(l.later) > 0 && l.f.loading:
		return false
	case len(l.later) > 0:
		l.out, l.later = l.later, nil
	case s != nil && s.request != nil && !(l.f.loading && s.needsLoader()):
		l.reply()
	case s != nil && s.streaming && !bytes.Equal(s.shown, l.f.picture()):
		s.shown = l.f.picture()
		l.out = encode(&flipperpb.Main{Content: &flipperpb.Main_GuiScreenFrame{
			GuiScreenFrame: &flipperpb.ScreenFrame{Data: s.shown},
		}})
	case s != nil && s.request != nil:
		return false
	case len(*input) == 0 && l.c == nil:
		l.f.old = nil // it has done everything
	case len(*input) == 0:
		return false
	case s == nil && l.f.loading && (*input)[0] == '\r' && bytes.HasPrefix(bytes.TrimSpace(l.typed), []byte("loader")):
		return false // the thread that loads apps also answers this command
	case s != nil && s.over:
		*input = (*input)[min(packet, len(*input)):]
		l.session, l.out = nil, []byte(prompt)
	default:
		b := (*input)[0]
		*input = (*input)[1:]
		if s != nil {
			s.receive(b)
		} else {
			l.typeIn(b)
		}
	}
	return true
}

// send moves output into the port as far as there is room. Nobody gets it after
// DTR has dropped.
func (l *line) send() bool {
	n := len(l.out)
	if l.c != nil {
		n = min(n, bufferSize-len(l.c.toMac))
		l.c.toMac = append(l.c.toMac, l.out[:n]...)
	}
	l.out = l.out[n:]
	return n > 0
}
