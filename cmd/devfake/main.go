// Command devfake runs the manager with a made-up Flipper instead of a real one,
// for work on the page and for tests in real browsers. Type commands to change
// the Flipper, such as "open NFC" or "plug off". Anything else lists them all.
package main

import (
	"context"
	"os"

	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/manager"
	page "flippermanager/web"
)

var exit = os.Exit // replaced in tests

func main() {
	fake := fakeflipper.New()
	go control(os.Stdin, os.Stdout, fake)
	exit(manager.Run(context.Background(), os.Args[1:], fake.Host(), page.Files(), openNoBrowser, os.Stdout))
}

// openNoBrowser takes the place of the browser. The printed address is enough.
func openNoBrowser(string) error { return nil }
