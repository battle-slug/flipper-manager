// Package manager runs the whole program, from the command line to the end.
package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/signals"
	"flippermanager/internal/usb"
	"flippermanager/internal/web"
)

const help = `Usage: flipper-manager [--port N]

Opens a page in your browser that controls the Flipper on your USB port.

  --port N   use port N, from 1024 to 65535, instead of 47800
`

const noPage = `The page is missing from this build. Build it, then build the manager again:

  npm ci --prefix web --ignore-scripts
  npm run build --prefix web
`

// Run starts the manager, and stops it when ctx is cancelled or the user presses
// Control-C. find looks for the program that names recorded devices. Run returns
// the exit code.
func Run(ctx context.Context, args []string, host usb.Host, find signals.Finder, page fs.FS, openBrowser func(address string) error, out io.Writer) int {
	port, ok := choosePort(args)
	if !ok {
		fmt.Fprint(out, help)
		return 2
	}
	if _, err := fs.Stat(page, "index.html"); err != nil {
		fmt.Fprint(out, noPage)
		return 1
	}
	ctx, forget := catchSignals(ctx)
	defer forget()
	address := fmt.Sprintf("http://127.0.0.1:%d", port)
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if errors.Is(err, syscall.EADDRINUSE) {
		return joinOther(ctx, port, address, openBrowser, out)
	}
	if err != nil {
		fmt.Fprintf(out, "The manager could not start: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "Flipper Manager is running at %s\nPress Control-C to stop it.\n", address)
	service := device.New(host)
	site := web.New(func() web.Tab { return service.Open() }, signals.NewLibrary(service, find), page, port)
	return serve(ctx, listener, site, service.Run, func() { show(ctx, address, openBrowser, out) }, out)
}

// choosePort reads the command line. Not ok means that it makes no sense.
func choosePort(args []string) (port int, ok bool) {
	if len(args) == 0 {
		return 47800, true
	}
	if len(args) != 2 || args[0] != "--port" {
		return 0, false
	}
	number, err := strconv.ParseUint(args[1], 10, 16)
	return int(number), err == nil && number >= 1024
}

// catchSignals returns a context that also ends with Control-C and with the signals
// that a closed Terminal window or the Mac sends. forget ends it as well, and
// gives the signals back.
func catchSignals(ctx context.Context) (caught context.Context, forget context.CancelFunc) {
	// Closing a window can send several hangups. The first one stops the program,
	// and the others must not cut that short.
	asked, forget := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP)
	asked, restore := signal.NotifyContext(asked, os.Interrupt)
	caught, stop := context.WithCancel(ctx)
	context.AfterFunc(asked, func() {
		restore() // first, so that a second Control-C ends the program at once
		stop()
	})
	return caught, forget
}

// joinOther opens the page of the manager that already runs on the port. It
// returns the exit code.
func joinOther(ctx context.Context, port int, address string, openBrowser func(address string) error, out io.Writer) int {
	running := isManager(ctx, address)
	if ctx.Err() != nil {
		fmt.Fprintln(out, "Stopped.")
		return 0
	}
	if !running {
		fmt.Fprintf(out, "Another program is using port %d. Choose another one with --port N, from 1024 to 65535.\n", port)
		return 1
	}
	fmt.Fprintf(out, "Flipper Manager is already running at %s\n", address)
	show(ctx, address, openBrowser, out)
	return 0
}

// isManager asks the program at address whether it is a manager. That program can
// be anything, so it gets one second, and little room.
func isManager(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	// This cannot fail, because the address is always valid.
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, address+"/api/identity", nil)
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 4 << 10},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	answer, err := client.Do(request)
	if err != nil {
		return false
	}
	defer answer.Body.Close()
	var identity struct{ App string }
	err = json.NewDecoder(io.LimitReader(answer.Body, 1<<10)).Decode(&identity)
	return err == nil && identity.App == "flipper-manager"
}

// show opens the page in the browser. It does not wait for that once ctx ends.
func show(ctx context.Context, address string, openBrowser func(address string) error, out io.Writer) {
	opened := make(chan error, 1)
	go func() { opened <- openBrowser(address) }()
	select {
	case err := <-opened:
		if err != nil {
			fmt.Fprintf(out, "Open this address in your browser: %s\n", address)
		}
	case <-ctx.Done():
	}
}

// serve runs the web server and the device service until ctx ends or the web
// server fails. It returns the exit code.
func serve(ctx context.Context, listener net.Listener, site *web.Server, runDevice func(context.Context), openPage func(), out io.Writer) int {
	life, endDevice := context.WithCancel(context.Background()) // not ctx, because the pages hear about the end first
	var device sync.WaitGroup
	device.Go(func() { runDevice(life) })
	server := &http.Server{
		Handler:      site,
		ReadTimeout:  5 * time.Second, // for a request, and for a connection without one
		WriteTimeout: 10 * time.Second,
		// Go would answer some requests without asking site, whoever sent them.
		DisableGeneralOptionsHandler: true,
		// Its errors can hold anything, so they go nowhere.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	openPage()

	var failure error
	select {
	case <-ctx.Done():
	case failure = <-failed:
	}
	// Closing the whole server first would cut off a page that is just connecting
	// before it hears about the end. An error here would change nothing any more.
	_ = listener.Close()
	site.Stop()
	_ = server.Close()
	endDevice()
	device.Wait()
	if failure != nil {
		fmt.Fprintf(out, "The manager had to stop: %v\n", failure)
		return 1
	}
	fmt.Fprintln(out, "Stopped.")
	return 0
}
