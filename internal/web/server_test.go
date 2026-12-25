package web_test

import (
	"bufio"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"flippermanager/internal/web"
)

// madeUpPage stands for the built page.
var madeUpPage = fstest.MapFS{
	"index.html":       {Data: []byte("the page")},
	"assets/index.js":  {Data: []byte("the script")},
	"assets/index.css": {Data: []byte("the style")},
	"assets/icon.svg":  {Data: []byte("the icon")},
	"assets/photo.png": {Data: []byte("\x89PNG\r\n\x1a\n")},
}

// listen serves the made-up page on a free port and returns the port.
func listen(t *testing.T, open func() web.Tab) string {
	t.Helper()
	return listenWith(t, open, madeUpPage)
}

func listenWith(t *testing.T, open func() web.Tab, page fs.FS) string {
	t.Helper()
	return listenAt(t, open, noSignals{}, page)
}

// listenTo serves these signals.
func listenTo(t *testing.T, library web.Signals) string {
	t.Helper()
	return listenAt(t, noTab, library, madeUpPage)
}

func listenAt(t *testing.T, open func() web.Tab, library web.Signals, page fs.FS) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	server := &http.Server{Handler: web.New(open, library, page, port)}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return strconv.Itoa(port)
}

// noTab is for tests in which no page may connect.
func noTab() web.Tab { panic("a tab was opened") }

type answer struct {
	status int
	header http.Header
	body   string
}

// ask sends a request exactly as it is written, except that PORT stands for
// the port of the server.
func ask(t *testing.T, port, request string) answer {
	t.Helper()
	conn, err := net.Dial("tcp4", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, strings.ReplaceAll(request, "PORT", port)); err != nil {
		t.Fatal(err)
	}
	method, _, _ := strings.Cut(request, " ")
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		t.Fatalf("no answer to %q: %v", request, err)
	}
	if response.StatusCode == http.StatusSwitchingProtocols {
		return answer{response.StatusCode, response.Header, ""}
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("the answer to %q broke off: %v", request, err)
	}
	return answer{response.StatusCode, response.Header, string(body)}
}

// get asks for a path as the page itself does.
func get(t *testing.T, port, path string) answer {
	t.Helper()
	return ask(t, port, "GET "+path+" HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nConnection: close\r\n\r\n")
}

func TestServesThePage(t *testing.T) {
	port := listen(t, noTab)
	for path, want := range map[string]string{
		"/":                 "the page",
		"/index.html":       "the page",
		"/assets/index.js":  "the script",
		"/assets/index.css": "the style",
	} {
		if got := get(t, port, path); got.status != 200 || got.body != want {
			t.Errorf("GET %s = %d %q, want 200 %q", path, got.status, got.body, want)
		}
	}
}

// Browsers are told not to guess, and then refuse scripts and styles of the
// wrong type.
func TestNamesTheTypeOfEachFile(t *testing.T) {
	port := listen(t, noTab)
	for path, want := range map[string]string{
		"/":                 "text/html; charset=utf-8",
		"/assets/index.js":  "text/javascript; charset=utf-8",
		"/assets/index.css": "text/css; charset=utf-8",
		"/assets/icon.svg":  "image/svg+xml",
		"/assets/photo.png": "image/png", // of a kind that the page does not have today
	} {
		if got := get(t, port, path).header.Get("Content-Type"); got != want {
			t.Errorf("GET %s has the type %q, want %q", path, got, want)
		}
	}
}

