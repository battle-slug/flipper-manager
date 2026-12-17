// Command probe checks a connected Flipper and prints what it finds. It only
// reads, unless -menu is given: then it also opens the main menu, moves up and
// down in it and closes it again.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/bits"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"flippermanager/internal/console"
	"flippermanager/internal/flipperpb"
	"flippermanager/internal/machost"
	"flippermanager/internal/session"
	"flippermanager/internal/usb"
)

// Both are replaced in tests, so that no test reaches the real Flipper.
var (
	thisMac = machost.New()
	exit    = os.Exit
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	exit(run(ctx, thisMac, os.Args[1:], os.Stdout))
}

// run is the whole program. It returns the exit code.
func run(ctx context.Context, host usb.Host, args []string, out io.Writer) int {
	flags := flag.NewFlagSet("probe", flag.ContinueOnError)
	flags.SetOutput(out)
	menu := flags.Bool("menu", false, "also open the main menu and measure how fast it follows the buttons")
	if err := flags.Parse(args); err != nil {
		return 2 // Parse has explained it
	}
	if flags.NArg() > 0 {
		flags.Usage()
		return 2
	}
	if err := probe(ctx, host, *menu, out); err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	return 0
}

// probe connects to the Flipper and prints what it finds, up to the first error.
func probe(ctx context.Context, host usb.Host, menu bool, out io.Writer) (err error) {
	port, err := find(ctx, host)
	if err != nil {
		return err
	}
	conn, err := host.Open(port)
	if err != nil {
		return err
	}
	f := &flipper{stream: usb.NewStream(conn)}
	defer func() { err = errors.Join(err, f.stream.Close()) }()

	if err := f.describe(ctx, out); err != nil {
		return err
	}
	if err := f.countPictures(ctx, out); err != nil {
		return err
	}
	if err := f.measureSwitches(ctx, out); err != nil {
		return err
	}
	if menu {
		err = f.measureMenu(ctx, out)
	}
	// The answer to this also shows that the Flipper has got the last click. What
	// is still on its way when the port closes is lost. So this also has to happen
	// after an interrupt.
	return cmp.Or(err, f.session.StopScreen(context.WithoutCancel(ctx)))
}

