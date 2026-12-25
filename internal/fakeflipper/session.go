package fakeflipper

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
	"time"

	"flippermanager/internal/flipperpb"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"
)

const (
	// maxMessage is far more than any request needs.
	maxMessage = 64 << 10
	// setupDelay is how long an app needs, once it runs, to show its screen and to
	// take over the USB port.
	setupDelay = 50 * time.Millisecond
)

// session is the binary protocol on a line. It ends when the Mac stops it or sends
// nonsense. The real one notices that only when more input arrives, and loses it.
type session struct {
	input     []byte          // the beginning of a message
	request   *flipperpb.Main // the one it is dealing with, nil if there is none
	replies   [][]byte        // the parts of the reply that are not sent yet
	over      bool
	streaming bool   // the Mac wants pictures
	shown     []byte // the picture the Mac has

	held      [6]bool // the keys that are pressed, by flipperpb.InputKey
	pressedIn any     // what was in front when the first of them was pressed
}

// receive takes a byte of input.
func (s *session) receive(b byte) {
	s.input = append(s.input, b)
	if s.request = decode(s.input); s.request != nil {
		s.input = nil
		s.over = s.request.Content == nil || s.request.GetStopSession() != nil
	}
}

// waits reports whether a request has to wait. For the thread that loads apps, it
// does while that is busy, and so does the reply to a start. For a file, it does
// while an app has that open.
func (f *Flipper) waits(request *flipperpb.Main) bool {
	switch content := request.Content.(type) {
	case *flipperpb.Main_AppStartRequest, *flipperpb.Main_AppLockStatusRequest:
		return f.loading
	case *flipperpb.Main_StorageReadRequest:
		return f.held != "" && f.held == content.StorageReadRequest.GetPath()
	}
	return false
}

// reply carries out the request, and then sends one part of the reply each time.
func (l *line) reply() {
	s := l.session
	if len(s.replies) == 0 {
		replies := l.handle(s.request)
		for i, reply := range replies {
			reply.CommandId = s.request.CommandId
			reply.HasNext = i < len(replies)-1
			s.replies = append(s.replies, encode(reply))
		}
		return
	}
	l.out, s.replies = s.replies[0], s.replies[1:]
	if len(s.replies) == 0 {
		s.request = nil
	}
}

// decode returns the message that comes after its length, or nil if its end is
// still missing. Nonsense gives an empty message, because the reply to it has
// the ID 0.
func decode(b []byte) *flipperpb.Main {
	size, n := binary.Uvarint(b)
	if n == 0 && len(b) < binary.MaxVarintLen64 || n > 0 && size <= maxMessage && len(b) < n+int(size) {
		return nil
	}
	message := &flipperpb.Main{}
	if n <= 0 || size > maxMessage || proto.Unmarshal(b[n:], message) != nil || message.Content == nil {
		return &flipperpb.Main{}
	}
	return message
}

// handle carries out a request and returns the messages of the reply.
func (l *line) handle(request *flipperpb.Main) []*flipperpb.Main {
	switch content := request.Content.(type) {
	case nil:
		return status(flipperpb.CommandStatus_ERROR_DECODE)
	case *flipperpb.Main_StopSession:
		return status(flipperpb.CommandStatus_OK)
	case *flipperpb.Main_AppStartRequest:
		path := content.AppStartRequest.GetName()
		l.f.started = append(l.f.started, path)
		result, _ := l.f.load(path, content.AppStartRequest.GetArgs())
		return status(result)
	case *flipperpb.Main_AppLockStatusRequest:
		return []*flipperpb.Main{{Content: &flipperpb.Main_AppLockStatusResponse{
			AppLockStatusResponse: &flipperpb.LockStatusResponse{Locked: l.f.app != nil},
		}}}
	case *flipperpb.Main_DesktopIsLockedRequest:
		if l.f.locked {
			return status(flipperpb.CommandStatus_OK)
		}
		return status(flipperpb.CommandStatus_ERROR)
	case *flipperpb.Main_SystemPingRequest:
		if request.HasNext {
			return status(flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS)
		}
		return []*flipperpb.Main{{Content: &flipperpb.Main_SystemPingResponse{
			SystemPingResponse: &flipperpb.PingResponse{Data: content.SystemPingRequest.GetData()},
		}}}
	case *flipperpb.Main_SystemSetDatetimeRequest:
		return l.f.clock.set(content.SystemSetDatetimeRequest.GetDatetime())
	case *flipperpb.Main_SystemGetDatetimeRequest:
		return l.f.clock.read()
	case *flipperpb.Main_GuiSendInputEventRequest:
		event := content.GuiSendInputEventRequest
		_, knownKey := flipperpb.InputKey_name[int32(event.GetKey())]
		_, knownType := flipperpb.InputType_name[int32(event.GetType())]
		if !knownKey || !knownType {
			return status(flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS)
		}
		l.input(event.GetKey(), event.GetType())
		return status(flipperpb.CommandStatus_OK)
	case *flipperpb.Main_GuiStartScreenStreamRequest:
		if l.session.streaming {
			return status(flipperpb.CommandStatus_ERROR_VIRTUAL_DISPLAY_ALREADY_STARTED)
		}
		l.session.streaming, l.session.shown = true, nil
		return status(flipperpb.CommandStatus_OK)
	case *flipperpb.Main_GuiStopScreenStreamRequest:
		l.session.streaming = false
		return status(flipperpb.CommandStatus_OK)
	case *flipperpb.Main_StorageInfoRequest:
		return l.f.space(content.StorageInfoRequest.GetPath())
	case *flipperpb.Main_StorageListRequest:
		return l.f.list(content.StorageListRequest.GetPath())
	case *flipperpb.Main_StorageStatRequest:
		return l.f.stat(content.StorageStatRequest.GetPath())
	case *flipperpb.Main_StorageReadRequest:
		return l.f.read(content.StorageReadRequest.GetPath())
	case *flipperpb.Main_PropertyGetRequest:
		category, prefix, _ := strings.Cut(content.PropertyGetRequest.GetKey(), ".")
		if category != "pwrinfo" {
			return status(flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS)
		}
		return l.f.powerInfo(prefix)
	}
	return status(flipperpb.CommandStatus_ERROR_NOT_IMPLEMENTED)
}

