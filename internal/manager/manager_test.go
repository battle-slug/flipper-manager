package manager

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/fakesignals"

	"github.com/coder/websocket"
)

// madeUpPage stands for the built page.
var madeUpPage = fstest.MapFS{"index.html": {Data: []byte("the page")}}

func TestWrongOptionsShowHelp(t *testing.T) {
	for _, args := range [][]string{
		{"nonsense"},
		{"--help"},
		{"-h"},
		{""},
		{"--port"},
		{"--port", ""},
		{"--port", "x"},
		{"--port", "0"},
		{"--port", "1023"},
		{"--port", "65536"},
		{"--port", "-50000"},
		{"--port", "+50000"},
		{"--port", "50000.0"},
		{"--port", "0xC350"},
		{"--port", " 50000"},
		{"--port", "115536"}, // 50000 after an overflow of 16 bits
		{"--port", "50000", "--port"},
		{"--port", "50000", "nonsense"},
		{"nonsense", "--port", "50000"},
		{"--port=50000"},
		{"-port", "50000"},
		{"--PORT", "50000"},
	} {
		var out strings.Builder
		noBrowser := func(string) error { t.Errorf("%q opened a browser", args); return nil }
		code := Run(soon(t), args, fakeflipper.New().Host(), nil, madeUpPage, noBrowser, &out)
		if code != 2 || !strings.Contains(out.String(), "--port N") || !strings.Contains(out.String(), "1024 to 65535") {
			t.Errorf("%q gave %d and %q, want 2 and a help text", args, code, out.String())
		}
	}
}

// These ports are only chosen here and not used, because a real manager or
// another program may have them.
func TestChoosesThePort(t *testing.T) {
	for _, test := range []struct {
		args []string
		want int
	}{
		{nil, 47800},
		{[]string{"--port", "1024"}, 1024},
		{[]string{"--port", "50000"}, 50000},
		{[]string{"--port", "65535"}, 65535},
	} {
		if port, ok := choosePort(test.args); port != test.want || !ok {
			t.Errorf("%q gave port %d, %v, want %d", test.args, port, ok, test.want)
		}
	}
}

// Until someone builds the page, web/dist holds only .gitkeep.
func TestSaysHowToBuildAMissingPage(t *testing.T) {
	var out strings.Builder
	noBrowser := func(string) error { t.Error("a browser was opened"); return nil }
	unbuilt := fstest.MapFS{".gitkeep": {}}
	code := Run(soon(t), []string{"--port", freePort(t)}, fakeflipper.New().Host(), nil, unbuilt, noBrowser, &out)
	if code != 1 || !strings.Contains(out.String(), "npm run build --prefix web") || strings.Contains(out.String(), "http://") {
		t.Errorf("got %d and %q, want 1 and how to build the page", code, out.String())
	}
}

