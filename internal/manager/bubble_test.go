package manager

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/web"

	"github.com/coder/websocket"
)

// diary keeps what happened, in order.
type diary struct {
	mu     sync.Mutex
	events []string
}

func (d *diary) note(event string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, event)
}

func (d *diary) check(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Equal(d.events, want) {
		t.Errorf("what happened:\n\t%s\nwant:\n\t%s", strings.Join(d.events, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// network connects clients with the server inside a synctest bubble, where real
// connections do not work.
type network struct {
	diary    *diary
	arriving chan net.Conn
	once     sync.Once
	closed   chan struct{}
}

func newNetwork(diary *diary) *network {
	return &network{diary: diary, arriving: make(chan net.Conn), closed: make(chan struct{})}
}

func (n *network) Accept() (net.Conn, error) {
	select {
	case conn := <-n.arriving:
		return conn, nil
	case <-n.closed:
		return nil, net.ErrClosed
	}
}

func (n *network) Close() error {
	n.once.Do(func() {
		n.diary.note("no new pages")
		close(n.closed)
	})
	return nil
}

func (n *network) Addr() net.Addr { return &net.TCPAddr{} }

func (n *network) dial(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	n.arriving <- server
	return client, nil
}

// quietTab is a tab in which nothing happens.
type quietTab struct {
	web.Tab
	diary *diary
}

func (q quietTab) Next(ctx context.Context) (device.Update, error) {
	<-ctx.Done()
	return device.Update{}, ctx.Err()
}

func (q quietTab) Close() { q.diary.note("tab closed") }

// bubble is a running web server with a scripted device service.
type bubble struct {
	*diary
	network *network
	stop    context.CancelFunc
	ended   chan int // the exit code
}

// Write makes what the program prints a part of the diary.
func (d *diary) Write(p []byte) (int, error) {
	d.note("printed " + strings.TrimSpace(string(p)))
	return len(p), nil
}

func startBubble(t *testing.T, runDevice func(context.Context, *diary)) *bubble {
	events := new(diary)
	ctx, stop := context.WithCancel(t.Context())
	b := &bubble{events, newNetwork(events), stop, make(chan int, 1)}
	site := web.New(func() web.Tab { return quietTab{diary: events} }, nil, madeUpPage, 50000)
	go func() {
		code := serve(ctx, b.network, site, func(ctx context.Context) { runDevice(ctx, events) }, func() { events.note("browser") }, events)
		events.note("the end")
		b.ended <- code
		close(b.ended)
	}()
	t.Cleanup(func() {
		stop()
		for range b.ended { // until serve has returned
		}
	})
	return b
}

func (b *bubble) connect(t *testing.T) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://127.0.0.1:50000/ws", &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: &http.Transport{DialContext: b.network.dial}},
		HTTPHeader: http.Header{"Origin": {"http://127.0.0.1:50000"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// The pages must hear about the end before the Flipper disappears, and the
// program must not end before the keys are released and the port is closed.
func TestStopsInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBubble(t, func(ctx context.Context, d *diary) {
			<-ctx.Done()
			d.note("device told")
			time.Sleep(5 * time.Second)
			d.note("port closed")
		})
		synctest.Wait()
		select {
		case code := <-b.ended:
			t.Fatalf("serve returned %d at once", code)
		default:
		}
		page := b.connect(t)
		b.stop()
		if _, message, err := page.Read(t.Context()); strings.TrimSpace(string(message)) != `{"type":"stopping"}` {
			t.Errorf("the page got %q, %v", message, err)
		}
		b.note("page told")
		page.Read(t.Context())
		if code := <-b.ended; code != 0 {
			t.Errorf("serve gave %d, want 0", code)
		}
		b.check(t, "browser", "no new pages", "page told", "tab closed", "device told", "port closed", "printed Stopped.", "the end")
	})
}

// A page that is just connecting must hear about the end like all others. Until
// it has read the answer to its request, its connection belongs to Go's server,
// which must not close it too early.
func TestTellsAPageThatIsJustConnecting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBubble(t, untilTold)
		page, err := b.network.dial(t.Context(), "", "")
		if err != nil {
			t.Fatal(err)
		}
		defer page.Close()
		io.WriteString(page, "GET /ws HTTP/1.1\r\nHost: 127.0.0.1:50000\r\nOrigin: http://127.0.0.1:50000\r\nConnection: Upgrade\r\n"+
			"Upgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: "+base64.StdEncoding.EncodeToString([]byte("the sample nonce"))+"\r\n\r\n")
		synctest.Wait() // the manager waits until the page reads the answer
		b.stop()
		synctest.Wait()
		if got, err := io.ReadAll(page); !strings.Contains(string(got), `{"type":"stopping"}`) {
			t.Errorf("the page got %q, %v, want to hear about the end", got, err)
		}
	})
}

