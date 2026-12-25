package web_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/web"

	"github.com/coder/websocket"
)

// idleTab is a tab in which nothing ever happens.
type idleTab struct{}

func (idleTab) Next(ctx context.Context) (device.Update, error) {
	<-ctx.Done()
	return device.Update{}, ctx.Err()
}
func (idleTab) Key(flipperpb.InputKey, bool) {}
func (idleTab) ReleaseKeys()                 {}
func (idleTab) Launch(string)                {}
func (idleTab) Answer(string, bool)          {}
func (idleTab) Retry()                       {}
func (idleTab) RefreshApps()                 {}
func (idleTab) Lend()                        {}
func (idleTab) SetWatch()                    {}
func (idleTab) OpenCard()                    {}
func (idleTab) EjectCard()                   {}
func (idleTab) Close()                       {}

// upgrade is the end of a request for a WebSocket, with the key that its standard
// uses as an example.
var upgrade = "Connection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\n" +
	"Sec-WebSocket-Key: " + base64.StdEncoding.EncodeToString([]byte("the sample nonce")) + "\r\n\r\n"

// Browsers let every website open a WebSocket to any address, and tell only by
// the Origin which website it is.
func TestOnlyItsOwnPageMayConnect(t *testing.T) {
	var opened atomic.Int64
	port := listen(t, func() web.Tab { opened.Add(1); return idleTab{} })
	for name, test := range map[string]struct{ host, origins string }{
		"no origin":                 {"127.0.0.1:PORT", ""},
		"empty origin":              {"127.0.0.1:PORT", "Origin: \r\n"},
		"null":                      {"127.0.0.1:PORT", "Origin: null\r\n"},
		"a foreign website":         {"127.0.0.1:PORT", "Origin: https://example.com\r\n"},
		"https":                     {"127.0.0.1:PORT", "Origin: https://127.0.0.1:PORT\r\n"},
		"ws":                        {"127.0.0.1:PORT", "Origin: ws://127.0.0.1:PORT\r\n"},
		"no scheme":                 {"127.0.0.1:PORT", "Origin: 127.0.0.1:PORT\r\n"},
		"capitals":                  {"127.0.0.1:PORT", "Origin: HTTP://127.0.0.1:PORT\r\n"},
		"a path":                    {"127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT/\r\n"},
		"a trailing dot":            {"127.0.0.1:PORT", "Origin: http://127.0.0.1.:PORT\r\n"},
		"another port":              {"127.0.0.1:PORT", "Origin: http://127.0.0.1:3000\r\n"},
		"no port":                   {"127.0.0.1:PORT", "Origin: http://127.0.0.1\r\n"},
		"a sub-domain trick":        {"127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT.example.com\r\n"},
		"a login trick":             {"127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT@example.com\r\n"},
		"the manager's other name":  {"127.0.0.1:PORT", "Origin: http://localhost:PORT\r\n"},
		"the other way round":       {"localhost:PORT", "Origin: http://127.0.0.1:PORT\r\n"},
		"two origins":               {"127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT\r\nOrigin: http://example.com\r\n"},
		"the same origin twice":     {"127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT\r\nOrigin: http://127.0.0.1:PORT\r\n"},
		"two origins in one header": {"127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT, http://example.com\r\n"},
	} {
		got := ask(t, port, "GET /ws HTTP/1.1\r\nHost: "+test.host+"\r\n"+test.origins+upgrade)
		if got.status != 403 {
			t.Errorf("%s: got %d, want 403", name, got.status)
		}
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("%d tabs were opened, want none", n)
	}
	for _, host := range []string{"127.0.0.1:PORT", "localhost:PORT"} {
		got := ask(t, port, "GET /ws HTTP/1.1\r\nHost: "+host+"\r\nOrigin: http://"+host+"\r\nSec-WebSocket-Extensions: permessage-deflate\r\n"+upgrade)
		if compression := got.header["Sec-Websocket-Extensions"]; got.status != 101 || compression != nil {
			t.Errorf("the page at %s got %d %q with %q, want 101 without compression", host, got.status, got.body, compression)
		}
	}
}

