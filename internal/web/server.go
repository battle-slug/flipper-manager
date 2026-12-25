// Package web serves the browser page and connects each open page with the
// Flipper. docs/protocol.md describes the messages.
package web

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/flipperpb"
)

// Tab is what a browser tab can see and do. *device.Tab implements it.
type Tab interface {
	Next(ctx context.Context) (device.Update, error)
	Key(key flipperpb.InputKey, down bool)
	ReleaseKeys()
	Launch(path string)
	Answer(id string, accept bool)
	Retry()
	RefreshApps()
	Lend()
	SetWatch()
	OpenCard()
	EjectCard()
	Close()
}

// types are the kinds of text files the page has. Go recognises pictures by itself,
// but takes scripts and styles for plain text, which the browser refuses.
var types = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml",
}

// Server answers the browser.
type Server struct {
	open    func() Tab
	library Signals
	page    fs.FS
	hosts   []string // the only names the manager goes by

	life  context.Context // ends with Stop
	end   context.CancelCauseFunc
	pages sync.WaitGroup // the pages that are connected
	door  sync.Mutex     // held while a page is let in and while Stop shuts it
}

// New returns a server for the page at port on 127.0.0.1. It calls open for
// every page that connects, and asks library for what a page wants to show of it.
func New(open func() Tab, library Signals, page fs.FS, port int) *Server {
	s := &Server{
		open:    open,
		library: library,
		page:    page,
		hosts:   []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("localhost:%d", port)},
	}
	s.life, s.end = context.WithCancelCause(context.Background())
	return s
}

// letIn counts one more page, unless the server has stopped.
func (s *Server) letIn() bool {
	s.door.Lock()
	defer s.door.Unlock()
	if s.life.Err() != nil {
		return false
	}
	s.pages.Add(1)
	return true
}

// Stop tells every page that the manager is stopping, closes the WebSockets and
// waits until their goroutines have ended, at most 2 s.
func (s *Server) Stop() {
	s.door.Lock()
	s.end(errStopping)
	s.door.Unlock()
	ended := make(chan struct{})
	go func() {
		s.pages.Wait()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A foreign website can point its own name at this computer, and the browser
	// then takes the manager for a part of that website. If the first line of the
	// request holds a whole address, Go hides the Host header, so that is refused too.
	if !slices.Contains(s.hosts, r.Host) || r.URL.Host != "" {
		protect(w, s.hosts[0]) // a stranger's name could add rules to the policy
		http.Error(w, "Not allowed.", http.StatusForbidden)
		return
	}
	protect(w, r.Host)
	// A window that another website opens could catch the second click of a double
	// click. Browsers say where a request comes from: only the person, who types
	// the address, and the page itself may ask for anything.
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "none" && site != "same-origin" {
		http.Error(w, "Open this address yourself, not from another website.", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Nothing can be changed this way.", http.StatusMethodNotAllowed)
		return
	}
	switch path := r.URL.Path; {
	case path == "/api/identity":
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"app":"flipper-manager"}`) // an error means that the browser is gone
	case path == "/ws":
		s.connect(w, r)
	case path == "/api/signals", strings.HasPrefix(path, "/api/signals/"):
		s.signals(w, r)
	default:
		s.file(w, r)
	}
}

// protect tells the browser to run nothing but the page's own files, and to let
// no other website show or read the answer.
func protect(w http.ResponseWriter, host string) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; "+
		"connect-src 'self' ws://"+host+"; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; "+
		"require-trusted-types-for 'script'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
}

// file answers with a file of the page.
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	content, err := fs.ReadFile(s.page, name)
	if err != nil {
		http.Error(w, "There is nothing here.", http.StatusNotFound)
		return
	}
	if kind, known := types[path.Ext(name)]; known {
		w.Header().Set("Content-Type", kind)
	}
	_, _ = w.Write(content) // an error means that the browser is gone
}
