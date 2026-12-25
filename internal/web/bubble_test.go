package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/web"

	"github.com/coder/websocket"
)

// network connects pages with the server inside a synctest bubble, where real
// connections do not work. Nothing is buffered: what one side writes waits
// until the other side reads it.
type network struct {
	arriving chan net.Conn
	closed   chan struct{}
}

func newNetwork() *network { return &network{make(chan net.Conn), make(chan struct{})} }

func (n *network) Accept() (net.Conn, error) {
	select {
	case conn := <-n.arriving:
		return conn, nil
	case <-n.closed:
		return nil, net.ErrClosed
	}
}

func (n *network) Close() error {
	close(n.closed)
	return nil
}

func (n *network) Addr() net.Addr { return &net.TCPAddr{} }

func (n *network) dial(context.Context, string, string) (net.Conn, error) {
	page, server := net.Pipe()
	select {
	case n.arriving <- server:
		return page, nil
	case <-n.closed:
		return nil, net.ErrClosed
	}
}

// scriptedTab shows what the test puts in updates and writes down what the page
// asks for. Closing updates ends the tab.
type scriptedTab struct {
	updates chan device.Update

	mu       sync.Mutex
	calls    []string
	closedAt time.Time
}

func newTab() *scriptedTab { return &scriptedTab{updates: make(chan device.Update, 100)} }

func (s *scriptedTab) Next(ctx context.Context) (device.Update, error) {
	select {
	case update, ok := <-s.updates:
		if !ok {
			return device.Update{}, errors.New("the tab has ended")
		}
		return update, nil
	case <-ctx.Done():
		return device.Update{}, ctx.Err()
	}
}

func (s *scriptedTab) note(call string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, fmt.Sprintf(call, args...))
}

func (s *scriptedTab) Key(key flipperpb.InputKey, down bool) { s.note("Key(%v, %v)", key, down) }
func (s *scriptedTab) ReleaseKeys()                          { s.note("ReleaseKeys()") }
func (s *scriptedTab) Launch(path string)                    { s.note("Launch(%q)", path) }
func (s *scriptedTab) Answer(id string, accept bool)         { s.note("Answer(%q, %v)", id, accept) }
func (s *scriptedTab) Retry()                                { s.note("Retry()") }
func (s *scriptedTab) RefreshApps()                          { s.note("RefreshApps()") }
func (s *scriptedTab) Lend()                                 { s.note("Lend()") }
func (s *scriptedTab) SetWatch()                             { s.note("SetWatch()") }
func (s *scriptedTab) OpenCard()                             { s.note("OpenCard()") }
func (s *scriptedTab) EjectCard()                            { s.note("EjectCard()") }

func (s *scriptedTab) Close() {
	s.note("Close()")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closedAt = time.Now()
}

// wantCalls waits until nothing moves any more and compares all calls so far.
func (s *scriptedTab) wantCalls(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.calls, want) {
		t.Errorf("the tab was asked:\n\t%s\nwant:\n\t%s", strings.Join(s.calls, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// wantClosed checks that the tab gets closed, and how long that takes from now.
func (s *scriptedTab) wantClosed(t *testing.T, after time.Duration) {
	t.Helper()
	start := time.Now()
	time.Sleep(time.Hour)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closedAt.IsZero() {
		t.Error("the tab was not closed within an hour")
	} else if took := s.closedAt.Sub(start); took != after {
		t.Errorf("the tab was closed after %v, want %v", took, after)
	}
}

// site is a server that runs in a bubble.
type site struct {
	*web.Server
	t       *testing.T
	network *network
	waiting chan web.Tab // the tabs that no page has got yet
}

// start runs a server. Each page that connects gets the next of the tabs.
func start(t *testing.T, tabs ...web.Tab) *site {
	waiting := make(chan web.Tab, len(tabs))
	for _, tab := range tabs {
		waiting <- tab
	}
	s := &site{web.New(func() web.Tab { return <-waiting }, noSignals{}, madeUpPage, 50000), t, newNetwork(), waiting}
	server := &http.Server{Handler: s.Server, ErrorLog: log.New(io.Discard, "", 0)}
	go server.Serve(s.network)
	t.Cleanup(func() { server.Close() })
	return s
}

// page is the browser's end of a WebSocket.
type page struct {
	*websocket.Conn
	t *testing.T
}

func (s *site) dial() (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(s.t.Context(), time.Minute)
	defer cancel()
	return websocket.Dial(ctx, "ws://127.0.0.1:50000/ws", &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: &http.Transport{DialContext: s.network.dial}},
		HTTPHeader: http.Header{"Origin": {"http://127.0.0.1:50000"}},
	})
}

func (s *site) connect() *page {
	s.t.Helper()
	conn, _, err := s.dial()
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { conn.CloseNow() })
	return &page{conn, s.t}
}

// receive waits for the next message.
func (p *page) receive() (websocket.MessageType, []byte, error) {
	ctx, cancel := context.WithTimeout(p.t.Context(), time.Minute)
	defer cancel()
	return p.Read(ctx)
}

// wantText checks that the next message is this JSON.
func (p *page) wantText(want string) {
	p.t.Helper()
	kind, message, err := p.receive()
	if err != nil {
		p.t.Fatalf("nothing came, want %s: %v", want, err)
	}
	var got, wanted any
	if err := json.Unmarshal([]byte(want), &wanted); err != nil {
		p.t.Fatal(err)
	}
	if err := json.Unmarshal(message, &got); err != nil || kind != websocket.MessageText || !reflect.DeepEqual(got, wanted) {
		p.t.Errorf("got %v %.2000q\nwant the text %s", kind, message, want)
	}
}
