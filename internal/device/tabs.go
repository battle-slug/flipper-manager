package device

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// Service looks after the Flipper for all browser tabs. Run does the work, one
// step at a time, and shows it with update, show, hide, send and ask. Tabs never
// wait for it: they leave what they ask for until Run takes it.
type Service struct {
	host      usb.Host
	wallClock func() time.Time // goes on while the Mac sleeps, as no other clock here does
	// keys sends what the tabs press. Its Start and Pause wait for the Flipper, so
	// mu must not be locked when Run calls them.
	keys *Keys
	// asked holds a value when a tab has asked for something or the number of open
	// tabs has changed.
	asked chan struct{}
	// readings are what the pages want from the SD card. Nothing waits in it.
	readings chan reading
	// usbApp is an app that Run has started and that takes the USB connection. It
	// explains why no Flipper is there. Only Run uses it.
	usbApp App
	// lent is what Run knows of the SD card that the Flipper lends to the Mac. Only
	// Run uses it.
	lent lentCard
	// unheard is true while the Flipper has not answered the last reset of the port.
	// Only Run uses it.
	unheard bool
	// stillClosing says why this program may still hold the port of the last
	// connection. Only Run uses it.
	stillClosing error

	mu      sync.Mutex    // guards the fields below and in every Tab, and is held only briefly
	changed chan struct{} // closed and replaced when there may be something new for a tab
	state   State
	frame   *session.Frame // the newest picture, nil if there is none
	tabs    int            // how many are open
	lastTab Owner

	requests     requests  // not taken yet
	question     *question // waits for its answer, nil if there is none
	lastQuestion int
}

// launch is an app that a tab wants to open.
type launch struct {
	tab *Tab
	app App

	closed     bool // another app was closed for it
	closedName string
	again      bool // it has started over, because another app was open after all
	usbAgreed  bool // a person agreed that the app takes the USB connection
	lend       bool // the app is the SD Card Reader, started with "lend"
	watch      bool // the app is Set My Watch, started with the time
}

// args is what the app gets when it starts. "lend" makes the SD Card Reader lend
// the card at once.
func (l *launch) args() string {
	if l.lend {
		return "lend"
	}
	return ""
}

// hasButton reports whether the page has a button of its own for this launch.
func (l *launch) hasButton() bool { return l.lend || l.watch }

// takesUSB reports whether the app takes the USB connection as soon as it starts.
// An app that lends the card takes it at once only for a lend. Opened from the
// list, the SD Card Reader shows its start screen, and only OK there lends the card.
func (l *launch) takesUSB() bool {
	return l.app.TakesUSB && (l.lend || !l.app.Lends)
}

// progress is what the state shows of a launch.
func (l *launch) progress(step Step) *Progress {
	return &Progress{Path: l.app.Path, Name: l.app.Name, Step: step}
}

// question is a launch that goes on only after a yes from its tab.
type question struct {
	*launch
	Confirm
	// loaderName is the open app's name in the console. OpenName, which people
	// see, can be the same for two apps, because it is cut.
	loaderName string
}

// requests is what tabs have asked for. Whatever does not count is left out.
type requests struct {
	launch  *launch   // the state shows it already
	yes     *question // the one that this launch was waiting for, nil for a new launch
	refresh bool
	open    *Tab // wants to see the lent card in Finder
	eject   *Tab // wants it ejected
}

// New returns a service that has not started yet.
func New(host usb.Host) *Service {
	return &Service{
		host:      host,
		wallClock: func() time.Time { return time.Now().Round(0) },
		keys:      NewKeys(),
		asked:     make(chan struct{}, 1),
		readings:  make(chan reading),
		changed:   make(chan struct{}),
		state:     State{Phase: Searching, Screen: ScreenOff},
	}
}

// tabCount returns how many tabs are open.
func (s *Service) tabCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tabs
}

// phase returns where the manager is with the connection.
func (s *Service) phase() Phase {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Phase
}

// take returns what tabs have asked for since the last call.
//
// When a connection ends, change the state first and then take what is left.
// Nothing that needs a connection counts after that change, so no launch is
// forgotten and then started after the next connection.
func (s *Service) take() requests {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.requests
	s.requests = requests{}
	return taken
}

