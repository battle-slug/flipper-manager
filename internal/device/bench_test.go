package device_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	"flippermanager/internal/device"
	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// bench is a running service with a made-up Flipper. Tests look at it as a
// browser tab does, and at what the Flipper noticed.
type bench struct {
	t       *testing.T
	flipper *fakeflipper.Flipper
	mac     *mac
	service *device.Service
	cancel  func() // ends Run
	ended   chan struct{}
	endedAt time.Time // when Run returned
	stop    func()    // ends Run and waits for it

	zone       *time.Location // of the Mac
	slept      atomic.Int64   // how long the Mac has slept, in nanoseconds
	mayRestart bool           // people may do so much at once that a busy Flipper restarts
}

// start runs a service in a synctest bubble until the test ends.
func start(t *testing.T) *bench { return startAt(t, time.Now().UTC()) }

// startAt is start on a Mac whose clock on the wall shows this time, in its zone.
func startAt(t *testing.T, now time.Time) *bench {
	b := &bench{t: t, flipper: fakeflipper.New(), zone: now.Location()}
	b.slept.Store(int64(time.Until(now)))
	b.mac = &mac{Host: b.flipper.Host(), t: t, flipper: b.flipper, agreed: noAgreement}
	b.run()
	t.Cleanup(func() {
		b.stop()
		if b.flipper.Crashed() && !b.mayRestart {
			t.Error("the Flipper had to restart, because DTR changed too often while it was busy")
		}
	})
	return b
}

// run starts a service with the bench's Flipper and Mac.
func (b *bench) run() {
	b.service = device.New(b.mac)
	b.service.SetWallClock(b.wallClock)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	b.cancel, b.ended = cancel, ended
	go func() {
		defer close(ended)
		b.service.Run(ctx)
		b.endedAt = time.Now()
	}()
	b.stop = func() {
		cancel()
		<-ended
		synctest.Wait()
	}
}

func (b *bench) wallClock() time.Time {
	return time.Now().Round(0).Add(time.Duration(b.slept.Load())).In(b.zone)
}

// restart stops the service and starts another one with the same Flipper and Mac,
// as people do with the manager. Tabs of the first one get nothing more.
func (b *bench) restart() {
	b.stop()
	b.run()
}

// ready starts a service and returns a tab whose app list is there.
func ready(t *testing.T) (*bench, *viewer) {
	t.Helper()
	b := start(t)
	tab := b.open()
	b.wait(time.Second)
	tab.mustBeReady()
	return b, tab
}

// sleep lets the Mac sleep. Only the clock on the wall goes on meanwhile.
func (b *bench) sleep(d time.Duration) {
	b.slept.Add(int64(d))
	b.mac.news(false)
}

// wait lets time pass, and then everything that happens at that moment.
func (b *bench) wait(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// onRequest sets what happens just before the Flipper gets a request.
func (b *bench) onRequest(do func(*flipperpb.Main)) {
	b.mac.mu.Lock()
	defer b.mac.mu.Unlock()
	b.mac.onRequest = do
}

// atCommand does something just before the Flipper gets this console command for
// the n-th time from now on, beginning with 1.
func (b *bench) atCommand(command string, n int, do func()) {
	b.mac.mu.Lock()
	defer b.mac.mu.Unlock()
	b.mac.onCommand = func(got string) {
		if got == command {
			if n--; n == 0 {
				do()
			}
		}
	}
}

// hangAt makes the Flipper hang when the first request of this kind comes, and
// for a little longer than the 5 seconds that the manager waits for the answer.
func (b *bench) hangAt(isKind func(*flipperpb.Main) bool) {
	var once sync.Once
	b.onRequest(func(request *flipperpb.Main) {
		if isKind(request) {
			once.Do(func() {
				b.flipper.SetSilent(true)
				time.AfterFunc(5100*time.Millisecond, func() { b.flipper.SetSilent(false) })
			})
		}
	})
}

// rewrite changes what the Flipper sends after this console command, before the
// manager reads it. The change must keep the length.
func (b *bench) rewrite(command string, change func(sent []byte)) {
	b.mac.mu.Lock()
	defer b.mac.mu.Unlock()
	b.mac.rewriteAfter, b.mac.rewrite = command, change
}

// lowerCase makes the Flipper's words unknown to the manager.
func lowerCase(sent []byte) { copy(sent, bytes.ToLower(sent)) }

// atCall runs a test in which something happens just before a call on the port.
func atCall(t *testing.T, n int, happens func(*fakeflipper.Flipper), test func(b *bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := start(t)
		b.mac.onCall = map[int]func(){n: func() { happens(b.flipper) }}
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("this happened at call %d on the port", n)
			}
		})
		test(b)
	})
}