// soon is for a Run that must return at once. If it runs by mistake, it stops
// after 10 s, and the test fails instead of hanging.
func soon(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// freePort returns a port that nobody uses at the moment.
func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

// output keeps what the program prints.
type output struct {
	mu   sync.Mutex
	text strings.Builder
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.String()
}

// program is a manager that a test has started.
type program struct {
	*output
	stop   context.CancelFunc
	opened chan string // the addresses given to the browser
	ended  chan int    // the exit code
}

// start runs a manager in the background, for a Flipper on which Signal Scanner has
// listened. show plays the Mac that opens the browser.
func start(t *testing.T, port string, page fs.FS, show func(address string) error) *program {
	ctx, stop := context.WithCancel(t.Context())
	p := &program{new(output), stop, make(chan string, 10), make(chan int, 1)}
	openBrowser := func(address string) error { p.opened <- address; return show(address) }
	fake := fakeflipper.New()
	for path, text := range fakesignals.Evening() {
		fake.SetFile(path, text)
	}
	go func() {
		p.ended <- Run(ctx, []string{"--port", port}, fake.Host(), new(fakesignals.Decoder).Find, page, openBrowser, p)
	}()
	return p
}

// browser waits until the program opens the browser and returns the address.
func (p *program) browser(t *testing.T) string {
	t.Helper()
	select {
	case address := <-p.opened:
		return address
	case code := <-p.ended:
		t.Fatalf("the program ended with %d and printed %q", code, p)
	case <-time.After(10 * time.Second):
		t.Fatalf("no browser was opened within 10 s. The program printed %q", p)
	}
	return ""
}

// wait returns what comes next.
func wait[T any](t *testing.T, what string, from <-chan T) T {
	t.Helper()
	select {
	case got := <-from:
		return got
	case <-time.After(10 * time.Second):
		t.Fatalf("waited 10 s in vain for %s", what)
		panic("unreachable")
	}
}

// get asks for an address as a browser does.
func get(t *testing.T, address string) (status int, body string) {
	t.Helper()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	answer, err := client.Get(address)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	defer answer.Body.Close()
	content, err := io.ReadAll(answer.Body)
	if err != nil {
		t.Error(err)
	}
	return answer.StatusCode, string(content)
}

func TestRunsUntilItIsStopped(t *testing.T) {
	port := freePort(t)
	program := start(t, port, madeUpPage, works)
	address := program.browser(t)
	if address != "http://127.0.0.1:"+port {
		t.Errorf("the browser was sent to %s, want port %s on this Mac", address, port)
	}
	if status, body := get(t, address+"/"); status != 200 || body != "the page" {
		t.Errorf("the page is %d %q", status, body)
	}
	if status, body := get(t, address+"/api/identity"); status != 200 || body != `{"app":"flipper-manager"}` {
		t.Errorf("the identity is %d %q", status, body)
	}
	if got := program.String(); !strings.Contains(got, address+"\n") || !strings.Contains(got, "Control-C") || strings.Contains(got, "Stopped") {
		t.Errorf("it printed %q, want the address and how to stop", got)
	}
	program.stop()
	if code := wait(t, "the end", program.ended); code != 0 {
		t.Errorf("the exit code is %d, want 0", code)
	}
	if got := program.String(); !strings.HasSuffix(got, "\nStopped.\n") {
		t.Errorf("it printed %q, want Stopped. at the end", got)
	}
	again, err := net.Listen("tcp4", "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("the port is still in use: %v", err)
	}
	again.Close()
}

// connect opens a WebSocket as the page does.
func connect(t *testing.T, address string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, address+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {address}}})
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// receive returns the next message of the given type that the page gets.
func receive(t *testing.T, conn *websocket.Conn, kind string) (message string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for {
		form, content, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("no message of type %s came: %v", kind, err)
		}
		if form == websocket.MessageText && strings.HasPrefix(string(content), `{"type":"`+kind+`"`) {
			return string(content)
		}
	}
}

func TestThePageSeesTheStateAndTheEnd(t *testing.T) {
	program := start(t, freePort(t), madeUpPage, works)
	page := connect(t, program.browser(t))
	if state := receive(t, page, "state"); !strings.Contains(state, `"phase":`) {
		t.Errorf("the state is %s", state)
	}
	program.stop()
	receive(t, page, "stopping")
	if _, _, err := page.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("after the last message came %v, want the end with status 1001", err)
	}
	if code := wait(t, "the end", program.ended); code != 0 {
		t.Errorf("the exit code is %d, want 0", code)
	}
}

// The recordings come from the SD card of the Flipper, and their devices' names from
// the decoder.
func TestThePageCanAskForTheRecordings(t *testing.T) {
	program := start(t, freePort(t), madeUpPage, works)
	defer program.stop()
	address := program.browser(t)
	page := connect(t, address)
	for !strings.Contains(receive(t, page, "state"), `"phase":"ready"`) {
	}
	status, body := get(t, address+"/api/signals/2026-12-25_104207")
	for _, want := range []string{`"file":"00001"`, `"decoder":"25.12"`} {
		if status != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("got %d with %.300s, want %s in it", status, body, want)
		}
	}
}

func TestGoesOnWithoutABrowser(t *testing.T) {
	program := start(t, freePort(t), madeUpPage, func(string) error { return errors.New("no browser") })
	address := program.browser(t)
	page := connect(t, address)
	receive(t, page, "state") // it runs all the same
	page.CloseNow()
	for end := time.Now().Add(10 * time.Second); !strings.Contains(program.String(), "Open this address in your browser: "+address+"\n"); runtime.Gosched() {
		if time.Now().After(end) {
			t.Fatalf("it printed %q, want what to do", program)
		}
	}
	program.stop()
	if code := wait(t, "the end", program.ended); code != 0 {
		t.Errorf("the exit code is %d, want 0", code)
	}
	// Why the browser didn't open would only be in the way.
	want := "Flipper Manager is running at " + address + "\nPress Control-C to stop it.\nOpen this address in your browser: " + address + "\nStopped.\n"
	if got := program.String(); got != want {
		t.Errorf("it printed %q, want %q", got, want)
	}
}

func TestStopsWhileTheBrowserIsStillOpening(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	program := start(t, freePort(t), madeUpPage, func(string) error { <-hang; return nil })
	page := connect(t, program.browser(t))
	program.stop()
	receive(t, page, "stopping")
	page.Read(t.Context()) // answers the goodbye
	if code := wait(t, "the end", program.ended); code != 0 {
		t.Errorf("the exit code is %d, want 0", code)
	}
}