// update changes the state. Tabs get the new one if anything really changed.
func (s *Service) update(change func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.state)
	s.wake()
}

// show gives every tab a new picture.
func (s *Service) show(frame session.Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frame = &frame
	s.wake()
}

// hide takes the picture away, so that no tab gets an old one.
func (s *Service) hide() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frame = nil
}

// send gives an event to one tab. If the tab is closed, nobody gets it.
func (s *Service) send(t *Tab, event Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sendLocked(t, event)
}

// ask asks the tab of a launch whether to go on, and lets others launch in the
// meantime. A yes comes with take. If the tab is closed, the launch ends.
// loaderName is the open app's name in the console.
func (s *Service) ask(l *launch, closeApp bool, loaderName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Launch = nil
	s.wake()
	if l.tab.closed {
		return
	}
	s.lastQuestion++
	s.question = &question{launch: l, loaderName: loaderName, Confirm: Confirm{
		ID:       strconv.Itoa(s.lastQuestion),
		Target:   l.app.Name,
		CloseApp: closeApp,
		OpenName: short(shownName(loaderName)),
		TakesUSB: l.takesUSB(),
		Lends:    l.lend,
	}}
	s.sendLocked(l.tab, Event{Type: EventConfirm, Confirm: copyOf(&s.question.Confirm)})
}

// withdraw takes the question back, if there is one.
func (s *Service) withdraw() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.withdrawLocked()
}

// The methods below need s.mu to be locked.

func (s *Service) sendLocked(t *Tab, event Event) {
	t.events = append(t.events, event)
	s.wake()
}

func (s *Service) withdrawLocked() {
	if q := s.question; q != nil {
		s.question = nil
		s.sendLocked(q.tab, Event{Type: EventConfirmClosed, ID: q.ID})
	}
}

// wake lets waiting tabs look for something new.
func (s *Service) wake() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// signal lets Run look at what tabs have asked for. One value in the channel is
// enough for several requests.
func (s *Service) signal() {
	select {
	case s.asked <- struct{}{}:
	default:
	}
}

// Tab is one browser tab. Only Next waits.
type Tab struct {
	service *Service
	owner   Owner // of the keys it holds

	closed bool
	state  *State         // the last one it got
	frame  *session.Frame // the last one it got
	events []Event        // it has yet to get them
}

// Open adds a browser tab. The caller must Close it.
func (s *Service) Open() *Tab {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tabs++
	s.lastTab++
	s.signal()
	return &Tab{service: s, owner: s.lastTab}
}

// Close lets go of the tab's keys, drops its question and ends Next. A launch
// that is under way goes on. Calling Close again does no harm.
func (t *Tab) Close() {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	s.tabs--
	s.keys.ReleaseOwner(t.owner)
	if s.question != nil && s.question.tab == t {
		s.question = nil
	}
	s.wake()
	s.signal()
}

// Next waits until something is new for this tab and returns it. The first call
// returns at once with the state, and with the newest picture if there is one. A
// slow tab misses states and pictures in between, but no events. While the screen
// is off, there are no pictures.
//
// Next returns an error when ctx is cancelled or the tab is closed.
func (t *Tab) Next(ctx context.Context) (Update, error) {
	for ctx.Err() == nil {
		update, changed, err := t.news()
		if err != nil || update.State != nil || update.Frame != nil || update.Events != nil {
			return update, err
		}
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
	return Update{}, ctx.Err()
}

// news returns what the tab has yet to get, and a channel that is closed when
// there may be more.
func (t *Tab) news() (update Update, changed <-chan struct{}, err error) {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.closed {
		return Update{}, nil, errors.New("device: the tab is closed")
	}
	if state := s.state.clone(); !reflect.DeepEqual(state, t.state) {
		t.state = state
		update.State = state
	}
	if t.frame != s.frame && s.state.Screen != ScreenOff {
		t.frame = s.frame
		update.Frame = copyOf(s.frame)
	}
	update.Events, t.events = t.events, nil
	return update, s.changed, nil
}

// Key presses or releases a button. A closed tab can't press any, because nobody
// would release it.
func (t *Tab) Key(key flipperpb.InputKey, down bool) {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case !down:
		s.keys.Up(t.owner, key)
	case !t.closed:
		s.keys.Down(t.owner, key)
		// The key may close the app, or open another one sooner than the next check.
		if s.state.AppName != "" {
			s.state.AppName = ""
			s.wake()
		}
	}
}