// mustHaveStarted checks which apps the manager asked the Flipper to start.
func (b *bench) mustHaveStarted(want ...string) {
	b.t.Helper()
	if got := b.flipper.Started(); !slices.Equal(got, want) {
		b.t.Errorf("the manager started %q, want %q", got, want)
	}
}

// mac is the made-up Flipper's Host with faults that it cannot have by itself. It
// also looks at all that the manager does with the port, and checks the rules that
// must hold in every test.
type mac struct {
	usb.Host
	t       *testing.T
	flipper *fakeflipper.Flipper

	mu sync.Mutex
	faults
	calls     int                   // on the port so far, with those that opened it
	onCall    map[int]func()        // what happens just before a call, by its number from 0
	onRequest func(*flipperpb.Main) // what happens just before the Flipper gets a request
	onCommand func(string)          // what happens just before the Flipper gets a console command
	agreed    string                // the open app that a person agreed to close, or noAgreement
	wanted    string                // the path of the app that a person wants to launch
	wantName  string                // its name in the list
	wantArgs  string                // its argument: "lend" for a lend
	usbAgreed bool                  // a person agreed to lose the USB connection to it
	unheard   bool                  // the port was reset, and the Flipper has sent nothing since
	unchanged bool                  // the port was opened, and nothing has happened since
	openedIt  bool                  // the console has typed loader open, and the session hasn't come back since

	rewriteAfter string       // a console command
	rewrite      func([]byte) // changes what the Flipper sends after it

	repeatable bool // the same happens again with the same seed

	lastCard  *usb.Card // what the last look for the lent card found
	cardNames []string  // every volume name and mount point that a look found

	drips    atomic.Bool // the Flipper takes one byte every 2.9 seconds
	trickles atomic.Bool // the Flipper sends 64 bytes every 20 milliseconds
}

const noAgreement = "\x00"

// faults are set before a tab is open, or with change.
type faults struct {
	openError     error // what opening the port returns
	closeError    error // what closing it returns
	findError     error // what each of the checks returns
	holdersError  error
	qFlipperError error
	onHolders     func() // what happens while the Mac lists other programs
	holdersHang   bool   // the check answers only when its context ends
	qFlipperHangs bool
	secondFlipper bool   // the Mac finds another one after the first, and another program uses it
	onEject       func() // what happens while the Mac ejects the lent card
	afterEject    func() // what happens right after it ejected the card
	ejectError    error  // what ejecting it returns
	ejectHangs    bool   // the eject answers only when its context ends
	finderError   error  // what showing the lent card in Finder returns
	finderHangs   bool   // that answers only when its context ends
	cardError     error  // what looking for it returns
	cardHangs     bool
}

// otherFlipper is the second Flipper with secondFlipper.
var otherFlipper = usb.Port{Path: "/dev/cu.usbmodemflip_Testname2", Name: "Testname"}

func (m *mac) change(faults faults) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.faults = faults
}

func (m *mac) now() faults {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.faults
}

// call counts a call on the port.
func (m *mac) call() {
	m.mu.Lock()
	happens := m.onCall[m.calls]
	m.calls++
	m.mu.Unlock()
	if happens != nil {
		happens()
	}
}

// callCount returns how many calls there were on the port so far.
func (m *mac) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func (m *mac) Find(ctx context.Context) ([]usb.Port, error) {
	if err := m.now().findError; err != nil {
		return nil, err
	}
	ports, err := m.Host.Find(ctx)
	if len(ports) == 0 {
		m.news(false)
	}
	if m.now().secondFlipper {
		ports = append(ports, otherFlipper)
	}
	return ports, err
}

func (m *mac) Holders(ctx context.Context, p usb.Port) ([]usb.Holder, error) {
	now := m.now()
	if now.onHolders != nil {
		now.onHolders()
	}
	if now.holdersHang {
		<-ctx.Done()
	}
	if now.holdersError != nil {
		return nil, now.holdersError
	}
	if p == otherFlipper {
		return []usb.Holder{{PID: 2, Name: "Some Program"}}, nil
	}
	return m.Host.Holders(ctx, p)
}