// Whatever opening the page prints comes before the end.
func TestOpensThePageBeforeItStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := new(diary)
		site := web.New(func() web.Tab { return quietTab{diary: events} }, nil, madeUpPage, 50000)
		ctx, stop := context.WithCancel(t.Context())
		stop()
		browserFailed := make(chan struct{})
		go serve(ctx, newNetwork(events), site, func(ctx context.Context) { <-ctx.Done() }, func() {
			<-browserFailed
			events.note("printed the address")
		}, events)
		synctest.Wait()
		close(browserFailed)
		synctest.Wait()
		events.check(t, "printed the address", "no new pages", "printed Stopped.")
	})
}

// brokenListener fails after the first page has connected.
type brokenListener struct {
	*network
	broken chan error
}

func (b brokenListener) Accept() (net.Conn, error) {
	select {
	case conn := <-b.arriving:
		return conn, nil
	case err := <-b.broken:
		return nil, err
	}
}

func TestEndsWhenTheWebServerFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := new(diary)
		listener := brokenListener{newNetwork(events), make(chan error, 1)}
		site := web.New(func() web.Tab { return quietTab{diary: events} }, nil, madeUpPage, 50000)
		listener.broken <- errors.New("the listener broke")
		out := new(output)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		code := serve(ctx, listener, site, func(ctx context.Context) {
			<-ctx.Done()
			events.note("port closed")
		}, func() {}, out)
		if ctx.Err() != nil || code != 1 || !strings.Contains(out.String(), "the listener broke") || strings.Contains(out.String(), "Stopped.") {
			t.Errorf("serve gave %d and %q after %v, want 1 and the reason at once", code, out, ctx.Err())
		}
		events.check(t, "no new pages", "port closed")
	})
}

// A connection that only waits for its next request must not outlive the manager.
func TestClosesPlainConnectionsToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBubble(t, untilTold)
		client, err := b.network.dial(t.Context(), "", "")
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		synctest.Wait()
		begin := time.Now()
		b.stop()
		if _, err := client.Read(make([]byte, 1)); err != io.EOF || time.Since(begin) != 0 {
			t.Errorf("after %v came %v, want the end of the connection at once", time.Since(begin), err)
		}
	})
}

// The bubble fails the test if opening the browser never comes to an end.
func TestABrowserThatOpensTooLateHoldsNothingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		begin := time.Now()
		show(ctx, "http://127.0.0.1:50000", func(string) error { time.Sleep(time.Minute); return nil }, new(diary))
		if took := time.Since(begin); took != time.Second {
			t.Errorf("it waited %v for the browser, want 1 s, until the end of the program", took)
		}
		time.Sleep(time.Hour)
	})
}

func untilTold(ctx context.Context, _ *diary) { <-ctx.Done() }

func TestCutsOffClientsThatHang(t *testing.T) {
	read := func(client net.Conn) error { _, err := client.Read(make([]byte, 1)); return err }
	write := func(client net.Conn) error { _, err := client.Write(make([]byte, 100)); return err }
	readAll := func(client net.Conn) error {
		if _, err := io.Copy(io.Discard, client); err != nil {
			return err
		}
		return io.EOF
	}
	const request = "GET / HTTP/1.1\r\nHost: 127.0.0.1:50000\r\n"
	for name, test := range map[string]struct {
		send string
		wait func(client net.Conn) error // returns when the server hangs up
		want time.Duration
	}{
		"in the middle of a request": {"GET / HTTP/1.1\r\nHost: 127.0", read, 5 * time.Second},
		"before the body":            {request + "Content-Length: 10\r\n\r\n", readAll, 5 * time.Second},
		"after the answer":           {request + "\r\n", readAll, 5 * time.Second},
		"before the answer is read":  {request + "\r\n", write, 10 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := startBubble(t, untilTold)
				client, err := b.network.dial(t.Context(), "", "")
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
				begin := time.Now()
				client.SetDeadline(begin.Add(time.Hour))
				if _, err := io.WriteString(client, test.send); err != nil {
					t.Fatal(err)
				}
				err = test.wait(client)
				// After an answer, Go waits half a second more, so that the client can read it.
				if took := time.Since(begin); err == nil || took < test.want || took > test.want+time.Second/2 {
					t.Errorf("after %v came %v, want the server to hang up after %v", took, err, test.want)
				}
			})
		})
	}
}

// The limits for plain requests must not reach the pages that are connected.
// A client can't fill the memory with one header.
func TestRefusesAHugeHeader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBubble(t, untilTold)
		client, err := b.network.dial(t.Context(), "", "")
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		go io.WriteString(client, "GET / HTTP/1.1\r\nHost: 127.0.0.1:50000\r\nX-Huge: "+strings.Repeat("a", 2<<20)+"\r\n\r\n")
		answer, err := io.ReadAll(client)
		if !strings.HasPrefix(string(answer), "HTTP/1.1 431 ") {
			t.Errorf("got %.100q, %v, want a refusal", answer, err)
		}
	})
}

func TestAQuietPageStaysConnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startBubble(t, untilTold)
		page := b.connect(t)
		time.Sleep(24 * time.Hour)
		b.stop()
		if _, message, err := page.Read(t.Context()); strings.TrimSpace(string(message)) != `{"type":"stopping"}` {
			t.Errorf("after a day the page got %q, %v", message, err)
		}
	})
}
