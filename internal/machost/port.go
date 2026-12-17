package machost

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"syscall"
	"time"

	"go.bug.st/serial"

	"flippermanager/internal/usb"
)

func (h *host) Open(p usb.Port) (usb.Conn, error) {
	port, err := h.openPort(p.Path, &serial.Mode{BaudRate: 230400})
	if err != nil {
		return nil, openError(p.Path, err)
	}
	if err := port.SetReadTimeout(100 * time.Millisecond); err != nil {
		return nil, errors.Join(fmt.Errorf("machost: limit the time of a read: %w", err), port.Close())
	}
	return &conn{port: port, done: make(chan struct{})}, nil
}

func openError(path string, err error) error {
	if busy, ok := errors.AsType[*serial.PortError](err); ok && busy.Code() == serial.PortBusy {
		return usb.ErrBusy
	}
	// The library hides the cause of most errors, so look at the path as well.
	if _, missing := os.Stat(path); errors.Is(err, syscall.ENXIO) || errors.Is(missing, fs.ErrNotExist) {
		return usb.ErrGone
	}
	return fmt.Errorf("machost: open port: %w", err)
}

// conn is an open port. It stays away from the port once it is closed, because
// the library would go on using the number of the closed handle, which may
// belong to another file by then.
type conn struct {
	port   serial.Port
	mu     sync.Mutex
	closed bool
	calls  sync.WaitGroup // calls that are using the handle

	done     chan struct{} // closed when the port is
	closeErr error         // set before that
}

// Read asks the port again and again for a short time, and sees in between
// whether it was closed. The library could only interrupt a longer Read by
// closing the handle that the Read is using.
func (c *conn) Read(p []byte) (int, error) {
	for c.begin() {
		n, err := c.port.Read(p)
		c.calls.Done()
		if n > 0 || err != nil {
			return n, portError("read", err)
		}
	}
	return 0, usb.ErrGone
}

func (c *conn) Write(p []byte) (int, error) {
	if !c.begin() {
		return 0, usb.ErrGone
	}
	n, err := c.port.Write(p)
	c.calls.Done()
	if c.isClosed() { // Close has discarded at least a part of p
		return 0, usb.ErrGone
	}
	return n, portError("write", err)
}

func (c *conn) SetDTR(ready bool) error {
	if !c.begin() {
		return usb.ErrGone
	}
	defer c.calls.Done()
	return portError("set DTR", c.port.SetDTR(ready))
}

func (c *conn) Close() error {
	c.mu.Lock()
	first := !c.closed
	c.closed = true
	c.mu.Unlock()
	if first {
		go c.shutDown()
	}
	select {
	case <-c.done:
		return c.closeErr
	case <-time.After(2 * time.Second): // the kernel can wait for a Flipper that hangs
		return errors.New("machost: the port is still closing")
	}
}

// shutDown closes the port once no call is using it any more.
func (c *conn) shutDown() {
	defer close(c.done)
	idle := make(chan struct{})
	go func() {
		c.calls.Wait()
		close(idle)
	}()
	// A Write waits until the Flipper has taken enough data, and closing waits
	// for data that was not sent. Discarding the output ends both. A long Write
	// fills the buffer again, so once is not enough. If discarding fails, the
	// port is gone, and then nothing waits for it.
	for ended := false; !ended; {
		select {
		case <-idle:
			ended = true
		case <-time.After(time.Millisecond):
		}
		c.port.ResetOutputBuffer()
	}
	if err := c.port.Close(); err != nil {
		c.closeErr = fmt.Errorf("machost: close port: %w", err)
	}
}

// begin says whether a call may use the port. If so, calls.Done must follow.
func (c *conn) begin() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.calls.Add(1)
	}
	return !c.closed
}

func (c *conn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// portError finds out whether an error means that the port was unplugged.
func portError(action string, err error) error {
	closed, ok := errors.AsType[*serial.PortError](err)
	switch {
	case err == nil:
		return nil
	case ok && closed.Code() == serial.PortClosed, errors.Is(err, syscall.ENXIO), errors.Is(err, syscall.EIO):
		return usb.ErrGone
	}
	return fmt.Errorf("machost: %s: %w", action, err)
}