func (m *mac) QFlipperRunning(ctx context.Context) (bool, error) {
	now := m.now()
	if now.qFlipperHangs {
		<-ctx.Done()
	}
	if now.qFlipperError != nil {
		return false, now.qFlipperError
	}
	running, err := m.Host.QFlipperRunning(ctx)
	if running {
		m.news(false)
	}
	return running, err
}

func (m *mac) LentCard(ctx context.Context) (*usb.Card, error) {
	now := m.now()
	if now.cardHangs {
		<-ctx.Done()
	}
	if now.cardError != nil {
		return nil, now.cardError
	}
	card, err := m.Host.LentCard(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastCard = card
	if card != nil {
		for _, name := range []string{card.Volume, card.MountPoint} {
			if name != "" && !slices.Contains(m.cardNames, name) {
				m.cardNames = append(m.cardNames, name)
			}
		}
	}
	return card, err
}

// checkCard checks that the manager opens or ejects only the card that its last
// look found, as it launches only listed apps.
func (m *mac) checkCard(card usb.Card) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lastCard == nil || *m.lastCard != card {
		m.t.Errorf("the manager used the card %+v, but its last look found %+v", card, m.lastCard)
	}
}

func (m *mac) OpenCard(ctx context.Context, card usb.Card) error {
	m.checkCard(card)
	now := m.now()
	if now.finderHangs {
		<-ctx.Done()
		return ctx.Err()
	}
	if now.finderError != nil {
		return now.finderError
	}
	return m.Host.OpenCard(ctx, card)
}

func (m *mac) EjectCard(ctx context.Context, card usb.Card) error {
	m.checkCard(card)
	now := m.now()
	if now.onEject != nil {
		now.onEject()
	}
	if now.ejectHangs {
		<-ctx.Done()
		return ctx.Err()
	}
	if now.ejectError != nil {
		return now.ejectError
	}
	err := m.Host.EjectCard(ctx, card)
	if err == nil && now.afterEject != nil {
		now.afterEject()
	}
	return err
}

func (m *mac) Open(p usb.Port) (usb.Conn, error) {
	m.call()
	if running, _ := m.Host.QFlipperRunning(context.Background()); running {
		m.t.Error("the manager opened the port while qFlipper was running")
	}
	if holders, _ := m.Host.Holders(context.Background(), p); len(holders) > 0 {
		m.t.Errorf("the manager opened the port while %s was using it", holders[0].Name)
	}
	if err := m.now().openError; err != nil {
		return nil, err
	}
	conn, err := m.Host.Open(p)
	if err != nil {
		return nil, err
	}
	m.checkOpen()
	return &port{Conn: conn, mac: m, closed: make(chan struct{})}, nil
}

// A Flipper that is busy remembers only a few changes of DTR. One more makes it
// restart, and unsaved work is lost. DTR changes when the port is opened, reset and
// closed, so the manager needs a reason each time.

// checkOpen is called just before the port is opened.
func (m *mac) checkOpen() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unchanged {
		m.t.Error("the manager opens the port again, but nothing has happened since the last time")
	}
	m.unchanged = true
}

// checkReset is called just before a reset of the open port.
func (m *mac) checkReset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unheard {
		m.t.Error("the manager resets the port again, but the Flipper has sent nothing since the last time")
	}
	m.unheard = true
}

// news notes that something has happened to which the manager can react.
func (m *mac) news(fromFlipper bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unchanged = false
	if fromFlipper {
		m.unheard = false
	}
}

// checkClose is called just before an app is closed. A person must have agreed to
// close it, unless it is the app that people want and the console has just tried
// to open it: it may have left too little memory for the session.
func (m *mac) checkClose() {
	m.mu.Lock()
	openedIt, wanted := m.openedIt, m.wantName
	m.mu.Unlock()
	if !openedIt || listed(m.flipper.OpenAppName()) != wanted {
		m.checkAgreement()
	}
}

// listed returns the name in the list for a name from "loader info".
func listed(name string) string {
	if name == "Remote" {
		return "Remote (Bluetooth)"
	}
	return name
}

