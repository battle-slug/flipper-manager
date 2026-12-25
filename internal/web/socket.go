package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"flippermanager/internal/device"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	// maxMessage is the most bytes that a message from the page may have. Real
	// ones are much shorter.
	maxMessage = 4 << 10
	// writeLimit is how long a page may take for one message.
	writeLimit = 10 * time.Second
	// closeLimit is how long a page may take to say goodbye.
	closeLimit = time.Second
)

var (
	errStopping     = errors.New("web: the manager is stopping")
	errWrongMessage = errors.New("web: the page sent a message that is not in docs/protocol.md")
)

// connect serves one open page over a WebSocket.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	// Browsers let every website open a WebSocket to any address.
	if origin := r.Header.Values("Origin"); len(origin) != 1 || origin[0] != "http://"+r.Host {
		http.Error(w, "Not allowed.", http.StatusForbidden)
		return
	}
	if !s.letIn() {
		http.Error(w, "The manager is stopping.", http.StatusServiceUnavailable)
		return
	}
	defer s.pages.Done()
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has told the browser
	}
	defer conn.CloseNow() // only matters after a panic, which Go's server catches
	conn.SetReadLimit(maxMessage)
	tab := s.open()
	defer tab.Close()

	// ctx ends with the reader, the writer or the server, and its cause says why.
	ctx, end := context.WithCancelCause(s.life)
	context.AfterFunc(ctx, func() {
		// A page that hangs would hold up everything that is still to be read or
		// written. This fails only if the connection is closed already.
		raw, limit := http.NewResponseController(w), time.Now().Add(closeLimit)
		_ = errors.Join(raw.SetReadDeadline(limit), raw.SetWriteDeadline(limit))
	})
	var reader sync.WaitGroup
	reader.Go(func() { end(listen(conn, tab)) })
	end(show(ctx, conn, tab))

	// Nothing depends on how well the goodbye works, because the page may be gone.
	status := websocket.StatusGoingAway
	switch context.Cause(ctx) {
	case errStopping:
		_ = sendJSON(conn, device.Event{Type: "stopping"})
	case errWrongMessage:
		status = websocket.StatusPolicyViolation
	}
	_ = conn.Close(status, "")
	reader.Wait() // a key that goes down in a closed tab would stay down
}

// keys are the Flipper's buttons as the page names them.
var keys = map[string]flipperpb.InputKey{
	"up":    flipperpb.InputKey_UP,
	"down":  flipperpb.InputKey_DOWN,
	"left":  flipperpb.InputKey_LEFT,
	"right": flipperpb.InputKey_RIGHT,
	"ok":    flipperpb.InputKey_OK,
	"back":  flipperpb.InputKey_BACK,
}

// listen does what the page asks for until the page goes away or sends something
// wrong.
func listen(conn *websocket.Conn, tab Tab) error {
	for {
		kind, message, err := conn.Read(context.Background())
		if err != nil {
			return err
		}
		if kind != websocket.MessageText {
			return errWrongMessage
		}
		if err := act(tab, message); err != nil {
			return err
		}
	}
}

// act does what a message asks for. The message must be exactly one of those in
// docs/protocol.md.
func act(tab Tab, message []byte) error {
	var m map[string]any
	if err := json.Unmarshal(message, &m); err != nil || !utf8.Valid(message) {
		return errWrongMessage
	}
	kind, _ := m["type"].(string)
	name, _ := m["key"].(string)
	key, hasKey := keys[name]
	down, hasDown := m["down"].(bool)
	path, hasPath := m["path"].(string)
	id, hasID := m["id"].(string)
	accept, hasAccept := m["accept"].(bool)
	switch { // the number of fields shows whether there are others
	case kind == "key" && hasKey && hasDown && len(m) == 3:
		tab.Key(key, down)
	case kind == "release_keys" && len(m) == 1:
		tab.ReleaseKeys()
	case kind == "launch" && hasPath && len(m) == 2:
		tab.Launch(path)
	case kind == "answer" && hasID && hasAccept && len(m) == 3:
		tab.Answer(id, accept)
	case kind == "retry" && len(m) == 1:
		tab.Retry()
	case kind == "refresh_apps" && len(m) == 1:
		tab.RefreshApps()
	case kind == "lend" && len(m) == 1:
		tab.Lend()
	case kind == "set_watch" && len(m) == 1:
		tab.SetWatch()
	case kind == "open_card" && len(m) == 1:
		tab.OpenCard()
	case kind == "eject_card" && len(m) == 1:
		tab.EjectCard()
	default:
		return errWrongMessage
	}
	return nil
}

// show sends everything that is new for the tab, until ctx or the tab ends or the
// page stops reading.
func show(ctx context.Context, conn *websocket.Conn, tab Tab) error {
	for {
		update, err := tab.Next(ctx)
		if err != nil {
			return err
		}
		if err := send(conn, update); err != nil {
			return err
		}
	}
}

// stateMessage shows the page a state. Events are messages by themselves.
type stateMessage struct {
	Type  string        `json:"type"`
	State *device.State `json:"state"`
}

func send(conn *websocket.Conn, update device.Update) error {
	var messages []any
	if update.State != nil {
		messages = append(messages, stateMessage{"state", update.State})
	}
	for _, event := range update.Events {
		messages = append(messages, event)
	}
	for _, message := range messages {
		if err := sendJSON(conn, message); err != nil {
			return err
		}
	}
	if update.Frame == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeLimit)
	defer cancel()
	return conn.Write(ctx, websocket.MessageBinary, picture(update.Frame))
}

func sendJSON(conn *websocket.Conn, message any) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeLimit)
	defer cancel()
	return wsjson.Write(ctx, conn, message)
}

// picture returns the orientation and the pixels of a frame as bytes.
func picture(frame *session.Frame) []byte {
	// The Flipper can send any number. One that does not fit into a byte must not
	// look like one that the page knows.
	orientation := byte(min(uint32(frame.Orientation), 255))
	return append([]byte{orientation}, frame.Pixels[:]...)
}