func TestShowsTheState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		tab.updates <- device.Update{State: &device.State{
			Phase:   device.Ready,
			Note:    &device.Message{Code: "untested_firmware", Text: "Not tested with firmware 1.6.0.", Next: "Some things may not work."},
			Device:  &device.Info{Name: "Testname", Firmware: "1.6.0"},
			Battery: &device.Battery{Level: 80, State: "discharging"},
			Storage: &device.Storage{Total: 31_000_000_000, Free: 12_000_000_000},
			Apps: []device.App{{
				Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote (USB)", Category: "USB",
				Hint: "Disconnects the manager while it is open.", TakesUSB: true,
			}},
			AppsLoading: true,
			AppOpen:     true, AppName: "NFC", Locked: true,
			Screen: device.ScreenPaused,
			Launch: &device.Progress{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote (USB)", Step: device.StepChecking},
			Card:   &device.Card{Open: true},
		}}
		page.wantText(`{"type": "state", "state": {
			"phase": "ready",
			"problem": null,
			"note": {"code": "untested_firmware", "text": "Not tested with firmware 1.6.0.", "next": "Some things may not work.", "detail": ""},
			"device": {"name": "Testname", "firmware": "1.6.0"},
			"battery": {"level": 80, "state": "discharging"},
			"storage": {"total": 31000000000, "free": 12000000000},
			"apps": [{
				"path": "/ext/apps/USB/hid_usb.fap", "name": "Remote (USB)", "category": "USB", "unavailable": "",
				"hint": "Disconnects the manager while it is open.", "takesUSB": true, "lends": false
			}],
			"appsProblem": null, "appsLoading": true,
			"appOpen": true, "appName": "NFC", "locked": true,
			"screen": "paused",
			"launch": {"path": "/ext/apps/USB/hid_usb.fap", "name": "Remote (USB)", "step": "checking"},
			"card": {"open": true}
		}}`)
	})
}

func TestSendsEventsAfterTheStateAndThePictureLast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		picture := session.Frame{Orientation: flipperpb.ScreenOrientation_VERTICAL_FLIP}
		for i := range picture.Pixels {
			picture.Pixels[i] = byte(i/128*31 + i) // no two rows are the same
		}
		tab.updates <- device.Update{
			State: &device.State{Phase: device.Ready, Apps: []device.App{}, Screen: device.ScreenLive},
			Events: []device.Event{
				{Type: device.EventConfirmClosed, ID: "6"},
				{Type: device.EventConfirm, Confirm: &device.Confirm{ID: "7", Target: "Remote (USB)", CloseApp: true, OpenName: "NFC", TakesUSB: true}},
				{Type: device.EventMessage, Message: &device.Message{Code: "busy", Text: "The Flipper is busy and can't open NFC now.", Next: "Wait a moment, then try again.", Detail: "session: the app is busy"}},
				{Type: device.EventFocusRemote},
			},
			Frame: &picture,
		}
		page.wantText(`{"type": "state", "state": {
			"phase": "ready", "problem": null, "note": null, "device": null, "battery": null, "storage": null,
			"apps": [], "appsProblem": null, "appsLoading": false, "appOpen": false, "appName": "", "locked": false, "screen": "live", "launch": null, "card": null
		}}`)
		page.wantText(`{"type": "confirm_closed", "id": "6"}`)
		page.wantText(`{"type": "confirm", "confirm": {"id": "7", "target": "Remote (USB)", "closeApp": true, "openName": "NFC", "takesUSB": true, "lends": false}}`)
		page.wantText(`{"type": "message", "message": {
			"code": "busy", "text": "The Flipper is busy and can't open NFC now.", "next": "Wait a moment, then try again.", "detail": "session: the app is busy"
		}}`)
		page.wantText(`{"type": "focus_remote"}`)

		kind, got, err := page.receive()
		if err != nil || kind != websocket.MessageBinary || len(got) != 1025 {
			t.Fatalf("got %v of %d bytes, %v, want 1025 bytes", kind, len(got), err)
		}
		if got[0] != 3 {
			t.Errorf("the orientation is %d, want 3 for vertical and flipped", got[0])
		}
		// Bytes of three places, worked out by hand: the first, one in the middle
		// (row 3, column 5: 3*31 + 389 = 482, and 482 - 256 = 226) and the last
		// (7*31 + 1023 = 1240, and 1240 - 4*256 = 216).
		if got[1] != 0 || got[1+3*128+5] != 226 || got[1024] != 216 {
			t.Errorf("three pixel bytes are %d, %d and %d, want 0, 226 and 216", got[1], got[1+3*128+5], got[1024])
		}
		if !bytes.Equal(got[1:], picture.Pixels[:]) {
			t.Error("the pixels were changed on the way")
		}
	})
}