// checkAgreement checks that a person agreed to close the open app.
func (m *mac) checkAgreement() {
	name := m.flipper.OpenAppName()
	if name == "" {
		return // it has closed by itself
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if agreed := m.agreed; agreed != fmt.Sprintf("%.100s", listed(name)) {
		m.t.Errorf("the manager closes %q, but a person agreed to %q", name, agreed)
	}
	m.agreed = noAgreement // it counts only once
}

// port is an open port. It looks at all that the manager does with it, and
// checks rules that must hold in every test.
type port struct {
	usb.Conn
	mac *mac

	closed  chan struct{}
	closing sync.Once

	mu       sync.Mutex
	command  string // the last one in the console, if nothing has come for the session since
	greeting []byte // what a new console has sent, until its first prompt
	greeted  bool
	left     int  // how much of the last message the Flipper has not taken yet
	writing  bool // a write has not returned, or it failed
	gone     bool // the cable was pulled
	pressed  []flipperpb.InputKey
}

// noteFailure notes that the port has failed. Unless the manager has closed it,
// the cable was pulled.
func (p *port) noteFailure() {
	select {
	case <-p.closed:
	default:
		p.mac.news(false)
	}
}

func (p *port) Read(b []byte) (int, error) {
	p.mac.call()
	if p.mac.trickles.Load() {
		time.Sleep(20 * time.Millisecond)
	}
	n, err := p.Conn.Read(b)
	if err == nil {
		p.mac.news(true)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.mac.mu.Lock()
		if p.mac.rewrite != nil && p.command == p.mac.rewriteAfter {
			p.mac.rewrite(b[:n])
		}
		p.mac.mu.Unlock()
		if !p.greeted {
			p.greeting = append(p.greeting, b[:n]...)
			p.greeted = bytes.HasSuffix(p.greeting, []byte(">: "))
		}
	} else {
		p.noteFailure()
		p.mu.Lock()
		defer p.mu.Unlock()
		p.gone = true
	}
	return n, err
}

func (p *port) Write(b []byte) (int, error) {
	p.mac.call()
	p.mu.Lock()
	if p.left == 0 {
		p.look(b)
	}
	p.writing = true
	p.mu.Unlock()
	all := len(b)
	if p.mac.drips.Load() {
		b = b[:1]
		select {
		case <-time.After(2900 * time.Millisecond):
		case <-p.closed:
		}
	}
	n, err := p.Conn.Write(b)
	if p.mac.repeatable && string(b) == "loader close\r" {
		time.Sleep(time.Millisecond) // otherwise chance decides whether the next look still finds the app
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.left = all - n
		p.writing = p.left > 0
	}
	return n, err
}

// look deals with a whole message for the session or the console.
func (p *port) look(message []byte) {
	p.mac.mu.Lock()
	onRequest, onCommand, wanted, wantArgs, usbAgreed := p.mac.onRequest, p.mac.onCommand, p.mac.wanted, p.mac.wantArgs, p.mac.usbAgreed
	p.mac.mu.Unlock()
	request := new(flipperpb.Main)
	if err := protodelim.UnmarshalFrom(bytes.NewReader(message), request); err != nil {
		command := strings.TrimSpace(string(message))
		p.command = command
		if onCommand != nil {
			onCommand(command)
		}
		if command == "loader close" {
			p.mac.checkClose()
		}
		if path, ok := strings.CutPrefix(command, "loader open "); ok {
			p.mac.checkLoaderOpen(path, wanted)
		}
		p.mac.mu.Lock()
		p.mac.openedIt = p.mac.openedIt && command != "start_rpc_session" || strings.HasPrefix(command, "loader open ")
		p.mac.mu.Unlock()
		return
	}
	p.command = ""
	if event := request.GetGuiSendInputEventRequest(); event != nil {
		p.pressed = slices.DeleteFunc(p.pressed, func(key flipperpb.InputKey) bool { return key == event.Key })
		if event.Type != flipperpb.InputType_RELEASE {
			p.pressed = append(p.pressed, event.Key)
		}
	}
	if start := request.GetAppStartRequest(); start != nil {
		if start.Name != wanted || start.Args != wantArgs {
			p.mac.t.Errorf("the manager starts %q with %q, but people want %q with %q", start.Name, start.Args, wanted, wantArgs)
		}
		// Without "lend" the reader shows its start screen, and only OK there takes
		// the USB connection.
		if (start.Name == remoteUSBPath || (start.Name == readerPath && start.Args == "lend")) && !usbAgreed {
			p.mac.t.Error("the manager starts an app that takes the USB connection, but nobody agreed to that")
		}
	}
	if onRequest != nil {
		onRequest(request)
	}
}

// checkLoaderOpen checks that the console opens only the app that people want, and
// never one that takes the USB connection, which would end the console.
func (m *mac) checkLoaderOpen(path, wanted string) {
	if path != `"`+wanted+`"` {
		m.t.Errorf("the manager opens %s in the console, but people want %q", path, wanted)
	}
	if path == `"`+remoteUSBPath+`"` {
		m.t.Error("the manager opens an app that takes the USB connection in the console")
	}
}

func (p *port) SetDTR(ready bool) error {
	p.mac.call()
	if !ready {
		p.release()
		p.checkGreeting()
		p.mac.checkReset()
	}
	err := p.Conn.SetDTR(ready)
	if err != nil {
		p.noteFailure()
	}
	return err
}

// checkGreeting checks that a greeting is heard out before a reset. If it is cut
// off, the Flipper goes on with it for 4 seconds before it starts the next console.
func (p *port) checkGreeting() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.greeted && len(p.greeting) > 0 {
		p.mac.t.Error("the manager resets the port in the middle of a greeting")
	}
	p.greeting, p.greeted = nil, false
}

