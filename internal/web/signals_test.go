package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/session"
	"flippermanager/internal/signals"
	"flippermanager/internal/web"
)

// noSignals is for tests in which nobody asks for signals.
type noSignals struct{ web.Signals }

// library has what the test lets the app have recorded.
type library struct {
	err   error
	takes time.Duration
	asked []string
	ended error // why a reading ended early
}

func (l *library) ask(ctx context.Context, what string) error {
	l.asked = append(l.asked, what)
	select {
	case <-time.After(l.takes):
		return l.err
	case <-ctx.Done():
		l.ended = context.Cause(ctx)
		return l.ended
	}
}

func (l *library) Folders(ctx context.Context) (signals.Folders, error) {
	return signals.Folders{Folders: []signals.Folder{{Name: "2026-12-25_104207"}}, Decoder: "25.12"}, l.ask(ctx, "folders")
}

func (l *library) Contents(ctx context.Context, name string) (signals.Contents, error) {
	return signals.Contents{Folder: signals.Folder{Name: name}, Signals: []signals.Signal{}, Left: 3}, l.ask(ctx, name)
}

func (l *library) Recording(ctx context.Context, folder, file string) (signals.RecordingContents, error) {
	return signals.RecordingContents{Frequency: 433920000, Lengths: []int{500, -1000}}, l.ask(ctx, folder+" "+file)
}

func TestSignals(t *testing.T) {
	for path, test := range map[string]struct{ asks, want string }{
		"/api/signals":                         {"folders", `"folders":[{"name":"2026-12-25_104207"`},
		"/api/signals/2026-12-25_104207":       {"2026-12-25_104207", `"left":3`},
		"/api/signals/2026-12-25_104207/00001": {"2026-12-25_104207 00001", `"lengths":[500,-1000]`},
		"/api/signals/":                        {"folders", ""},
		"/api/signals/..%2F..%2Fnfc/a%2Fb":     {".. ../nfc/a/b", ""}, // the library refuses such names
	} {
		l := new(library)
		got := get(t, listenTo(t, l), path)
		if got.status != 200 || got.header.Get("Content-Type") != "application/json" || !json.Valid([]byte(got.body)) || !strings.Contains(got.body, test.want) {
			t.Errorf("GET %s = %d %s", path, got.status, got.body)
		}
		if asked := fmt.Sprint(l.asked); asked != "["+test.asks+"]" {
			t.Errorf("GET %s asks for %s, want %s", path, asked, test.asks)
		}
	}
}

// The page's console stays free of errors when a Flipper is unplugged, so even a
// refusal is a normal answer.
func TestSignalsThatCannotBeRead(t *testing.T) {
	for _, test := range []struct {
		err          error
		code, detail string
	}{
		{device.ErrNotReady, "not_ready", ""},
		{session.ErrNoCard, "no_card", ""},
		{session.ErrNotFound, "gone", ""},
		{signals.ErrNoName, "gone", ""},
		{fmt.Errorf("a table: %w", signals.ErrOtherVersion), "other_version", ""},
		{errors.Join(signals.ErrBroken, errors.New("no lengths")), "broken", ""},
		{session.ErrTooLong, "too_long", ""},
		{errors.New("something else"), "unexpected", "something else"},
	} {
		got := get(t, listenTo(t, &library{err: test.err}), "/api/signals/2026-12-25_104207/00001")
		var answer struct{ Message device.Message }
		if err := json.Unmarshal([]byte(got.body), &answer); err != nil || got.status != 200 {
			t.Fatalf("%v: %d %s", test.err, got.status, got.body)
		}
		if m := answer.Message; m.Code != test.code || m.Text == "" || m.Next == "" || m.Detail != test.detail {
			t.Errorf("%v: %+v, want %s", test.err, m, test.code)
		}
		if strings.Contains(got.body, "lengths") && test.code != "broken" {
			t.Errorf("%v: the answer has data too: %s", test.err, got.body)
		}
	}
}

func TestNobodyElseGetsSignals(t *testing.T) {
	l := new(library)
	port := listenTo(t, l)
	for request, want := range map[string]int{
		"GET /api/signals HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nSec-Fetch-Site: cross-site\r\nConnection: close\r\n\r\n": http.StatusForbidden,
		"GET /api/signals HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n":                                  http.StatusForbidden,
		"POST /api/signals HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nConnection: close\r\n\r\n":                              http.StatusMethodNotAllowed,
		"GET /api/signalsx HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nConnection: close\r\n\r\n":                              http.StatusNotFound,
	} {
		if got := ask(t, port, request); got.status != want {
			t.Errorf("%q = %d, want %d", request, got.status, want)
		}
	}
	if len(l.asked) != 0 {
		t.Errorf("somebody else asked for %v", l.asked)
	}
}

// newClient asks a server that has the limits of the real one.
func newClient(t *testing.T, library web.Signals) *http.Client {
	network := newNetwork()
	server := &http.Server{Handler: web.New(noTab, library, madeUpPage, 50000), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go server.Serve(network)
	t.Cleanup(func() { server.Close() })
	transport := &http.Transport{DialContext: network.dial}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

func read(t *testing.T, response *http.Response) string {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A long table takes longer to read than the server otherwise allows.
func TestALongReadingGetsItsAnswer(t *testing.T) {
	for takes, want := range map[time.Duration]string{time.Minute: `"left":3`, time.Hour: "unexpected"} {
		synctest.Test(t, func(t *testing.T) {
			l := &library{takes: takes}
			client := newClient(t, l)
			got, err := client.Get("http://127.0.0.1:50000/api/signals/2026-12-25_104207")
			if err != nil {
				t.Fatal(err)
			}
			if body := read(t, got); !strings.Contains(body, want) {
				t.Errorf("after %v: %s", takes, body)
			}
		})
	}
}

// Nobody waits for the answer when the page is gone.
func TestAReadingEndsWithThePage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &library{takes: time.Minute}
		client := newClient(t, l)
		ctx, leave := context.WithTimeout(t.Context(), 20*time.Second)
		defer leave()
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:50000/api/signals", nil)
		if _, err := client.Do(request); err == nil {
			t.Error("got an answer")
		}
		synctest.Wait()
		if l.ended == nil {
			t.Error("the reading goes on without the page")
		}
	})
}