// Go's server has an answer of its own to this request, which does not look at
// the Host and has none of the protective headers.
func TestLeavesNoRequestToGo(t *testing.T) {
	port := freePort(t)
	program := start(t, port, madeUpPage, works)
	program.browser(t)
	for host, want := range map[string]int{"example.com": 403, "127.0.0.1:" + port: 405} {
		conn, err := net.Dial("tcp4", "127.0.0.1:"+port)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		io.WriteString(conn, "OPTIONS * HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n")
		answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		if answer.StatusCode != want || answer.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("OPTIONS * with Host %s = %d with %v, want %d and the protective headers", host, answer.StatusCode, answer.Header, want)
		}
	}
}

// brokenPage makes the web server fail in the middle of a request.
type brokenPage struct{ fs.FS }

func (b brokenPage) Open(name string) (fs.File, error) {
	if name == "broken" {
		panic("the page is broken")
	}
	return b.FS.Open(name)
}

// What the web server has to say about a failure can contain anything, so it
// must not end up in the Terminal or in a log.
func TestKeepsServerErrorsToItself(t *testing.T) {
	logged := new(output)
	log.SetOutput(logged)
	defer log.SetOutput(os.Stderr)
	program := start(t, freePort(t), brokenPage{madeUpPage}, works)
	address := program.browser(t)
	client := &http.Client{Timeout: 10 * time.Second}
	if answer, err := client.Get(address + "/broken"); err == nil {
		t.Errorf("the broken page gave %v, want the connection closed", answer.Status)
	}
	if status, _ := get(t, address+"/"); status != 200 {
		t.Errorf("after the failure the page is %d, want 200", status)
	}
	program.stop()
	wait(t, "the end", program.ended)
	if got := logged.String() + program.String(); strings.Contains(got, "broken") {
		t.Errorf("this was shown: %s", got)
	}
}

func TestASecondStartOpensThePageOfTheFirst(t *testing.T) {
	port := freePort(t)
	first := start(t, port, madeUpPage, works)
	first.browser(t)
	second := start(t, port, madeUpPage, works)
	if address := second.browser(t); address != "http://127.0.0.1:"+port {
		t.Errorf("the browser was sent to %s", address)
	}
	if code := wait(t, "the end of the second", second.ended); code != 0 {
		t.Errorf("the second start gave %d, want 0", code)
	}
	if got := second.String(); !strings.Contains(got, "already running") || strings.Contains(got, "Stopped") {
		t.Errorf("the second start printed %q", got)
	}
	page := connect(t, "http://127.0.0.1:"+port)
	receive(t, page, "state") // the first goes on
	page.CloseNow()
	first.stop()
	if code := wait(t, "the end of the first", first.ended); code != 0 {
		t.Errorf("the first start gave %d, want 0", code)
	}
}

// occupy lets another program have a port. It gives every connection to serve.
func occupy(t *testing.T, serve func(net.Conn)) (port string) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var serving sync.WaitGroup
	serving.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			serving.Go(func() {
				defer conn.Close()
				serve(conn)
			})
		}
	})
	t.Cleanup(func() {
		listener.Close()
		serving.Wait()
	})
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

// replies answers any request with this text and then does as more says.
func replies(text string, more func(net.Conn)) func(net.Conn) {
	return func(conn net.Conn) {
		http.ReadRequest(bufio.NewReader(conn))
		io.WriteString(conn, text)
		more(conn)
	}
}

