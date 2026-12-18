package device

import "flippermanager/internal/session"

// Phase says where the manager is with the connection.
type Phase string

const (
	Searching    Phase = "searching"     // no Flipper found
	Blocked      Phase = "blocked"       // qFlipper or another program has the port
	Connecting   Phase = "connecting"    // opening the port and starting a session
	UpdateNeeded Phase = "update_needed" // firmware too old; the port stays closed until Retry
	Ready        Phase = "ready"
	Lent         Phase = "lent" // the Flipper has lent its SD card to the Mac; the port is away until it is back
)

// Screen says whether the picture is current.
type Screen string

const (
	ScreenOff    Screen = "off" // not connected
	ScreenLive   Screen = "live"
	ScreenPaused Screen = "paused" // briefly, while checking or closing an app
)

// State is everything a tab shows except the picture. Tabs always get a
// complete State, never a change to the previous one.
type State struct {
	Phase       Phase     `json:"phase"`
	Problem     *Message  `json:"problem"`     // why the Flipper is not ready
	Note        *Message  `json:"note"`        // a warning while ready, such as untested firmware
	Device      *Info     `json:"device"`      // nil until known
	Battery     *Battery  `json:"battery"`     // nil until known
	Storage     *Storage  `json:"storage"`     // nil until known, or without an SD card
	Apps        []App     `json:"apps"`        // never nil
	AppsProblem *Message  `json:"appsProblem"` // why the list is empty
	AppsLoading bool      `json:"appsLoading"` // Apps is out of date or not known yet, and is being read
	AppOpen     bool      `json:"appOpen"`
	AppName     string    `json:"appName"` // empty when the manager does not know it
	Locked      bool      `json:"locked"`  // keypad lock
	Screen      Screen    `json:"screen"`
	Launch      *Progress `json:"launch"` // the launch in progress
	Card        *Card     `json:"card"`   // the lent SD card while the Mac shows it, nil otherwise
}

// Card is the SD card that the Flipper lends to the Mac, while the Mac shows it.
// The page offers to eject it, and to open it in Finder if Finder can show it.
type Card struct {
	Open bool `json:"open"` // Finder can show its files
}

type Info struct {
	Name     string `json:"name"`
	Firmware string `json:"firmware"`
}

type Battery struct {
	Level int    `json:"level"` // percent
	State string `json:"state"` // charging, charged or discharging
}

type Storage struct {
	Total uint64 `json:"total"` // bytes
	Free  uint64 `json:"free"`
}

// App is one .fap file on the SD card.
type App struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Category string `json:"category"`
	// Unavailable says why the app cannot be launched from here. Empty if it can.
	Unavailable string `json:"unavailable"`
	// Hint is shown next to an app that works but has a limit.
	Hint string `json:"hint"`
	// TakesUSB means the connection drops until the app is closed on the Flipper.
	TakesUSB bool `json:"takesUSB"`
	// Lends means the app lends the SD card to the Mac. Tab.Lend starts it.
	Lends bool `json:"lends"`
}

type Step string

const (
	StepChecking Step = "checking"
	StepClosing  Step = "closing"
	StepStarting Step = "starting"
)

type Progress struct {
	Path string `json:"path"` // the app's entry in Apps. Names are not unique
	Name string `json:"name"`
	Step Step   `json:"step"`
}

// Message tells the user what happened and what to do next.
type Message struct {
	Code   string `json:"code"`   // stable, for tests and styling
	Text   string `json:"text"`   // what happened
	Next   string `json:"next"`   // what to do
	Detail string `json:"detail"` // technical details; never hardware IDs or addresses
}

// Event is sent to one tab, once, in order.
type Event struct {
	Type    EventType `json:"type"`
	Confirm *Confirm  `json:"confirm,omitempty"` // for EventConfirm
	ID      string    `json:"id,omitempty"`      // for EventConfirmClosed
	Message *Message  `json:"message,omitempty"` // for EventMessage
}

type EventType string

const (
	EventConfirm       EventType = "confirm"        // show the dialog
	EventConfirmClosed EventType = "confirm_closed" // take the dialog away; it no longer applies
	EventMessage       EventType = "message"        // the tab's own action failed
	EventFocusRemote   EventType = "focus_remote"   // the chosen app is open now, or already was
)

// Confirm asks before a launch that closes an app or drops the connection.
type Confirm struct {
	ID       string `json:"id"`       // use once
	Target   string `json:"target"`   // the app to launch
	CloseApp bool   `json:"closeApp"` // an app is open and would be closed
	OpenName string `json:"openName"` // its name; empty when the Flipper does not say
	TakesUSB bool   `json:"takesUSB"` // the target drops the connection
	Lends    bool   `json:"lends"`    // the target lends the SD card: the live screen and the apps stop until the eject
}

// Update is what is new for a tab. A slow tab skips pictures and states, but
// never events.
type Update struct {
	State  *State
	Frame  *session.Frame
	Events []Event
}