func (p *port) Close() error {
	p.release()
	p.closing.Do(func() { close(p.closed) })
	return cmp.Or(p.Conn.Close(), p.mac.now().closeError)
}

// release checks that all keys were let go before a session ends. That is
// impossible once the Flipper takes no input, is gone or has ended the session.
func (p *port) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pressed) > 0 && !p.writing && !p.gone && len(p.mac.flipper.HeldKeys()) > 0 {
		p.mac.t.Errorf("the session ended with %v pressed", p.pressed)
	}
	p.pressed = nil
}

// viewer is a browser tab that reads everything at once.
type viewer struct {
	*device.Tab
	b    *bench
	t    *testing.T
	mu   sync.Mutex
	seen seen
}

// seen is what a tab got.
type seen struct {
	state   device.State   // the newest one
	states  []timedState   // all since the last call of mustPassThrough
	picture *session.Frame // the newest one, nil while the screen is off
	events  []device.Event // all since the last call of mustGet

	question     *device.Confirm // waits for an answer
	begun, ended int             // how many launches of this tab there were
	cardAsks     int             // how often it asked to open or eject the lent card
	cardAnswers  int             // how many messages it got about that
}

type timedState struct {
	device.State
	at time.Time
}

// open opens a browser tab until the test ends.
func (b *bench) open() *viewer {
	v := &viewer{Tab: b.service.Open(), b: b, t: b.t}
	b.t.Cleanup(v.Close)
	go v.read()
	return v
}

func (v *viewer) read() {
	for {
		update, err := v.Next(context.Background())
		if err != nil {
			return // the tab is closed
		}
		v.mu.Lock()
		if update.State != nil {
			v.seen.state = *update.State
			v.seen.states = append(v.seen.states, timedState{*update.State, time.Now()})
			v.checkState()
		}
		if v.seen.state.Screen == device.ScreenOff {
			v.seen.picture = nil
			if update.Frame != nil {
				v.t.Error("the tab got a picture while the screen was off")
			}
		} else if update.Frame != nil {
			v.seen.picture = update.Frame
		}
		v.seen.events = append(v.seen.events, update.Events...)
		for _, event := range update.Events {
			v.checkEvent(event)
		}
		v.checkPrivate(update)
		v.mu.Unlock()
	}
}

// checkState checks that the newest state does not contradict itself.
func (v *viewer) checkState() {
	state := v.seen.state
	want := device.State{Phase: state.Phase, Problem: state.Problem, Apps: []device.App{}, Screen: device.ScreenOff}
	switch state.Phase {
	case device.Ready:
		if state.Problem != nil || state.Device == nil || state.Screen == device.ScreenOff || state.Apps == nil {
			v.t.Errorf("the tab is ready, but shows\n\t%s", stateText(state))
		}
		return
	case device.UpdateNeeded:
		want.Device = state.Device
	case device.Lent: // only then can the Mac show the card
		want.Card = state.Card
	}
	if !reflect.DeepEqual(state, want) {
		v.t.Errorf("the tab is not ready, but shows\n\t%s", stateText(state))
	}
}