// load begins to load an app with its argument, and returns how that will end.
// For an app that can't start, it also returns the reason that the loader gives.
func (f *Flipper) load(path, args string) (result flipperpb.CommandStatus, reason string) {
	i := slices.IndexFunc(f.apps, func(a App) bool { return a.Path == path })
	switch {
	case f.app != nil || f.loading:
		return flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED, ""
	case i < 0 || f.noCard:
		return flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS, ""
	}
	app := newOpenApp(f.apps[i])
	app.args = args
	_, largest := f.memory()
	result, reason = app.StartError, "Invalid file"
	if result == 0 && app.Memory > largest {
		result, reason = flipperpb.CommandStatus_ERROR_APP_CANT_START, "Not enough memory"
	}
	f.loading = true
	f.after(app.StartTakes, func() {
		f.loading = false
		if result == 0 {
			f.app = app
			f.after(setupDelay, func() { f.setUp(app) })
		}
	})
	return result, reason
}

// memory returns how much memory is free in all, and in its largest block. The
// model knows no other blocks: an open app holds the block that it needed to load,
// and a session holds some memory too.
func (f *Flipper) memory() (free, largest int) {
	free, largest = f.freeHeap, f.largestBlock
	if f.app != nil {
		free -= f.app.Memory
		largest -= f.app.Memory
	}
	if f.inSession() {
		free -= sessionMemory
		largest -= sessionMemory
	}
	return max(free, 0), max(min(largest, free), 0)
}

// status returns a reply that carries nothing but a status.
func status(status flipperpb.CommandStatus) []*flipperpb.Main {
	return []*flipperpb.Main{{CommandStatus: status, Content: &flipperpb.Main_Empty{Empty: &flipperpb.Empty{}}}}
}

// powerInfo returns the battery values whose keys begin with prefix, one
// message each, and an empty message as the end.
func (f *Flipper) powerInfo(prefix string) (replies []*flipperpb.Main) {
	for _, value := range [][2]string{
		{"format.major", "2"},
		{"format.minor", "1"},
		{"charge.level", strconv.Itoa(f.charge)},
		{"charge.state", f.chargeState},
		{"charge.voltage.limit", "4208"},
		{"battery.voltage", "3987"},
		{"battery.current", "-96"},
		{"battery.temp", "25"},
		{"battery.health", "100"},
		{"capacity.remain", "1680"},
		{"capacity.full", "2100"},
		{"capacity.design", "2100"},
	} {
		if strings.HasPrefix(value[0], prefix) {
			replies = append(replies, &flipperpb.Main{Content: &flipperpb.Main_PropertyGetResponse{
				PropertyGetResponse: &flipperpb.GetResponse{Key: value[0], Value: value[1]},
			}})
		}
	}
	return append(replies, status(flipperpb.CommandStatus_OK)...)
}

// encode returns a message as it goes over USB: its length, then the message.
func encode(message *flipperpb.Main) []byte {
	var b bytes.Buffer
	if _, err := protodelim.MarshalTo(&b, message); err != nil {
		panic("fakeflipper: " + err.Error()) // only a test that sets a text that is not UTF-8
	}
	return b.Bytes()
}