// ReleaseKeys lets go of every button that this tab holds.
func (t *Tab) ReleaseKeys() { t.service.keys.ReleaseOwner(t.owner) }

// Launch opens an app from the list, unless it is unavailable or another launch
// is under way. It withdraws a question that waits for its answer. Set My Watch
// gets the time, as from SetWatch.
func (t *Tab) Launch(path string) {
	t.start(func(app App) bool { return app.Path == path && app.Unavailable == "" }, false)
}

// Lend lends the SD card to the Mac: after a yes from this tab, the SD Card Reader
// from the list starts with "lend". Otherwise it is a launch like the others.
func (t *Tab) Lend() { t.start(func(app App) bool { return app.Lends }, true) }

// SetWatch sets the Flipper's clock to the Mac's time and starts Set My Watch with
// it. The app need not be in the list: if it is missing, a message says how to
// install it. Otherwise it is a launch like the others.
func (t *Tab) SetWatch() {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Phase == Ready {
		t.startLocked(&launch{app: App{Path: appsFolder + "/" + watchFile, Name: knownApps[watchFile].Name}, watch: true})
	}
}

// start launches the first app in the list that fits, if there is one.
func (t *Tab) start(fits func(App) bool, lend bool) {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.state.Apps, fits); i >= 0 {
		app := s.state.Apps[i]
		t.startLocked(&launch{app: app, lend: lend, watch: app.Path == appsFolder+"/"+watchFile})
	}
}

// startLocked asks for a launch, unless the tab is closed or another launch is
// under way. It withdraws a question that waits for its answer.
func (t *Tab) startLocked(l *launch) {
	s := t.service
	if t.closed || s.state.Launch != nil {
		return
	}
	s.withdrawLocked()
	l.tab = t
	s.requests.launch = l
	s.state.Launch = l.progress(StepChecking)
	s.wake()
	s.signal()
}

// OpenCard shows the lent SD card's files in Finder, while the state offers that.
func (t *Tab) OpenCard() {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if !t.closed && s.state.Card != nil && s.state.Card.Open {
		s.requests.open = t
		s.signal()
	}
}

// EjectCard ejects the lent SD card, so that the Flipper takes it back, while the
// state shows the card.
func (t *Tab) EjectCard() {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if !t.closed && s.state.Card != nil {
		s.requests.eject = t
		s.signal()
	}
}

// Answer answers the question with this ID. It counts only once, and only from
// the tab that was asked.
func (t *Tab) Answer(id string, accept bool) {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.question
	if q == nil || q.tab != t || q.ID != id || s.state.Phase != Ready {
		return
	}
	s.question = nil
	if !accept {
		return
	}
	step := StepChecking
	if q.CloseApp {
		step = StepClosing
	}
	s.requests.launch, s.requests.yes = q.launch, q
	s.state.Launch = q.progress(step)
	s.wake()
	s.signal()
}

// Retry looks for the Flipper again after its firmware was too old. The state
// keeps the problem until Run knows more.
func (t *Tab) Retry() {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if !t.closed && s.state.Phase == UpdateNeeded {
		s.state = *notReady(Searching, s.state.Problem)
		s.wake()
		s.signal()
	}
}

// RefreshApps reads the list of apps again.
func (t *Tab) RefreshApps() {
	s := t.service
	s.mu.Lock()
	defer s.mu.Unlock()
	if !t.closed && s.state.Phase == Ready {
		s.requests.refresh = true
		s.signal()
	}
}

// clone returns a copy that shares nothing with the original. Its Apps are never
// nil.
func (s State) clone() *State {
	s.Problem = copyOf(s.Problem)
	s.Note = copyOf(s.Note)
	s.Device = copyOf(s.Device)
	s.Battery = copyOf(s.Battery)
	s.Storage = copyOf(s.Storage)
	s.Apps = append([]App{}, s.Apps...)
	s.AppsProblem = copyOf(s.AppsProblem)
	s.Launch = copyOf(s.Launch)
	return &s
}

func copyOf[T any](p *T) *T {
	if p == nil {
		return nil
	}
	c := *p
	return &c
}