func TestLeavesThePortToAnotherProgram(t *testing.T) {
	hangUp := func(net.Conn) {}
	untilGone := func(conn net.Conn) { io.Copy(io.Discard, conn) }
	endlessly := func(text string) func(net.Conn) {
		return func(conn net.Conn) {
			total, text := 0, strings.Repeat(text, 1000)
			for {
				n, err := io.WriteString(conn, text)
				if total += n; err != nil {
					break
				}
			}
			if total > 5<<20 { // the Mac itself takes some of it in advance
				t.Errorf("the manager took %d bytes", total)
			}
		}
	}
	const ok = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\n"
	var followed atomic.Bool
	elsewhere := occupy(t, func(conn net.Conn) {
		followed.Store(true)
		replies(ok+"\r\n"+`{"app":"flipper-manager"}`, hangUp)(conn)
	})
	for name, serve := range map[string]func(net.Conn){
		"another web server":    replies(ok+"\r\n"+`{"app":"something-else"}`, hangUp),
		"a page":                replies(ok+"\r\n<html>flipper-manager</html>", hangUp),
		"not found":             replies("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n", hangUp),
		"contradicts itself":    replies(ok+"\r\n"+`{"app":"flipper-manager","app":1}`, hangUp),
		"a list":                replies(ok+"\r\n"+`["flipper-manager"]`, hangUp),
		"not the web":           replies("SSH-2.0-example\r\n", hangUp),
		"hangs up at once":      hangUp,
		"never answers":         untilGone,
		"stops in the middle":   replies(ok+"\r\n{", untilGone),
		"never ends a line":     replies("HTTP/1.1 200 ", endlessly("O")),
		"never ends the header": replies(ok, endlessly("X-More: yes\r\n")),
		"never ends the text":   replies(ok+"\r\n{\"app\":\"", endlessly("flipper-manager")),
		"answers with too much": replies(ok+"\r\n{"+strings.Repeat(" ", 1024)+`"app":"flipper-manager"}`, hangUp),
		"sends us elsewhere":    replies("HTTP/1.1 302 Found\r\nLocation: http://127.0.0.1:"+elsewhere+"/api/identity\r\nContent-Length: 0\r\n\r\n", hangUp),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			port := occupy(t, serve)
			begin := time.Now()
			program := start(t, port, madeUpPage, works)
			code := wait(t, "the end", program.ended)
			if took := time.Since(begin); took > 3*time.Second {
				t.Errorf("it took %v to find out, want about 1 s at most", took)
			}
			if got := program.String(); code != 1 || !strings.Contains(got, "Another program is using port "+port) || !strings.Contains(got, "--port N") {
				t.Errorf("got %d and %q, want 1 and how to choose another port", code, got)
			}
			if len(program.opened) != 0 {
				t.Error("a browser was opened")
			}
		})
	}
	t.Cleanup(func() {
		if followed.Load() {
			t.Error("the manager followed the other program elsewhere")
		}
	})
}

func TestStopsWhileItAsksTheOtherProgram(t *testing.T) {
	// A busy Mac can make one attempt slow. Without the stop, all of them are.
	for attempt := 1; ; attempt++ {
		asked := make(chan struct{})
		port := occupy(t, func(conn net.Conn) {
			close(asked)
			io.Copy(io.Discard, conn) // never answers
		})
		program := start(t, port, madeUpPage, works)
		wait(t, "the question", asked)
		begin := time.Now()
		program.stop()
		code := wait(t, "the end", program.ended)
		took := time.Since(begin)
		if got := program.String(); code != 0 || got != "Stopped.\n" {
			t.Fatalf("got %d and %q, want 0 and only Stopped.", code, got)
		}
		if took < time.Second/2 {
			return
		}
		if attempt == 5 {
			t.Fatalf("it took %v to stop, want it at once", took)
		}
	}
}

func TestSaysWhyItCannotStart(t *testing.T) {
	port := freePort(t)
	// Go itself opens a few files for the first signal.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP)
	signal.Stop(signals)
	var usual syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &usual); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 0, Max: usual.Max}); err != nil {
		t.Fatal(err)
	}
	program := start(t, port, madeUpPage, works)
	code := wait(t, "the end", program.ended)
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &usual); err != nil {
		t.Fatal(err)
	}
	if got := program.String(); code != 1 || !strings.Contains(got, "could not start") || !strings.Contains(got, "too many open files") || strings.Contains(got, "Another program") {
		t.Errorf("got %d and %q, want 1 and the reason", code, got)
	}
}

// Nobody else on the network may reach the manager.
func TestListensOnlyOnThisMac(t *testing.T) {
	port := freePort(t)
	start(t, port, madeUpPage, works).browser(t)
	got, err := exec.Command("/usr/sbin/lsof", "-nP", "-a", "-p", strconv.Itoa(os.Getpid()), "-iTCP:"+port, "-sTCP:LISTEN", "-Fn").Output()
	_, names, _ := strings.Cut(string(got), "\nf") // the file number and the addresses follow
	if _, names, _ = strings.Cut(names, "\n"); err != nil || names != "n127.0.0.1:"+port+"\n" {
		t.Errorf("it listens at %q, %v, want only port %s of 127.0.0.1", got, err, port)
	}
}

// Neither a program that was stopped nor one that ended by itself.
func TestLeavesNothingRunning(t *testing.T) {
	port := freePort(t)
	first := start(t, port, madeUpPage, works)
	page := connect(t, first.browser(t))
	receive(t, page, "state")
	second := start(t, port, madeUpPage, works)
	wait(t, "the end of the second", second.ended)
	first.stop()
	receive(t, page, "stopping")
	page.Read(t.Context()) // answers the goodbye
	wait(t, "the end of the first", first.ended)

	ours := regexp.MustCompile(`created by (flippermanager/|os/signal\.NotifyContext)\S*`)
	var left []string
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); runtime.Gosched() {
		stacks := make([]byte, 1<<20)
		if left = ours.FindAllString(string(stacks[:runtime.Stack(stacks, true)]), -1); left == nil {
			return
		}
	}
	t.Errorf("still running: %q", left)
}