// checkEvent checks that an event belongs to a launch of this tab. One launch can
// have several questions, but it ends only once.
func (v *viewer) checkEvent(event device.Event) {
	if event.Type == device.EventMessage && slices.Contains([]string{"eject_refused", "open_failed"}, event.Message.Code) {
		if v.seen.cardAnswers++; v.seen.cardAnswers > v.seen.cardAsks {
			v.t.Errorf("the tab got %s, but asked only %d times to open or eject the card", event.Message.Code, v.seen.cardAsks)
		}
		return
	}
	switch event.Type {
	case device.EventConfirm:
		v.seen.question = event.Confirm
	case device.EventConfirmClosed:
		if v.seen.question == nil || v.seen.question.ID != event.ID {
			v.t.Errorf("question %s was taken back, but the tab shows %+v", event.ID, v.seen.question)
		}
		v.seen.question = nil
		v.seen.ended++
	default:
		v.seen.ended++
	}
	if v.seen.ended > v.seen.begun || event.Type == device.EventConfirm && v.seen.ended == v.seen.begun {
		v.t.Errorf("the tab got %s, but began only %d launches, and %d have ended", event.Type, v.seen.begun, v.seen.ended)
	}
}

// checkPrivate checks that the lent card's name and folder, as the Mac showed
// them, appear only in the text that says where the card is. Everything else in
// states and events, details included, can end up in bug reports (SR12). A name
// is looked for by its first 20 characters, so that one cut short is found too.
func (v *viewer) checkPrivate(update device.Update) {
	state := update.State
	if state != nil && state.Problem != nil && state.Problem.Code == "in_finder" {
		where, problem := *state, *state.Problem
		problem.Text = ""
		where.Problem = &problem
		state = &where
	}
	text := plainJSON([]any{state, update.Events})
	v.b.mac.mu.Lock()
	names := slices.Clone(v.b.mac.cardNames)
	v.b.mac.mu.Unlock()
	for _, name := range names {
		start := []rune(name)[:min(len([]rune(name)), 20)]
		if quoted := plainJSON(string(start)); strings.Contains(text, quoted[1:len(quoted)-1]) {
			v.t.Errorf("the card's name or folder %q shows outside the text that says where the card is:\n\t%s", name, text)
		}
	}
}

// plainJSON returns v as JSON, with <, > and & as they are.
func plainJSON(v any) string {
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(v) // states and events always can be
	return strings.TrimSuffix(text.String(), "\n")
}

// Launch notes which app may be started now. It works out by itself whether the
// click counts, so call it when nothing else is going on.
func (v *viewer) Launch(path string) {
	v.mu.Lock()
	state := v.seen.state
	i := slices.IndexFunc(state.Apps, func(app device.App) bool { return app.Path == path })
	if i >= 0 && state.Apps[i].Unavailable == "" && state.Launch == nil {
		v.seen.begun++
		v.b.mac.mu.Lock()
		v.b.mac.wanted, v.b.mac.wantName, v.b.mac.wantArgs, v.b.mac.usbAgreed = path, state.Apps[i].Name, "", false
		v.b.mac.mu.Unlock()
	}
	v.mu.Unlock()
	v.Tab.Launch(path)
}

// Lend notes that the SD Card Reader may be started with "lend" now, as Launch
// does for other apps.
func (v *viewer) Lend() {
	v.mu.Lock()
	state := v.seen.state
	i := slices.IndexFunc(state.Apps, func(app device.App) bool { return app.Lends })
	if i >= 0 && state.Launch == nil {
		v.seen.begun++
		v.b.mac.mu.Lock()
		v.b.mac.wanted, v.b.mac.wantName, v.b.mac.wantArgs, v.b.mac.usbAgreed = state.Apps[i].Path, state.Apps[i].Name, "lend", false
		v.b.mac.mu.Unlock()
	}
	v.mu.Unlock()
	v.Tab.Lend()
}

// SetWatch presses the button that starts Set My Watch with these arguments.
func (v *viewer) SetWatch(args string) {
	v.wantWatch(args)
	v.Tab.SetWatch()
}

// wantWatch notes that Set My Watch may be started with these arguments now, as
// Launch does for other apps. The app need not be in the list.
func (v *viewer) wantWatch(args string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if state := v.seen.state; state.Phase == device.Ready && state.Launch == nil {
		v.seen.begun++
		v.b.mac.mu.Lock()
		v.b.mac.wanted, v.b.mac.wantName, v.b.mac.wantArgs, v.b.mac.usbAgreed = watchPath, "Set My Watch", args, false
		v.b.mac.mu.Unlock()
	}
}

