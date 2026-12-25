// Command flipper-manager controls the Flipper Zero on your USB port from a page
// in your browser.
package main

import (
	"context"
	"os"
	"os/exec"

	"flippermanager/internal/machost"
	"flippermanager/internal/manager"
	"flippermanager/internal/signals"
	page "flippermanager/web"
)

// Replaced in tests.
var (
	exit   = os.Exit
	opener = "/usr/bin/open"
)

func main() {
	exit(manager.Run(context.Background(), os.Args[1:], machost.New(), signals.FindRTL433(signals.Programs()...), page.Files(), openBrowser, os.Stdout))
}

// openBrowser opens the address in the browser that the user prefers.
func openBrowser(address string) error { return exec.Command(opener, address).Run() }