// A tab that stays open would hold its keys and keep the Flipper connected.
func TestClosesTheTabWhenThePageGoesAway(t *testing.T) {
	for name, leave := range map[string]func(*page){
		"closed":     func(p *page) { p.Close(websocket.StatusGoingAway, "") },
		"broken off": func(p *page) { p.CloseNow() },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tab := newTab()
				page := start(t, tab).connect()
				tab.wantCalls(t)
				leave(page)
				tab.wantCalls(t, "Close()")
			})
		})
	}
}

// Most updates hold only a picture or only a state.
func TestGoesOnWithEveryUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		wantPicture := func(first byte) {
			t.Helper()
			if kind, got, err := page.receive(); err != nil || kind != websocket.MessageBinary || len(got) != 1025 || got[1] != first {
				t.Fatalf("got %v %.40q, %v, want a picture that starts with %d", kind, got, err, first)
			}
		}
		tab.updates <- device.Update{Frame: &session.Frame{Pixels: [1024]byte{1}}}
		tab.updates <- device.Update{Events: []device.Event{{Type: device.EventFocusRemote}}}
		tab.updates <- device.Update{Frame: &session.Frame{Pixels: [1024]byte{2}}}
		wantPicture(1)
		page.wantText(`{"type": "focus_remote"}`)
		wantPicture(2)

		time.Sleep(24 * time.Hour) // a quiet connection stays
		tab.updates <- device.Update{Frame: &session.Frame{Pixels: [1024]byte{3}}}
		wantPicture(3)
	})
}

// The Flipper can send any number as the orientation. The page leaves out
// pictures whose orientation it does not know, so an unknown one must not turn
// into one of the four known ones on the way.
func TestAnUnknownOrientationStaysUnknown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		for orientation, want := range map[flipperpb.ScreenOrientation]byte{
			0: 0, 1: 1, 2: 2, 3: 3, 4: 4, 255: 255, 256: 255, 257: 255, -1: 255, -255: 255, 1 << 24: 255, -1 << 31: 255,
		} {
			tab.updates <- device.Update{Frame: &session.Frame{Orientation: orientation}}
			if _, got, err := page.receive(); err != nil || len(got) != 1025 || got[0] != want {
				t.Errorf("orientation %d: got %.4q, %v, want the first byte %d", orientation, got, err, want)
			}
		}
	})
}

func TestPassesOnWhatThePageAsksFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		for _, message := range []string{
			`{"type":"key","key":"up","down":true}`,
			`{"type":"key","key":"up","down":false}`,
			`{"type":"key","key":"down","down":true}`,
			`{"type":"key","key":"left","down":true}`,
			`{"type":"key","key":"right","down":true}`,
			`{"type":"key","key":"ok","down":true}`,
			`{"type":"key","key":"back","down":true}`,
			`{"type":"release_keys"}`,
			`{"type":"launch","path":"/ext/apps/NFC/nfc.fap"}`,
			`{"type":"answer","id":"7","accept":true}`,
			`{"type":"answer","id":"8","accept":false}`,
			`{"type":"retry"}`,
			`{"type":"refresh_apps"}`,
			`{"type":"lend"}`,
			`{"type":"set_watch"}`,
			`{"type":"open_card"}`,
			`{"type":"eject_card"}`,
			` { "down" : false , "key" : "ok" , "type" : "key" } `, // the order and spaces mean nothing
		} {
			if err := page.Write(t.Context(), websocket.MessageText, []byte(message)); err != nil {
				t.Fatalf("%s: %v", message, err)
			}
		}
		tab.wantCalls(t,
			"Key(UP, true)",
			"Key(UP, false)",
			"Key(DOWN, true)",
			"Key(LEFT, true)",
			"Key(RIGHT, true)",
			"Key(OK, true)",
			"Key(BACK, true)",
			"ReleaseKeys()",
			`Launch("/ext/apps/NFC/nfc.fap")`,
			`Answer("7", true)`,
			`Answer("8", false)`,
			"Retry()",
			"RefreshApps()",
			"Lend()",
			"SetWatch()",
			"OpenCard()",
			"EjectCard()",
			"Key(OK, false)",
		)
	})
}