// OpenCard notes that the tab may hear about the lent card.
func (v *viewer) OpenCard() {
	v.mu.Lock()
	v.seen.cardAsks++
	v.mu.Unlock()
	v.Tab.OpenCard()
}

// EjectCard notes that the tab may hear about the lent card.
func (v *viewer) EjectCard() {
	v.mu.Lock()
	v.seen.cardAsks++
	v.mu.Unlock()
	v.Tab.EjectCard()
}

// Answer notes which app may be closed now.
func (v *viewer) Answer(id string, accept bool) {
	v.mu.Lock()
	if question := v.seen.question; question != nil && question.ID == id {
		v.seen.question = nil
		agreed := noAgreement
		if accept && question.CloseApp {
			agreed = question.OpenName
		}
		if !accept {
			v.seen.ended++
		}
		v.b.mac.mu.Lock()
		v.b.mac.agreed = agreed
		v.b.mac.usbAgreed = accept && question.TakesUSB
		v.b.mac.mu.Unlock()
	}
	v.mu.Unlock()
	v.Tab.Answer(id, accept)
}

// Close closes the tab. If it was the last one, the manager lets go of the port.
func (v *viewer) Close() {
	v.b.mac.news(false)
	v.Tab.Close()
}

// look returns what the tab got so far.
func (v *viewer) look() seen {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.seen
}

// mustShow compares the whole state that the tab shows.
func (v *viewer) mustShow(want device.State) {
	v.t.Helper()
	if want.Apps == nil {
		want.Apps = []device.App{}
	}
	if got := v.look().state; !reflect.DeepEqual(got, want) {
		v.t.Errorf("the tab shows\n\t%s\nwant\n\t%s", stateText(got), stateText(want))
	}
}

func stateText(state device.State) string {
	text, _ := json.Marshal(state)
	return string(text)
}

// mustSee compares the picture that the tab shows.
func (v *viewer) mustSee(want *session.Frame) {
	v.t.Helper()
	if !reflect.DeepEqual(v.look().picture, want) {
		v.t.Error("the tab shows the wrong picture")
	}
}

