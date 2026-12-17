package device

import (
	"slices"
	"sync"
	"time"

	"flippermanager/internal/flipperpb"
)

// Owner identifies the browser tab that holds a key.
type Owner int64

// KeySender sends one key event to the Flipper.
type KeySender interface {
	SendKey(key flipperpb.InputKey, event flipperpb.InputType) error
}

// Timing of the Flipper's own buttons, from the firmware's
// applications/services/input/input.c.
const (
	longPressAfter = 300 * time.Millisecond
	repeatEvery    = 150 * time.Millisecond
)

// allKeys are the Flipper's six buttons.
var allKeys = [...]flipperpb.InputKey{
	flipperpb.InputKey_UP,
	flipperpb.InputKey_DOWN,
	flipperpb.InputKey_RIGHT,
	flipperpb.InputKey_LEFT,
	flipperpb.InputKey_OK,
	flipperpb.InputKey_BACK,
}

// Keys turns "key down" and "key up" from the browser tabs into the events the
// Flipper's own buttons send. The first tab to press a key owns it until it is
// released.
//
// Only Start and Pause wait for the Flipper. The other methods queue their
// events, which are sent in the order they happened.
type Keys struct {
	mu      sync.Mutex
	sender  KeySender // nil while paused
	held    map[flipperpb.InputKey]*keyPress
	queue   []keyEvent
	sending bool       // a goroutine is emptying the queue
	sent    *sync.Cond // sending became false
}

// keyPress is one key being held.
type keyPress struct {
	owner Owner
	long  bool        // LONG was sent
	timer *time.Timer // sends the next event while the key is held
}

type keyEvent struct {
	key   flipperpb.InputKey
	event flipperpb.InputType
}

// NewKeys returns Keys that ignore presses until Start.
func NewKeys() *Keys {
	k := &Keys{held: make(map[flipperpb.InputKey]*keyPress)}
	k.sent = sync.NewCond(&k.mu)
	return k
}

// Start accepts presses and sends them to s. It first releases all six keys,
// because one may still be down from a connection that broke. If keys are held
// for an earlier sender, Start releases them there and waits, as Pause does.
func (k *Keys) Start(s KeySender) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.pause()
	k.sender = s
	for _, key := range allKeys {
		k.send(key, flipperpb.InputType_RELEASE)
	}
}

// Pause releases every held key and ignores presses until Start. When it
// returns, the releases were sent or the connection has failed, and nothing
// more goes to the sender.
func (k *Keys) Pause() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.pause()
}

// pause needs k.mu to be locked, and unlocks it while it waits. Another Start
// can get in during that time, so it begins again after each wait.
func (k *Keys) pause() {
	for {
		for _, key := range allKeys {
			if k.held[key] != nil {
				k.release(key)
			}
		}
		k.sender = nil
		if !k.sending {
			return
		}
		k.sent.Wait()
	}
}

// Down presses a key for a tab. It does nothing while paused or if the key is
// already held.
func (k *Keys) Down(o Owner, key flipperpb.InputKey) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.sender == nil || k.held[key] != nil || !slices.Contains(allKeys[:], key) {
		return
	}
	k.send(key, flipperpb.InputType_PRESS)
	press := &keyPress{owner: o}
	press.timer = time.AfterFunc(longPressAfter, func() {
		k.mu.Lock()
		defer k.mu.Unlock()
		if k.held[key] != press { // let go in the meantime
			return
		}
		press.timer.Reset(repeatEvery)
		if !press.long {
			press.long = true
			k.send(key, flipperpb.InputType_LONG)
			return
		}
		// Repeats that pile up while the Flipper is busy would go on after the
		// key is let go.
		if !slices.ContainsFunc(k.queue, func(e keyEvent) bool { return e.key == key }) {
			k.send(key, flipperpb.InputType_REPEAT)
		}
	})
	k.held[key] = press
}

// Up releases a key. It does nothing unless the tab holds it.
func (k *Keys) Up(o Owner, key flipperpb.InputKey) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if press := k.held[key]; press != nil && press.owner == o {
		k.release(key)
	}
}

// ReleaseOwner releases every key a tab holds, for when it closes or loses
// focus.
func (k *Keys) ReleaseOwner(o Owner) {
	for _, key := range allKeys {
		k.Up(o, key)
	}
}

// release ends the press of a held key. k.mu must be locked.
func (k *Keys) release(key flipperpb.InputKey) {
	press := k.held[key]
	delete(k.held, key)
	if !press.long {
		k.send(key, flipperpb.InputType_SHORT)
	}
	k.send(key, flipperpb.InputType_RELEASE)
}

// send queues an event, so that callers never wait for the Flipper. k.mu must
// be locked.
func (k *Keys) send(key flipperpb.InputKey, event flipperpb.InputType) {
	k.queue = append(k.queue, keyEvent{key, event})
	if !k.sending {
		k.sending = true
		go k.empty(k.sender)
	}
}

// empty sends the queue in order and ends when nothing is left.
func (k *Keys) empty(s KeySender) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for len(k.queue) > 0 {
		next := k.queue[0]
		k.queue = k.queue[1:]
		k.mu.Unlock()
		err := s.SendKey(next.key, next.event)
		k.mu.Lock()
		// The connection is gone, and the held keys with it. Its owner notices
		// that by itself and calls Start for the next one.
		if err != nil {
			k.sender = nil
			k.queue = nil
			clear(k.held)
		}
	}
	k.sending = false
	k.sent.Broadcast()
}