// Only the nine messages of docs/protocol.md, exactly. Anything else means that
// something other than the page is talking, or a page of another version.
func TestClosesTheConnectionAfterAWrongMessage(t *testing.T) {
	text, binary := websocket.MessageText, websocket.MessageBinary
	for name, test := range map[string]struct {
		kind    websocket.MessageType
		message string
	}{
		"binary":                    {binary, `{"type":"retry"}`},
		"empty":                     {text, ``},
		"no JSON":                   {text, `retry`},
		"broken JSON":               {text, `{"type":"retry"`},
		"a comma too many":          {text, `{"type":"retry",}`},
		"not UTF-8":                 {text, "{\"type\":\"launch\",\"path\":\"/ext/apps/\xff.fap\"}"},
		"two messages in one":       {text, `{"type":"retry"}{"type":"retry"}`},
		"text after the message":    {text, `{"type":"retry"} x`},
		"null":                      {text, `null`},
		"a string":                  {text, `"retry"`},
		"a list":                    {text, `[{"type":"retry"}]`},
		"no type":                   {text, `{}`},
		"only a key":                {text, `{"key":"ok","down":true}`},
		"an unknown type":           {text, `{"type":"format_card"}`},
		"a type of the manager":     {text, `{"type":"stopping"}`},
		"a type in capitals":        {text, `{"type":"Retry"}`},
		"a name in capitals":        {text, `{"Type":"retry"}`},
		"the type is a number":      {text, `{"type":1}`},
		"the type is null":          {text, `{"type":null}`},
		"the type is a list":        {text, `{"type":["retry"]}`},
		"an unknown field":          {text, `{"type":"retry","force":true}`},
		"a field of another type":   {text, `{"type":"retry","path":"/ext/apps/NFC/nfc.fap"}`},
		"release_keys with a key":   {text, `{"type":"release_keys","key":"ok"}`},
		"refresh_apps with null":    {text, `{"type":"refresh_apps","path":null}`},
		"a key without a name":      {text, `{"type":"key","down":true}`},
		"a key without down":        {text, `{"type":"key","key":"ok"}`},
		"an unknown key":            {text, `{"type":"key","key":"power","down":true}`},
		"a key in capitals":         {text, `{"type":"key","key":"OK","down":true}`},
		"an empty key":              {text, `{"type":"key","key":"","down":true}`},
		"the key is a number":       {text, `{"type":"key","key":4,"down":true}`},
		"the key is a list":         {text, `{"type":"key","key":["ok"],"down":true}`},
		"down is a string":          {text, `{"type":"key","key":"ok","down":"true"}`},
		"down is a number":          {text, `{"type":"key","key":"ok","down":1}`},
		"down is null":              {text, `{"type":"key","key":"ok","down":null}`},
		"a key with more":           {text, `{"type":"key","key":"ok","down":true,"id":"7"}`},
		"launch without a path":     {text, `{"type":"launch"}`},
		"the path is a list":        {text, `{"type":"launch","path":["/ext/apps/NFC/nfc.fap"]}`},
		"launch with arguments":     {text, `{"type":"launch","path":"/ext/apps/NFC/nfc.fap","args":"x"}`},
		"set_watch with a time":     {text, `{"type":"set_watch","time":0}`},
		"lend with a path":          {text, `{"type":"lend","path":"/ext/apps/USB/sd_card_reader.fap"}`},
		"eject_card with a disk":    {text, `{"type":"eject_card","disk":"disk2"}`},
		"open_card with a folder":   {text, `{"type":"open_card","path":"/Applications"}`},
		"lend read-only":            {text, `{"type":"lend","readOnly":true}`},
		"an answer without an id":   {text, `{"type":"answer","accept":true}`},
		"an answer without accept":  {text, `{"type":"answer","id":"7"}`},
		"the id is a number":        {text, `{"type":"answer","id":7,"accept":true}`},
		"accept is a string":        {text, `{"type":"answer","id":"7","accept":"yes"}`},
		"an answer with more":       {text, `{"type":"answer","id":"7","accept":true,"close":true}`},
		"nested far too deep":       {text, strings.Repeat(`[`, 4000)},
		"the message is a JSON key": {text, `{"{\"type\":\"retry\"}":true}`},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tab := newTab()
				page := start(t, tab).connect()
				if err := page.Write(t.Context(), test.kind, []byte(test.message)); err != nil {
					t.Fatal(err)
				}
				// The reason stays empty: what went wrong inside is nothing for the page.
				var closed websocket.CloseError
				if _, got, err := page.receive(); !errors.As(err, &closed) || closed != (websocket.CloseError{Code: websocket.StatusPolicyViolation}) {
					t.Errorf("got %q, %v, want the connection closed with status 1008 and no reason", got, err)
				}
				page.Write(t.Context(), websocket.MessageText, []byte(`{"type":"retry"}`)) // too late
				tab.wantCalls(t, "Close()")
			})
		})
	}
}