func TestUnknownPathsAreNotFound(t *testing.T) {
	outside := t.TempDir()
	if err := os.MkdirAll(outside+"/page/assets", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"secret.txt":           "a secret",
		"page/index.html":      "the page",
		"page/assets/index.js": "the script",
	} {
		if err := os.WriteFile(outside+"/"+name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	port := listenWith(t, noTab, os.DirFS(outside+"/page"))
	for _, path := range []string{
		"/nothing.html",
		"/api",
		"/api/",
		"/ws/",
		// Folders, whose content is nobody's business.
		"/assets",
		"/assets/",
		"/.",
		// Ways out of the folder of the page.
		"/../secret.txt",
		"/assets/../../secret.txt",
		"/%2e%2e/secret.txt",
		"/..%2fsecret.txt",
		"/%2e%2e%2fsecret.txt",
		"/..%5csecret.txt",
		"//secret.txt",
		"/assets//index.js",
		"/%00",
		"/index.html%00",
		outside + "/secret.txt",
		"/" + outside + "/secret.txt",
	} {
		got := get(t, port, path)
		if got.status != 404 || strings.Contains(got.body, "secret") || strings.Contains(got.body, "index") {
			t.Errorf("GET %s = %d %q, want 404 and nothing about the files", path, got.status, got.body)
		}
	}
	if got := get(t, port, "/assets/index.js"); got.status != 200 || got.body != "the script" {
		t.Errorf("GET /assets/index.js = %d %q, want 200 and the script", got.status, got.body)
	}
}

// A second start of the manager recognises the first one by this answer.
func TestSaysThatItIsAManager(t *testing.T) {
	got := get(t, listen(t, noTab), "/api/identity")
	if got.status != 200 || got.body != `{"app":"flipper-manager"}` {
		t.Errorf("got %d %q", got.status, got.body)
	}
	if kind := got.header.Get("Content-Type"); kind != "application/json" {
		t.Errorf("got the type %q, want application/json", kind)
	}
}

func TestOnlyAnswersGetAndHead(t *testing.T) {
	port := listen(t, noTab)
	for _, path := range []string{"/", "/api/identity", "/ws", "/nothing.html"} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE", "get", "BREW"} {
			got := ask(t, port, method+" "+path+" HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nConnection: close\r\nContent-Length: 2\r\n\r\n{}")
			if allow := got.header.Get("Allow"); got.status != 405 || allow != "GET, HEAD" {
				t.Errorf("%s %s = %d with Allow %q, want 405 with Allow GET, HEAD", method, path, got.status, allow)
			}
		}
	}
	got := ask(t, port, "HEAD / HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nConnection: close\r\n\r\n")
	if kind := got.header.Get("Content-Type"); got.status != 200 || kind != "text/html; charset=utf-8" || got.body != "" {
		t.Errorf("HEAD / = %d %q %q, want 200, text/html and no body", got.status, kind, got.body)
	}
}

// A foreign website can point its own name at this computer. Its requests then
// arrive here, but with that name as the Host.
func TestRefusesOtherHosts(t *testing.T) {
	port := listen(t, noTab)
	for _, host := range []string{
		"example.com",
		"example.com:PORT",
		"127.0.0.1",
		"127.0.0.1:1",
		"127.0.0.1:PORT1",
		"127.0.0.1:0PORT",
		"127.0.0.1:",
		"127.0.0.1.:PORT",
		"127.0.0.1:PORT.example.com",
		"127.0.0.1.example.com:PORT",
		"example.com.127.0.0.1:PORT",
		"127.1:PORT",
		"2130706433:PORT",
		"0.0.0.0:PORT",
		"192.0.2.1:PORT",
		"localhost",
		"localhost:1",
		"localhost.:PORT",
		"LOCALHOST:PORT",
		"Localhost:PORT",
		"sub.localhost:PORT",
		"localhost.example.com:PORT",
		"localhost:PORT.example.com",
		"[::1]:PORT",
		"[::ffff:127.0.0.1]:PORT",
		"127.0.0.1:PORT,localhost:PORT",
		"",
	} {
		for _, path := range []string{"/", "/api/identity", "/ws", "/nothing.html"} {
			got := ask(t, port, "GET "+path+" HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n")
			if got.status != 403 || strings.Contains(got.body, "page") || strings.Contains(got.body, "manager") {
				t.Errorf("GET %s with Host %q = %d %q, want 403", path, host, got.status, got.body)
			}
		}
	}
	for _, host := range []string{"127.0.0.1:PORT", "localhost:PORT"} {
		if got := ask(t, port, "GET / HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n"); got.status != 200 || got.body != "the page" {
			t.Errorf("GET / with Host %q = %d %q, want the page", host, got.status, got.body)
		}
	}
}

// Go's own server refuses these before the manager sees them, so its headers are
// missing. The answers hold nothing.
func TestRefusesUnclearHosts(t *testing.T) {
	port := listen(t, noTab)
	for name, header := range map[string]string{
		"two hosts":           "Host: 127.0.0.1:PORT\r\nHost: example.com\r\n",
		"two hosts, reversed": "Host: example.com\r\nHost: 127.0.0.1:PORT\r\n",
		"the same host twice": "Host: 127.0.0.1:PORT\r\nHost: 127.0.0.1:PORT\r\n",
		"no host":             "",
		"a login":             "Host: user@127.0.0.1:PORT\r\n",
	} {
		got := ask(t, port, "GET / HTTP/1.1\r\n"+header+"Connection: close\r\n\r\n")
		if got.status != 400 || strings.Contains(got.body, "page") {
			t.Errorf("%s: got %d %q, want 400", name, got.status, got.body)
		}
	}
	if got := ask(t, port, "GET / HTTP/1.0\r\n\r\n"); got.status != 403 {
		t.Errorf("HTTP/1.0 without a host: got %d %q, want 403", got.status, got.body)
	}
}

