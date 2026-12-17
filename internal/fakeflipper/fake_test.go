package fakeflipper

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"
)

// mac is the program's side of the port in a test. Like the real program it
// reads all the time.
type mac struct {
	t    *testing.T
	conn usb.Conn

	mu     sync.Mutex
	got    []byte        // what arrived and was not looked at yet
	err    error         // why reading ended
	paused chan struct{} // closed when reading goes on, nil while it does
}

func connect(t *testing.T, f *Flipper) *mac {
	t.Helper()
	conn, err := f.Host().Open(port)
	if err != nil {
		t.Fatal(err)
	}
	m := &mac{t: t, conn: conn}
	t.Cleanup(func() {
		conn.Close()
		m.resume()
	})
	go m.read()
	return m
}

func (m *mac) read() {
	p := make([]byte, 4096)
	for {
		n, err := m.conn.Read(p)
		if n == 0 && err == nil {
			err = errors.New("Read returned neither data nor an error")
		}
		m.mu.Lock()
		m.got, m.err = append(m.got, p[:n]...), err
		paused := m.paused
		m.mu.Unlock()
		if err != nil {
			return
		}
		if paused != nil {
			<-paused
		}
	}
}

// pause stops reading after the next 64 bytes, like a program that hangs.
func (m *mac) pause() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.paused = make(chan struct{})
}

func (m *mac) resume() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paused != nil {
		close(m.paused)
		m.paused = nil
	}
}

// arrived returns what came in so far, once the Flipper has nothing left to do
// right now.
func (m *mac) arrived() ([]byte, error) {
	synctest.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.got, m.err
}

// take removes the first n bytes of what arrived.
func (m *mac) take(n int) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	taken := m.got[:n:n]
	m.got = m.got[n:]
	return taken
}

// wait gives the Flipper 5 seconds until length finds that enough has arrived,
// and takes that many bytes.
func (m *mac) wait(what string, length func(got []byte) int) []byte {
	m.t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		got, err := m.arrived()
		if n := length(got); n > 0 {
			return m.take(n)
		}
		if err != nil || time.Now().After(end) {
			m.t.Fatalf("no %s; got %q, read error: %v", what, got, err)
		}
	}
}

// text returns everything up to the next prompt.
func (m *mac) text() string {
	m.t.Helper()
	return string(m.wait("prompt", func(got []byte) int {
		if bytes.HasSuffix(got, []byte(">: ")) {
			return len(got)
		}
		return 0
	}))
}

// toggleDTR ends what runs on the port and starts a fresh console.
func (m *mac) toggleDTR() {
	m.t.Helper()
	for _, ready := range []bool{false, true} {
		if err := m.conn.SetDTR(ready); err != nil {
			m.t.Fatal(err)
		}
	}
}

// recorded returns what the real Flipper sent.
func recorded(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/flipper-1.5.1/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// write sends all of b. The port may take it in pieces.
func (m *mac) write(b string) {
	m.t.Helper()
	for len(b) > 0 {
		n, err := m.conn.Write([]byte(b))
		if err != nil || n == 0 {
			m.t.Fatalf("Write() = %d, %v with %q left", n, err, b)
		}
		b = b[n:]
	}
}

// command types a console command and returns everything up to the next prompt.
func (m *mac) command(line string) string {
	m.t.Helper()
	m.write(line + "\r")
	return m.text()
}

// quiet checks that nothing arrives for a while.
func (m *mac) quiet(d time.Duration) {
	m.t.Helper()
	time.Sleep(d)
	if got, _ := m.arrived(); len(got) > 0 {
		m.t.Errorf("got %q, want nothing", got)
	}
}

// openSession starts a binary session on a fresh console.
func openSession(t *testing.T, f *Flipper) *mac {
	t.Helper()
	m := connect(t, f)
	m.text()
	m.startSession("start_rpc_session")
	return m
}

func (m *mac) startSession(command string) {
	m.t.Helper()
	m.write(command + "\r")
	echo := command + "\r\n"
	got := m.wait("echo", func(got []byte) int {
		if len(got) < len(echo) {
			return 0
		}
		return len(echo)
	})
	if string(got) != echo {
		m.t.Fatalf("got %q, want %q", got, echo)
	}
}

// request sends messages in one go.
func (m *mac) request(messages ...*flipperpb.Main) {
	m.t.Helper()
	m.write(wire(m.t, messages...))
}

// wire returns messages as they go over USB.
func wire(t testing.TB, messages ...*flipperpb.Main) string {
	t.Helper()
	var b bytes.Buffer
	for _, message := range messages {
		if _, err := protodelim.MarshalTo(&b, message); err != nil {
			t.Fatal(err)
		}
	}
	return b.String()
}

// message returns the next message from the Flipper.
func (m *mac) message() *flipperpb.Main {
	m.t.Helper()
	b := m.wait("message", func(got []byte) int {
		size, n := binary.Uvarint(got)
		if n <= 0 || len(got) < n+int(size) {
			return 0
		}
		return n + int(size)
	})
	message := &flipperpb.Main{}
	if err := protodelim.UnmarshalFrom(bytes.NewReader(b), message); err != nil {
		m.t.Fatalf("%v in %q", err, b)
	}
	return message
}

// expect checks that exactly these messages come next.
func (m *mac) expect(want ...*flipperpb.Main) {
	m.t.Helper()
	for _, want := range want {
		if got := m.message(); !proto.Equal(got, want) {
			m.t.Errorf("got  %v\nwant %v", got, want)
		}
	}
}