func TestTakesMessagesOfUpTo4KiB(t *testing.T) {
	launch := func(length int) (message []byte, path string) {
		path = "/ext/apps/" + strings.Repeat("a", length-len(`{"type":"launch","path":"/ext/apps/"}`))
		return []byte(`{"type":"launch","path":"` + path + `"}`), path
	}
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		longest, path := launch(4096)
		if err := page.Write(t.Context(), websocket.MessageText, longest); err != nil {
			t.Fatal(err)
		}
		tab.wantCalls(t, "Launch("+strconv.Quote(path)+")")
		tooLong, _ := launch(4097)
		go page.Write(t.Context(), websocket.MessageText, tooLong)
		if _, got, err := page.receive(); websocket.CloseStatus(err) != websocket.StatusMessageTooBig {
			t.Errorf("got %q, %v, want the connection closed with status 1009", got, err)
		}
		tab.wantCalls(t, "Launch("+strconv.Quote(path)+")", "Close()")
	})
}

func TestEndsWithTheTab(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, tab).connect()
		tab.updates <- device.Update{Events: []device.Event{{Type: device.EventFocusRemote}}}
		close(tab.updates)
		page.wantText(`{"type": "focus_remote"}`)
		if _, got, err := page.receive(); websocket.CloseStatus(err) != websocket.StatusGoingAway {
			t.Errorf("got %q, %v, want the connection closed with status 1001", got, err)
		}
		tab.wantCalls(t, "Close()")
	})
}

// slowTab takes a moment for every key.
type slowTab struct{ *scriptedTab }

func (s slowTab) Key(key flipperpb.InputKey, down bool) {
	time.Sleep(100 * time.Millisecond)
	s.scriptedTab.Key(key, down)
}

// A key that goes down in a closed tab would stay down.
func TestUsesNoTabAfterClosingIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, slowTab{tab}).connect()
		page.Write(t.Context(), websocket.MessageText, []byte(`{"type":"key","key":"ok","down":true}`))
		synctest.Wait() // until the key is on its way. What is still unread when a tab ends doesn't count
		close(tab.updates)
		if _, _, err := page.receive(); err == nil {
			t.Error("the connection stayed open")
		}
		time.Sleep(time.Second)
		tab.wantCalls(t, "Key(OK, true)", "Close()")
	})
}