// With a whole address in the first line, Go ignores the Host header.
func TestRefusesAWholeAddressInTheFirstLine(t *testing.T) {
	port := listen(t, noTab)
	for _, request := range []string{
		"GET http://127.0.0.1:PORT/ HTTP/1.1\r\nHost: example.com\r\n",
		"GET http://127.0.0.1:PORT/ HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n",
		"GET http://example.com/ HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n",
		"CONNECT 127.0.0.1:PORT HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n",
	} {
		if got := ask(t, port, request+"Connection: close\r\n\r\n"); got.status != 403 {
			t.Errorf("%q = %d %q, want 403", request, got.status, got.body)
		}
	}
}

// The headers belong on every answer, because a browser can be made to show or
// run any of them.
func TestProtectsEveryAnswer(t *testing.T) {
	port := listen(t, noTab)
	const policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self' ws://HOST; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'"
	for name, test := range map[string]struct {
		request string
		host    string // the one in the policy
		status  int
	}{
		"the page":         {"GET / HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n", "127.0.0.1:PORT", 200},
		"the other name":   {"GET / HTTP/1.1\r\nHost: localhost:PORT\r\n", "localhost:PORT", 200},
		"a script":         {"GET /assets/index.js HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n", "127.0.0.1:PORT", 200},
		"only the headers": {"HEAD / HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n", "127.0.0.1:PORT", 200},
		"a part of a file": {"GET / HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nRange: bytes=900-\r\n", "127.0.0.1:PORT", 200},
		"the identity":     {"GET /api/identity HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n", "127.0.0.1:PORT", 200},
		"an unknown path":  {"GET /nothing.html HTTP/1.1\r\nHost: localhost:PORT\r\n", "localhost:PORT", 404},
		"a wrong method":   {"POST / HTTP/1.1\r\nHost: localhost:PORT\r\n", "localhost:PORT", 405},
		"a foreign origin": {"GET /ws HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nOrigin: http://example.com\r\n", "127.0.0.1:PORT", 403},
		"no WebSocket":     {"GET /ws HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nOrigin: http://127.0.0.1:PORT\r\n", "127.0.0.1:PORT", 426},
		// What a stranger sends must not end up in the policy, where it could add rules.
		"a foreign host":  {"GET / HTTP/1.1\r\nHost: example.com;script-src:PORT\r\n", "127.0.0.1:PORT", 403},
		"another website": {"GET / HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\nSec-Fetch-Site: cross-site\r\n", "127.0.0.1:PORT", 403},
	} {
		t.Run(name, func(t *testing.T) {
			got := ask(t, port, test.request+"Connection: close\r\n\r\n")
			if got.status != test.status {
				t.Errorf("got %d, want %d", got.status, test.status)
			}
			for header, want := range map[string]string{
				"Content-Security-Policy":      strings.ReplaceAll(strings.ReplaceAll(policy, "HOST", test.host), "PORT", port),
				"X-Content-Type-Options":       "nosniff",
				"Referrer-Policy":              "no-referrer",
				"Cross-Origin-Opener-Policy":   "same-origin",
				"Cross-Origin-Resource-Policy": "same-origin",
				"Cache-Control":                "no-store",
			} {
				if values := got.header.Values(header); len(values) != 1 || values[0] != want {
					t.Errorf("%s: %q, want %q", header, values, want)
				}
			}
			// Others could let websites read the answer, or tell them about it.
			for header := range got.header {
				if !slices.Contains(allowedHeaders, header) {
					t.Errorf("the answer has the header %s", header)
				}
			}
		})
	}
}

// allowedHeaders are those that an answer may have.
var allowedHeaders = []string{
	"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "Cross-Origin-Opener-Policy",
	"Cross-Origin-Resource-Policy", "Cache-Control", "Content-Type", "Content-Length", "Date", "Connection",
	"Allow", "Upgrade", "Sec-Websocket-Version",
}

// A window that another website opens could catch the second click of a double
// click. Browsers say where a request comes from: only the person and the page
// itself may ask for anything.
func TestRefusesWhatOtherWebsitesAskFor(t *testing.T) {
	port := listen(t, noTab)
	for site, want := range map[string]int{"": 200, "none": 200, "same-origin": 200, "same-site": 403, "cross-site": 403} {
		request := "GET / HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n"
		if site != "" {
			request += "Sec-Fetch-Site: " + site + "\r\n"
		}
		got := ask(t, port, request+"Connection: close\r\n\r\n")
		if got.status != want || want == 403 && got.body != "Open this address yourself, not from another website.\n" {
			t.Errorf("from %q: got %d %q, want %d and what to do", site, got.status, got.body, want)
		}
	}
}