// describe prints what the Flipper tells about itself, and leaves it in a session.
func (f *flipper) describe(ctx context.Context, out io.Writer) (err error) {
	if f.console, err = console.Open(ctx, f.stream); err != nil {
		return err
	}
	info, err := f.console.DeviceInfo(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Flipper %q, firmware %q\n", info.Name, info.Firmware)

	if err := f.enter(ctx); err != nil {
		return err
	}
	battery, err := f.session.Battery(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Battery: %d%%, %q\n", battery.Level, battery.State)
	storage, err := f.session.Storage(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "SD card: %.1f GB free of %.1f GB\n", float64(storage.Free)/1e9, float64(storage.Total)/1e9)
	apps, err := appFiles(ctx, f.session)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Apps: %d\n", len(apps))
	for _, app := range apps {
		fmt.Fprintf(out, "  %q\n", app)
	}
	return nil
}

// countPictures starts the pictures and counts them for three seconds.
func (f *flipper) countPictures(ctx context.Context, out io.Writer) error {
	if err := f.watch(ctx); err != nil {
		return err
	}
	if err := f.rest(ctx, 3*time.Second); err != nil {
		return err
	}
	fmt.Fprintf(out, "Pictures: %d in 3 seconds\n", f.pictures.Load())
	return nil
}

// measureSwitches goes to the console and back to the pictures 20 times.
func (f *flipper) measureSwitches(ctx context.Context, out io.Writer) error {
	var toConsole, toSession time.Duration // the slowest ones
	for range 20 {
		began := time.Now()
		if err := f.leave(ctx); err != nil {
			return err
		}
		left := time.Now()
		if err := f.enter(ctx); err != nil {
			return err
		}
		if err := f.watch(ctx); err != nil {
			return err
		}
		toConsole = max(toConsole, left.Sub(began))
		toSession = max(toSession, time.Since(left))
	}
	fmt.Fprintln(out, "Switched between console and session 20 times")
	fmt.Fprintf(out, "  slowest way to the console: %v\n", toConsole)
	fmt.Fprintf(out, "  slowest way to the session: %v\n", toSession)
	return nil
}

// flipper is the connection to the Flipper.
type flipper struct {
	stream   *usb.Stream
	console  *console.Console
	session  *session.Session
	pictures atomic.Int64 // how many have come
	newest   chan []byte  // the last one, unless somebody took it
}

// enter goes from the console to a session.
func (f *flipper) enter(ctx context.Context) error {
	if err := f.console.StartSession(ctx); err != nil {
		return err
	}
	f.newest = make(chan []byte, 1) // without a picture of the last session
	s, err := session.Start(ctx, f.stream, f.show)
	if err != nil {
		return err
	}
	f.session = s
	return nil
}

// show gets every picture from the session.
func (f *flipper) show(frame session.Frame) {
	f.pictures.Add(1)
	picture := frame.Pixels[:]
	if frame.Orientation == flipperpb.ScreenOrientation_HORIZONTAL_FLIP { // a left-handed Flipper
		slices.Reverse(picture)
		for i, pixels := range picture {
			picture[i] = bits.Reverse8(pixels)
		}
	}
	select {
	case <-f.newest:
	default:
	}
	f.newest <- picture
}

// watch starts the pictures and waits for the first one.
func (f *flipper) watch(ctx context.Context) error {
	if err := f.session.StartScreen(ctx); err != nil {
		return err
	}
	_, err := f.see(ctx, func([]byte) bool { return true }, "the Flipper sent no picture")
	return err
}

// see waits for a picture that is as wanted. If none comes within two seconds,
// it fails with the problem.
func (f *flipper) see(ctx context.Context, wanted func(picture []byte) bool, problem string) ([]byte, error) {
	late := time.After(2 * time.Second)
	for {
		select {
		case picture := <-f.newest:
			if wanted(picture) {
				return picture, nil
			}
		case <-f.session.Done():
			return nil, f.session.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-late:
			return nil, errors.New("probe: " + problem)
		}
	}
}

// rest lets time pass. It fails if the session ends first.
func (f *flipper) rest(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-f.session.Done():
		return f.session.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// leave goes from the session back to the console.
func (f *flipper) leave(ctx context.Context) (err error) {
	if err := f.session.StopScreen(ctx); err != nil {
		return err
	}
	f.session.Stop()
	f.console, err = console.Open(ctx, f.stream)
	return err
}

// appFiles returns the paths of the apps in the folders of /ext/apps.
func appFiles(ctx context.Context, s *session.Session) (apps []string, err error) {
	folders, err := s.List(ctx, "/ext/apps")
	if err != nil {
		return nil, err
	}
	for _, folder := range folders {
		if !folder.Dir {
			continue
		}
		path := "/ext/apps/" + folder.Name
		files, err := s.List(ctx, path)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			// Macs leave files such as ._nfc.fap on SD cards.
			if !file.Dir && strings.HasSuffix(file.Name, ".fap") && !strings.HasPrefix(file.Name, ".") {
				apps = append(apps, path+"/"+file.Name)
			}
		}
	}
	return apps, nil
}

// find returns the Flipper's port. It fails if the port must stay closed.
func find(ctx context.Context, host usb.Host) (usb.Port, error) {
	// The checks run other programs, which can hang.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	running, err := host.QFlipperRunning(ctx)
	if err != nil {
		return usb.Port{}, err
	}
	if running {
		return usb.Port{}, errors.New("probe: qFlipper is open, quit it and try again")
	}
	ports, err := host.Find(ctx)
	if err != nil {
		return usb.Port{}, err
	}
	if len(ports) == 0 {
		return usb.Port{}, errors.New("probe: no Flipper found, plug it in and unlock it")
	}
	holders, err := host.Holders(ctx, ports[0])
	if err != nil {
		return usb.Port{}, err
	}
	if len(holders) > 0 {
		var names []string
		for _, h := range holders {
			names = append(names, fmt.Sprintf("%q (process %d)", h.Name, h.PID))
		}
		return usb.Port{}, errors.New("probe: the port is in use by " + strings.Join(names, ", "))
	}
	return ports[0], nil
}