func TestAPageThatHangsDoesNotHoldUpTheEnd(t *testing.T) {
	t.Run("if it takes everything but never answers", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tab := newTab()
			conn, err := start(t, tab).network.dial(t.Context(), "", "")
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			go io.Copy(io.Discard, conn)
			io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: 127.0.0.1:50000\r\nOrigin: http://127.0.0.1:50000\r\n"+upgrade)
			synctest.Wait()
			close(tab.updates)
			tab.wantClosed(t, time.Second)
		})
	})
	// The others do not read either.
	t.Run("when the tab ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tab := newTab()
			start(t, tab).connect()
			close(tab.updates)
			tab.wantClosed(t, time.Second)
		})
	})
	t.Run("after a wrong message", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tab := newTab()
			page := start(t, tab).connect()
			page.Write(t.Context(), websocket.MessageText, []byte(`{}`))
			tab.wantClosed(t, time.Second)
		})
	})
	t.Run("in the middle of a picture", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tab := newTab()
			page := start(t, tab).connect()
			tab.updates <- device.Update{Frame: &session.Frame{}}
			synctest.Wait() // the server is waiting for the page to take the picture
			page.Write(t.Context(), websocket.MessageText, []byte(`{}`))
			tab.wantClosed(t, time.Second)
		})
	})
}

// The Flipper must not wait for a page that has stopped reading, and its tab
// must not stay open.
func TestCutsOffAPageThatStopsReading(t *testing.T) {
	for name, update := range map[string]device.Update{
		"a state":   {State: &device.State{Phase: device.Ready, Apps: []device.App{}}},
		"an event":  {Events: []device.Event{{Type: device.EventFocusRemote}}},
		"a picture": {Frame: &session.Frame{}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tab := newTab()
				start(t, tab).connect()
				tab.updates <- update
				tab.updates <- update
				tab.wantClosed(t, 10*time.Second)
				tab.wantCalls(t, "Close()")
			})
		})
	}
}

func TestStopTellsEveryPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tabs := []*scriptedTab{newTab(), newTab(), newTab()}
		site := start(t, tabs[0], tabs[1], tabs[2])
		pages := []*page{site.connect(), site.connect(), site.connect()}
		begin := time.Now()
		var told sync.WaitGroup
		for _, page := range pages {
			told.Go(func() {
				page.wantText(`{"type": "stopping"}`)
				if _, got, err := page.receive(); websocket.CloseStatus(err) != websocket.StatusGoingAway {
					t.Errorf("got %q, %v, want the connection closed with status 1001", got, err)
				}
			})
		}
		site.Stop()
		if took := time.Since(begin); took != 0 {
			t.Errorf("Stop took %v, although every page answered at once", took)
		}
		for _, tab := range tabs {
			tab.mu.Lock() // no waiting here: the tabs must be closed when Stop returns
			if !slices.Equal(tab.calls, []string{"Close()"}) {
				t.Errorf("after Stop the tab was asked %q, want only Close()", tab.calls)
			}
			tab.mu.Unlock()
		}
		told.Wait()
	})
}

func TestStopWaitsAtMostTwoSeconds(t *testing.T) {
	t.Run("for a page that hangs", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tab := newTab()
			site := start(t, tab)
			site.connect()
			tab.updates <- device.Update{Frame: &session.Frame{}}
			tab.updates <- device.Update{Frame: &session.Frame{}}
			synctest.Wait()
			begin := time.Now()
			site.Stop()
			if took := time.Since(begin); took != time.Second {
				t.Errorf("Stop took %v, want 1s", took)
			}
			tab.wantCalls(t, "Close()")
		})
	})
	t.Run("for a tab that hangs", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tab := stuckTab{newTab(), make(chan struct{})}
			defer close(tab.released)
			site := start(t, tab)
			site.connect()
			synctest.Wait()
			begin := time.Now()
			site.Stop()
			if took := time.Since(begin); took != 2*time.Second {
				t.Errorf("Stop took %v, want 2s", took)
			}
		})
	})
}

// stuckTab does not notice that it should end.
type stuckTab struct {
	*scriptedTab
	released chan struct{}
}

func (s stuckTab) Next(context.Context) (device.Update, error) {
	<-s.released
	return device.Update{}, errors.New("the tab was stuck")
}

func TestLetsNoPageInAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		site := start(t) // a tab would have to wait for ever
		site.Stop()
		site.Stop() // the second time changes nothing
		_, answer, err := site.dial()
		if err == nil || answer == nil || answer.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("got %v, %v, want status 503", answer, err)
		}
	})
}