// recorded returns a picture of the real Flipper's screen.
func recorded(t *testing.T, name string) *session.Frame {
	t.Helper()
	pixels, err := os.ReadFile("../fakeflipper/frames/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return &session.Frame{Pixels: [1024]byte(pixels)}
}

// mustBeReady checks that the manager is connected to a Flipper that shows its
// desktop.
func (v *viewer) mustBeReady() {
	v.t.Helper()
	v.mustBeLive()
	v.mustSee(recorded(v.t, "desktop.bin"))
}

// mustBeLive checks that the manager is connected and shows the Flipper's screen.
func (v *viewer) mustBeLive() {
	v.t.Helper()
	if got := v.look().state; got.Phase != device.Ready || got.Screen != device.ScreenLive || got.Problem != nil {
		v.t.Errorf("the tab shows\n\t%s\nwant it ready and live", stateText(got))
	}
}

func (v *viewer) mustShowScreen(want device.Screen) {
	v.t.Helper()
	if got := v.look().state.Screen; got != want {
		v.t.Errorf("the screen is %s, want %s", got, want)
	}
}

// mustHaveProblem checks that the tab shows this problem and nothing of a Flipper.
func (v *viewer) mustHaveProblem(code string) {
	v.t.Helper()
	got := v.look().state
	if got.Problem == nil || got.Problem.Code != code || got.Device != nil || got.Screen != device.ScreenOff {
		v.t.Errorf("the tab shows\n\t%s\nwant only the problem %s", stateText(got), code)
	}
	v.mustSee(nil)
}

// mustPassThrough compares the phase and the problem of every state that the tab
// got since the last call. It leaves out repetitions, and states that were
// replaced at the same moment, because a tab can miss those.
func (v *viewer) mustPassThrough(want ...string) {
	v.t.Helper()
	v.mu.Lock()
	states := v.seen.states
	v.seen.states = nil
	v.mu.Unlock()
	var got []string
	for i, state := range states {
		if i+1 < len(states) && states[i+1].at.Equal(state.at) {
			continue
		}
		text := string(state.Phase)
		if state.Problem != nil {
			text += " " + state.Problem.Code
		}
		got = append(got, text)
	}
	if got = slices.Compact(got); !slices.Equal(got, want) {
		v.t.Errorf("the tab showed %q, want %q", got, want)
	}
}

// mustHaveApp checks which app is open, as the state shows it.
func (v *viewer) mustHaveApp(open bool, name string) {
	v.t.Helper()
	if got := v.look().state; got.AppOpen != open || got.AppName != name {
		v.t.Errorf("the state shows an open app: %t, name %q, want %t, %q", got.AppOpen, got.AppName, open, name)
	}
}

// mustLaunch checks what the state shows of a launch. Without a step, there must
// be none.
func (v *viewer) mustLaunch(want *device.Progress) {
	v.t.Helper()
	if got := v.look().state.Launch; !reflect.DeepEqual(got, want) {
		v.t.Errorf("the state shows the launch %+v, want %+v", got, want)
	}
}

// mustGet compares the events that the tab got since the last call.
func (v *viewer) mustGet(want ...device.Event) {
	v.t.Helper()
	v.mu.Lock()
	got := v.seen.events
	v.seen.events = nil
	v.mu.Unlock()
	if !reflect.DeepEqual(got, slices.Clip(want)) {
		gotText, _ := json.Marshal(got)
		wantText, _ := json.Marshal(want)
		v.t.Errorf("the tab got the events\n\t%s\nwant\n\t%s", gotText, wantText)
	}
}

var focusRemote = device.Event{Type: device.EventFocusRemote}

// confirm is the question before a launch that closes an app or takes the USB
// connection.
func confirm(question device.Confirm) device.Event {
	return device.Event{Type: device.EventConfirm, Confirm: &question}
}

// message is an event that tells a tab what went wrong.
func message(code, text, next, detail string) device.Event {
	return device.Event{
		Type:    device.EventMessage,
		Message: &device.Message{Code: code, Text: text, Next: next, Detail: detail},
	}
}

// notFound is what a tab shows while the Mac sees no Flipper.
var notFound = device.State{
	Phase: device.Searching,
	Problem: &device.Message{
		Code: "not_found",
		Text: "No Flipper found.",
		Next: "Connect it with a data cable and unlock it. If an app such as Remote (USB) is open on it, close that app.",
	},
	Screen: device.ScreenOff,
}

const (
	nfcPath    = "/ext/apps/NFC/nfc.fap"
	subGHzPath = "/ext/apps/Sub-GHz/subghz.fap"
)

const (
	remoteUSBPath = "/ext/apps/USB/hid_usb.fap"
	readerPath    = "/ext/apps/USB/sd_card_reader.fap"
)

// shippedApps are the apps of firmware 1.5.1 in the order in which people see
// them.
func shippedApps() []device.App {
	const needsUSB = "Needs the USB connection. Use it on the Flipper with the manager stopped."
	return []device.App{
		{Path: "/ext/apps/Bluetooth/hid_ble.fap", Name: "Remote (Bluetooth)", Category: "Bluetooth"},
		{Path: "/ext/apps/Games/snake_game.fap", Name: "Snake Game", Category: "Games"},
		{Path: "/ext/apps/GPIO/gpio.fap", Name: "GPIO", Category: "GPIO", Hint: "Its USB-UART bridge only works with the manager stopped."},
		{Path: "/ext/apps/iButton/ibutton.fap", Name: "iButton", Category: "iButton"},
		{Path: "/ext/apps/Infrared/infrared.fap", Name: "Infrared", Category: "Infrared"},
		{Path: "/ext/apps/NFC/nfc.fap", Name: "NFC", Category: "NFC"},
		{Path: "/ext/apps/RFID/lfrfid.fap", Name: "125 kHz RFID", Category: "RFID"},
		{Path: "/ext/apps/Sub-GHz/subghz.fap", Name: "Sub-GHz", Category: "Sub-GHz"},
		{Path: "/ext/apps/USB/bad_usb.fap", Name: "Bad USB", Category: "USB", Unavailable: needsUSB},
		{Path: "/ext/apps/USB/hid_usb.fap", Name: "Remote (USB)", Category: "USB", Hint: "Disconnects the manager while it is open.", TakesUSB: true},
		{Path: "/ext/apps/USB/u2f.fap", Name: "U2F", Category: "USB", Unavailable: needsUSB},
	}
}
