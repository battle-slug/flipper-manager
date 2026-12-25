package web

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"flippermanager/internal/flipperpb"
)

// translator writes every call down as the message that asks for it.
type translator struct {
	Tab
	messages []map[string]any
}

func (r *translator) note(message map[string]any) { r.messages = append(r.messages, message) }

func (r *translator) Key(key flipperpb.InputKey, down bool) {
	r.note(map[string]any{"type": "key", "key": strings.ToLower(key.String()), "down": down})
}
func (r *translator) ReleaseKeys()       { r.note(map[string]any{"type": "release_keys"}) }
func (r *translator) Launch(path string) { r.note(map[string]any{"type": "launch", "path": path}) }
func (r *translator) Answer(id string, accept bool) {
	r.note(map[string]any{"type": "answer", "id": id, "accept": accept})
}
func (r *translator) Retry()       { r.note(map[string]any{"type": "retry"}) }
func (r *translator) RefreshApps() { r.note(map[string]any{"type": "refresh_apps"}) }
func (r *translator) Lend()        { r.note(map[string]any{"type": "lend"}) }
func (r *translator) SetWatch()    { r.note(map[string]any{"type": "set_watch"}) }
func (r *translator) OpenCard()    { r.note(map[string]any{"type": "open_card"}) }
func (r *translator) EjectCard()   { r.note(map[string]any{"type": "eject_card"}) }

// A message either does nothing, or exactly what it says and nothing more.
func FuzzAct(f *testing.F) {
	for _, message := range []string{
		`{"type":"key","key":"up","down":true}`,
		`{"type":"key","key":"back","down":false}`,
		`{"type":"release_keys"}`,
		`{"type":"launch","path":"/ext/apps/NFC/nfc.fap"}`,
		`{"type":"launch","path":"\ud800\u0000<b>"}`,
		`{"type":"answer","id":"7","accept":true}`,
		`{"type":"retry"}`,
		`{"type":"refresh_apps"}`,
		`{"type":"lend"}`,
		`{"type":"set_watch"}`,
		`{"type":"open_card"}`,
		`{"type":"eject_card"}`,
		`{"type":"retry","path":null}`,
		`{"TYPE":"retry"}`,
		`{"type":"key","key":{},"down":[]}`,
		"{\"type\":\"launch\",\"path\":\"\xff\"}",
		`[[[[[`,
		`1e999999`,
		``,
	} {
		f.Add([]byte(message))
	}
	f.Fuzz(func(t *testing.T, message []byte) {
		var tab translator
		err := act(&tab, message)
		if err != nil {
			if len(tab.messages) != 0 {
				t.Errorf("%q was refused, but did %v", message, tab.messages)
			}
			return
		}
		var meant map[string]any
		if err := json.Unmarshal(message, &meant); err != nil || len(tab.messages) != 1 || !reflect.DeepEqual(tab.messages[0], meant) {
			t.Errorf("%q did %v", message, tab.messages)
		}
	})
}