// A page can arrive at the very moment the manager stops. Whoever comes first,
// no tab may be left open.
func TestAPageThatArrivesDuringStop(t *testing.T) {
	outcomes := make(map[string]int)
	for round := 0; round < 300 || len(outcomes) < 2; round++ {
		if round == 10_000 {
			t.Fatalf("only one order came up: %v", outcomes)
		}
		synctest.Test(t, func(t *testing.T) {
			tab := newTab()
			site := start(t, tab)
			outcome := make(chan string, 1)
			go func() {
				conn, answer, err := site.dial()
				if err != nil {
					outcome <- fmt.Sprint("refused with ", answer.StatusCode)
					return
				}
				defer conn.CloseNow()
				_, message, err := conn.Read(t.Context())
				outcome <- fmt.Sprintf("told %s, %v", strings.TrimSpace(string(message)), err)
			}()
			for range round % 300 * 15 { // a little later each time
				runtime.Gosched()
			}
			site.Stop()
			tab.mu.Lock()
			calls := slices.Clone(tab.calls)
			tab.mu.Unlock()
			result := <-outcome
			outcomes[result]++
			switch {
			case result == "refused with 503" && len(calls) == 0 && len(site.waiting) == 1:
			case result == `told {"type":"stopping"}, <nil>` && slices.Equal(calls, []string{"Close()"}):
			default:
				t.Errorf("the page was %s, the tab was asked %q when Stop returned", result, calls)
			}
		})
		if t.Failed() {
			return
		}
	}
}

func TestPagesDoNotDisturbEachOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tabs := []*scriptedTab{newTab(), newTab(), newTab()}
		site := start(t, tabs[0], tabs[1], tabs[2])
		good, hanging, wrong := site.connect(), site.connect(), site.connect()

		tabs[1].updates <- device.Update{Frame: &session.Frame{}}
		tabs[1].updates <- device.Update{Frame: &session.Frame{}}
		hanging.Write(t.Context(), websocket.MessageText, []byte(`{"type":"key","key":"ok","down":true}`))
		wrong.Write(t.Context(), websocket.MessageText, []byte(`{"type":"nonsense"}`))
		good.Write(t.Context(), websocket.MessageText, []byte(`{"type":"key","key":"back","down":true}`))

		tabs[0].updates <- device.Update{Events: []device.Event{{Type: device.EventFocusRemote}}}
		begin := time.Now()
		good.wantText(`{"type": "focus_remote"}`)
		if waited := time.Since(begin); waited != 0 {
			t.Errorf("the message took %v, because other pages hang", waited)
		}
		time.Sleep(time.Minute)
		tabs[0].wantCalls(t, "Key(BACK, true)")
		tabs[1].wantCalls(t, "Key(OK, true)", "Close()")
		tabs[2].wantCalls(t, "Close()")
	})
}

func TestLeavesNoGoroutineAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		site := start(t, newTab(), newTab())
		site.connect()
		site.connect()
		working := regexp.MustCompile(`flippermanager/internal/web\.\S+`)
		stacks := func() []string {
			synctest.Wait()
			all := make([]byte, 1<<20)
			return working.FindAllString(string(all[:runtime.Stack(all, true)]), -1)
		}
		if len(stacks()) == 0 {
			t.Fatal("two pages are connected, but nothing of this package is running")
		}
		site.Stop()
		if left := stacks(); len(left) > 0 {
			t.Errorf("still running: %q", left)
		}
	})
}

// brokenTab has a mistake in it.
type brokenTab struct{ *scriptedTab }

func (b brokenTab) Next(context.Context) (device.Update, error) { panic("a mistake") }

// Go's server catches a panic. The page must not stay connected and frozen.
func TestAMistakeInATabDisconnectsThePage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tab := newTab()
		page := start(t, brokenTab{tab}).connect()
		begin := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		if _, message, err := page.Read(ctx); err == nil || ctx.Err() != nil {
			t.Errorf("after %v the page got %q, %v, want it to be disconnected", time.Since(begin), message, err)
		}
		tab.wantCalls(t, "Close()")
	})
}
